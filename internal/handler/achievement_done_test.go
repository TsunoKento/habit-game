package handler_test

import (
	"database/sql"
	"html/template"
	"net/http"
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
	var achievements handler.AchievementService = service.NewAchievementService(
		repository.NewSQLiteAchievementRepository(conn), expService)
	if wrap != nil {
		achievements = wrap(achievements)
	}
	return handler.New(handler.Deps{
		Tmpl:               template.Must(template.ParseFS(templates.FS, "index.html")),
		DayTmpl:            template.Must(template.ParseFS(templates.FS, "day.html")),
		AchievementsTmpl:   template.Must(template.ParseFS(templates.FS, "achievements.html")),
		Service:            service.NewHabitService(repository.NewSQLiteHabitRepository(conn)),
		DoneService:        service.NewHabitDone(records, nil),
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
