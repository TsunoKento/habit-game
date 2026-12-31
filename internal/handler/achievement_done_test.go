package handler_test

import (
	"context"
	"database/sql"
	"errors"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"habit-game/internal/db"
	"habit-game/internal/handler"
	"habit-game/internal/repository"
	"habit-game/internal/service"
	"habit-game/migrations"
	"habit-game/templates"
)

// newAppHandler returns a handler with the real services on an empty
// in-memory database that has the initial habits, along with the connection.
// wrap can replace the achievement service.
func newAppHandler(t *testing.T, wrap func(handler.AchievementService) handler.AchievementService) (http.Handler, *sql.DB) {
	t.Helper()
	conn, err := db.Open(":memory:", migrations.FS)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	records := repository.NewDailyRecord(conn)
	expService := service.NewExpService(records)
	habitService := service.NewHabitService(repository.NewSQLiteHabitRepository(conn))
	doneService := service.NewHabitDone(records, nil)
	var achievements handler.AchievementService = service.NewAchievementService(
		repository.NewSQLiteAchievementRepository(conn), expService, doneService, habitService)
	if wrap != nil {
		achievements = wrap(achievements)
	}
	return handler.New(handler.Deps{
		Tmpl:               template.Must(template.ParseFS(templates.FS, "index.html")),
		DayTmpl:            template.Must(template.ParseFS(templates.FS, "day.html")),
		AchievementsTmpl:   template.Must(template.ParseFS(templates.FS, "achievements.html")),
		Service:            habitService,
		DoneService:        doneService,
		ExpService:         expService,
		AchievementService: achievements,
	}), conn
}

func execSQL(t *testing.T, conn *sql.DB, query string) {
	t.Helper()
	if _, err := conn.Exec(query); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// achievedOn returns the JST date on which achievement id was achieved, or ""
// if it is unachieved.
func achievedOn(t *testing.T, conn *sql.DB, id int64) string {
	t.Helper()
	var at sql.NullTime
	if err := conn.QueryRow(`SELECT achieved_at FROM achievements WHERE id = ?`, id).Scan(&at); err != nil {
		t.Fatalf("query achieved_at: %v", err)
	}
	if !at.Valid {
		return ""
	}
	return at.Time.In(service.JST).Format(time.DateOnly)
}

func TestPostDone_AchievesReachedAchievements(t *testing.T) {
	// 早起きの達成で 33 EXP を得て、ちょうど Lv.2 になる。
	for _, path := range []string{"/habits/1/done", "/days/2026-01-05/habits/1/done"} {
		t.Run(path, func(t *testing.T) {
			h, conn := newAppHandler(t, nil)
			execSQL(t, conn, `
				INSERT INTO daily_records (habit_id, date, exp_earned) VALUES (2, '2026-01-01', 67);
				INSERT INTO achievements (id, type, target, reward) VALUES (1, 'level', 2, ''), (2, 'level', 3, '')`)
			today := time.Now().In(service.JST).Format(time.DateOnly)

			w := postForm(h, path, "")

			if w.Code != http.StatusSeeOther {
				t.Fatalf("expected status 303, got %d", w.Code)
			}
			if got := achievedOn(t, conn, 1); got != today {
				t.Errorf("Lv.2 achieved on %q, want today (%s)", got, today)
			}
			if got := achievedOn(t, conn, 2); got != "" {
				t.Errorf("Lv.3 achieved on %q, want it unachieved", got)
			}
		})
	}
}

// recordDone records habitID as done on each of the days before today (JST).
func recordDone(t *testing.T, conn *sql.DB, habitID int64, daysAgo ...int) {
	t.Helper()
	for _, n := range daysAgo {
		if _, err := conn.Exec(`INSERT INTO daily_records (habit_id, date, exp_earned) VALUES (?, ?, 1)`,
			habitID, dateBefore(n)); err != nil {
			t.Fatalf("record habit %d %d days ago: %v", habitID, n, err)
		}
	}
}

// dateBefore returns the date (JST) n days before today.
func dateBefore(n int) string {
	return time.Now().In(service.JST).AddDate(0, 0, -n).Format(time.DateOnly)
}

func TestPostDone_AchievesReachedStreaks(t *testing.T) {
	tests := []struct {
		name string
		done []int // 早起きを達成済みの日（何日前か）
		path string
		want bool // 4日連続の実績が達成になるか
	}{
		{"当日の記録で届く", []int{1, 2, 3}, "/habits/1/done", true},
		{"当日の記録でも届かない", []int{1, 2}, "/habits/1/done", false},
		{"過去日の記録で途切れた日が埋まる", []int{1, 3, 4}, "/days/" + dateBefore(2) + "/habits/1/done", true},
		{"以前の連続記録は届いていても数えない", []int{3, 4, 5, 6, 7}, "/habits/1/done", false},
		{"過去日の記録で以前の連続記録が届いても数えない", []int{5, 6, 7}, "/days/" + dateBefore(4) + "/habits/1/done", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, conn := newAppHandler(t, nil)
			recordDone(t, conn, 1, tt.done...)
			execSQL(t, conn, `INSERT INTO achievements (id, type, habit_id, target, reward) VALUES
				(1, 'streak', 1, 4, '寿司'), (2, 'streak', 2, 4, '')`)

			w := postForm(h, tt.path, "")

			if w.Code != http.StatusSeeOther {
				t.Fatalf("expected status 303, got %d", w.Code)
			}
			if got := achievedOn(t, conn, 1) != ""; got != tt.want {
				t.Errorf("achieved = %v, want %v", got, tt.want)
			}
			if got := achievedOn(t, conn, 2); got != "" {
				t.Errorf("the streak of another habit is achieved on %q", got)
			}
			body := getBody(t, h, w.Header().Get("Location"))
			if got := strings.Contains(body, "実績を達成しました: 「早起き」を4日連続で達成（報酬: 寿司）"); got != tt.want {
				t.Errorf("the next page shows the achievement = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPostDone_KeepsStreakAchievedAfterItIsBroken(t *testing.T) {
	h, conn := newAppHandler(t, nil)
	// 7日連続のあと途切れて、今日の記録で1日連続になる。
	recordDone(t, conn, 1, 3, 4, 5, 6, 7, 8, 9)
	execSQL(t, conn, `INSERT INTO achievements (id, type, habit_id, target, reward, achieved_at) VALUES
		(1, 'streak', 1, 7, '', '2026-01-01 00:00:00')`)

	assertRedirect(t, postForm(h, "/habits/1/done", ""), "/")

	assertInOrder(t, getBody(t, h, "/achievements"),
		"未達成の実績がありません", "達成済み", "「早起き」を7日連続で達成", "2026-01-01 に達成")
}

func TestPostDone_DoesNotJudgeStreaksOfDeletedHabits(t *testing.T) {
	h, conn := newAppHandler(t, nil)
	recordDone(t, conn, 1, 1, 2, 3)
	execSQL(t, conn, `
		INSERT INTO achievements (id, type, habit_id, target, reward) VALUES (1, 'streak', 1, 3, '');
		UPDATE habits SET deleted_at = '2026-01-01 00:00:00' WHERE id = 1`)

	assertRedirect(t, postForm(h, "/habits/2/done", ""), "/")

	if got := achievedOn(t, conn, 1); got != "" {
		t.Errorf("achieved on %q, want it unachieved", got)
	}
}

func TestPostDone_ShowsAchievedAchievementsOnTheNextPage(t *testing.T) {
	tests := []struct {
		path         string
		wantLocation string
	}{
		{"/habits/1/done", "/?achieved=1,2"},
		{"/days/2026-01-05/habits/1/done", "/days/2026-01-05?achieved=1,2"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			h, conn := newAppHandler(t, nil)
			execSQL(t, conn, `
				INSERT INTO daily_records (habit_id, date, exp_earned) VALUES (2, '2026-01-01', 67);
				INSERT INTO achievements (id, type, target, reward) VALUES
					(1, 'level', 2, '寿司を食べに行く'), (2, 'level', 2, ''), (3, 'level', 9, '旅行')`)

			w := postForm(h, tt.path, "")

			assertRedirect(t, w, tt.wantLocation)
			body := getBody(t, h, tt.wantLocation)
			assertInOrder(t, body, "<main>",
				`>実績を達成しました: 総合 Lv.2 に到達</p>`,
				`>実績を達成しました: 総合 Lv.2 に到達（報酬: 寿司を食べに行く）</p>`)
			if n := strings.Count(body, "実績を達成しました"); n != 2 {
				t.Errorf("%d achievements are shown, want 2", n)
			}
		})
	}
}

func TestAchievedParam_IgnoresInvalidIDs(t *testing.T) {
	h, conn := newAppHandler(t, nil)
	execSQL(t, conn, `INSERT INTO achievements (id, type, target, reward, achieved_at) VALUES
		(1, 'level', 2, '', '2026-01-01 00:00:00'), (3, 'level', 9, '', NULL)`)

	tests := []struct {
		achieved  string
		wantCount int
	}{
		{"3", 0},
		{"99", 0},
		{"abc", 0},
		{"", 0},
		{"abc,,3,99,1", 1},
	}
	for _, page := range []string{"/", "/days/2026-01-05"} {
		for _, tt := range tests {
			t.Run(page+" "+tt.achieved, func(t *testing.T) {
				body := getBody(t, h, page+"?achieved="+tt.achieved)

				if n := strings.Count(body, "実績を達成しました"); n != tt.wantCount {
					t.Errorf("%d achievements are shown, want %d", n, tt.wantCount)
				}
			})
		}
	}
}

func TestAchievedParam_Returns500WhenServiceFails(t *testing.T) {
	h, conn := newAppHandler(t, nil)
	execSQL(t, conn, `DROP TABLE achievements`)

	for _, page := range []string{"/", "/days/2026-01-05"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, page+"?achieved=1", nil))
		if w.Code != http.StatusInternalServerError {
			t.Errorf("%s: expected status 500, got %d", page, w.Code)
		}
	}
}

// failingOnceAchievements fails the first judgement.
type failingOnceAchievements struct {
	handler.AchievementService
	failed bool
}

func (s *failingOnceAchievements) AchieveReached(ctx context.Context) ([]int64, error) {
	if !s.failed {
		s.failed = true
		return nil, errors.New("db down")
	}
	return s.AchievementService.AchieveReached(ctx)
}

func TestPostDone_KeepsRecordWhenJudgementFailsAndJudgesAgainNextTime(t *testing.T) {
	h, conn := newAppHandler(t, func(s handler.AchievementService) handler.AchievementService {
		return &failingOnceAchievements{AchievementService: s}
	})
	execSQL(t, conn, `
		INSERT INTO daily_records (habit_id, date, exp_earned) VALUES (2, '2026-01-01', 67);
		INSERT INTO achievements (id, type, target, reward) VALUES (1, 'level', 2, '')`)

	w := postForm(h, "/habits/1/done", "")

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", w.Code)
	}
	var records int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM daily_records WHERE habit_id = 1`).Scan(&records); err != nil {
		t.Fatalf("count records: %v", err)
	}
	if records != 1 {
		t.Errorf("%d records of habit 1, want 1", records)
	}
	if got := achievedOn(t, conn, 1); got != "" {
		t.Errorf("achieved on %q, want it unachieved", got)
	}

	assertRedirect(t, postForm(h, "/habits/3/done", ""), "/?achieved=1")
}
