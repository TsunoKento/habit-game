package repository_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"habit-game/internal/db"
	"habit-game/internal/model"
	"habit-game/internal/repository"
	"habit-game/migrations"
)

// newAchievementRepository returns a repository on an empty in-memory
// database, along with its connection for preparing rows.
func newAchievementRepository(t *testing.T) (*repository.SQLiteAchievementRepository, *sql.DB) {
	t.Helper()
	conn, err := db.Open(":memory:", migrations.FS)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return repository.NewSQLiteAchievementRepository(conn), conn
}

func mustExec(t *testing.T, conn *sql.DB, query string) {
	t.Helper()
	if _, err := conn.Exec(query); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func achievementIDs(achievements []model.Achievement) []int64 {
	ids := make([]int64, len(achievements))
	for i, a := range achievements {
		ids[i] = a.ID
	}
	return ids
}

func TestAchievementRepository_FindUnachieved_ReturnsOldestFirst(t *testing.T) {
	repo, conn := newAchievementRepository(t)
	mustExec(t, conn, `INSERT INTO achievements (id, type, target, reward, achieved_at) VALUES
		(1, 'level', 50, '旅行', NULL),
		(2, 'level', 5, '', '2026-01-01 00:00:00'),
		(3, 'level', 20, '', NULL)`)

	got, err := repo.FindUnachieved(context.Background())

	if err != nil {
		t.Fatalf("FindUnachieved: %v", err)
	}
	want := []model.Achievement{
		{ID: 1, Type: model.AchievementTypeLevel, Target: 50, Reward: "旅行"},
		{ID: 3, Type: model.AchievementTypeLevel, Target: 20},
	}
	if !slices.Equal(got, want) {
		t.Errorf("FindUnachieved = %+v, want %+v", got, want)
	}
}

func TestAchievementRepository_FindAchieved_ReturnsNewestFirst(t *testing.T) {
	repo, conn := newAchievementRepository(t)
	mustExec(t, conn, `INSERT INTO achievements (id, type, target, reward, achieved_at) VALUES
		(1, 'level', 5, '', '2026-01-02 00:00:00'),
		(2, 'level', 5, '本', '2026-01-01 15:30:00'),
		(3, 'level', 5, '', '2026-01-02 00:00:00'),
		(4, 'level', 9, '', NULL)`)

	got, err := repo.FindAchieved(context.Background())

	if err != nil {
		t.Fatalf("FindAchieved: %v", err)
	}
	if ids := achievementIDs(got); !slices.Equal(ids, []int64{3, 1, 2}) {
		t.Fatalf("ids = %v, want [3 1 2]", ids)
	}
	last := got[2]
	if last.Target != 5 || last.Reward != "本" {
		t.Errorf("achievement 2 = %+v, want target 5 and reward 本", last)
	}
	if want := time.Date(2026, 1, 1, 15, 30, 0, 0, time.UTC); !last.AchievedAt.Equal(want) {
		t.Errorf("AchievedAt = %v, want %v", last.AchievedAt, want)
	}
}

func TestAchievementRepository_Find_ReturnsCurrentHabitNameOfStreaks(t *testing.T) {
	repo, conn := newAchievementRepository(t)
	mustExec(t, conn, `
		INSERT INTO achievements (id, type, habit_id, target, reward, achieved_at) VALUES
			(1, 'streak', 1, 30, '', NULL),
			(2, 'streak', 1, 7, '', '2026-01-01 00:00:00');
		UPDATE habits SET name = '朝活' WHERE id = 1`)
	ctx := context.Background()

	unachieved, err := repo.FindUnachieved(ctx)
	if err != nil {
		t.Fatalf("FindUnachieved: %v", err)
	}
	achieved, err := repo.FindAchieved(ctx)
	if err != nil {
		t.Fatalf("FindAchieved: %v", err)
	}

	got := append(unachieved, achieved...)
	if len(got) != 2 {
		t.Fatalf("got %+v, want two achievements", got)
	}
	for _, a := range got {
		if a.Type != model.AchievementTypeStreak || a.HabitID != 1 || a.HabitName != "朝活" {
			t.Errorf("achievement %d = %+v, want a streak of habit 1 named 朝活", a.ID, a)
		}
	}
}

func TestAchievementRepository_Find_LeavesOutUnachievedOnesOfDeletedHabits(t *testing.T) {
	repo, conn := newAchievementRepository(t)
	mustExec(t, conn, `
		INSERT INTO achievements (id, type, habit_id, target, reward, achieved_at) VALUES
			(1, 'streak', 1, 30, '', NULL),
			(2, 'streak', 1, 7, '', '2026-01-01 00:00:00'),
			(3, 'streak', 2, 30, '', NULL);
		UPDATE habits SET deleted_at = '2026-01-02 00:00:00' WHERE id = 1;
		INSERT INTO habits (name, exp_per_done) VALUES ('早起き', 1)`)
	ctx := context.Background()

	unachieved, err := repo.FindUnachieved(ctx)
	if err != nil {
		t.Fatalf("FindUnachieved: %v", err)
	}
	if ids := achievementIDs(unachieved); !slices.Equal(ids, []int64{3}) {
		t.Errorf("unachieved ids = %v, want [3]", ids)
	}

	achieved, err := repo.FindAchieved(ctx)
	if err != nil {
		t.Fatalf("FindAchieved: %v", err)
	}
	if len(achieved) != 1 || achieved[0].ID != 2 || achieved[0].HabitName != "早起き" {
		t.Errorf("achieved = %+v, want achievement 2 of 早起き", achieved)
	}
}

func TestAchievementRepository_Create_AddsUnachievedAchievement(t *testing.T) {
	repo, _ := newAchievementRepository(t)
	ctx := context.Background()

	for _, a := range []model.Achievement{
		{Type: model.AchievementTypeLevel, Target: 100, Reward: "旅行に行く"},
		{Type: model.AchievementTypeStreak, HabitID: 1, Target: 30},
	} {
		if err := repo.Create(ctx, a); err != nil {
			t.Fatalf("Create(%+v): %v", a, err)
		}
	}

	got, err := repo.FindUnachieved(ctx)
	if err != nil {
		t.Fatalf("FindUnachieved: %v", err)
	}
	want := []model.Achievement{
		{ID: 1, Type: model.AchievementTypeLevel, Target: 100, Reward: "旅行に行く"},
		{ID: 2, Type: model.AchievementTypeStreak, HabitID: 1, HabitName: "早起き", Target: 30},
	}
	if !slices.Equal(got, want) {
		t.Errorf("FindUnachieved = %+v, want %+v", got, want)
	}
}

func TestAchievementRepository_UpdateReward(t *testing.T) {
	tests := []struct {
		name       string
		id         int64
		wantErr    error
		wantReward string // of all achievements, joined
	}{
		{"未達成", 1, nil, "新しい報酬/本/寿司/服/花"},
		{"達成済み", 2, repository.ErrAlreadyAchieved, "旅行/本/寿司/服/花"},
		{"未達成の連続日数", 3, nil, "旅行/本/新しい報酬/服/花"},
		{"削除した習慣の未達成", 4, repository.ErrAchievementNotFound, "旅行/本/寿司/服/花"},
		{"削除した習慣の達成済み", 5, repository.ErrAlreadyAchieved, "旅行/本/寿司/服/花"},
		{"存在しない", 9, repository.ErrAchievementNotFound, "旅行/本/寿司/服/花"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, conn := newAchievementRepository(t)
			mustExec(t, conn, `
				INSERT INTO achievements (id, type, habit_id, target, reward, achieved_at) VALUES
					(1, 'level', NULL, 50, '旅行', NULL),
					(2, 'level', NULL, 5, '本', '2026-01-01 00:00:00'),
					(3, 'streak', 2, 30, '寿司', NULL),
					(4, 'streak', 1, 30, '服', NULL),
					(5, 'streak', 1, 7, '花', '2026-01-01 00:00:00');
				UPDATE habits SET deleted_at = '2026-01-02 00:00:00' WHERE id = 1`)
			ctx := context.Background()

			if err := repo.RequireUnachieved(ctx, tt.id); !errors.Is(err, tt.wantErr) {
				t.Errorf("RequireUnachieved error = %v, want %v", err, tt.wantErr)
			}
			if err := repo.UpdateReward(ctx, tt.id, "新しい報酬"); !errors.Is(err, tt.wantErr) {
				t.Errorf("UpdateReward error = %v, want %v", err, tt.wantErr)
			}

			var got string
			if err := conn.QueryRow(`SELECT group_concat(reward, '/') FROM (SELECT reward FROM achievements ORDER BY id)`).Scan(&got); err != nil {
				t.Fatalf("query rewards: %v", err)
			}
			if got != tt.wantReward {
				t.Errorf("rewards = %q, want %q", got, tt.wantReward)
			}
		})
	}
}

func TestAchievementRepository_Delete(t *testing.T) {
	tests := []struct {
		name          string
		id            int64
		wantErr       error
		wantRemaining string
	}{
		{"未達成", 1, nil, "2,3,4,5"},
		{"達成済み", 2, nil, "1,3,4,5"},
		{"未達成の連続日数", 3, nil, "1,2,4,5"},
		{"削除した習慣の未達成", 4, repository.ErrAchievementNotFound, "1,2,3,4,5"},
		{"削除した習慣の達成済み", 5, nil, "1,2,3,4"},
		{"存在しない", 9, repository.ErrAchievementNotFound, "1,2,3,4,5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, conn := newAchievementRepository(t)
			mustExec(t, conn, `
				INSERT INTO achievements (id, type, habit_id, target, reward, achieved_at) VALUES
					(1, 'level', NULL, 50, '', NULL),
					(2, 'level', NULL, 5, '', '2026-01-01 00:00:00'),
					(3, 'streak', 2, 30, '', NULL),
					(4, 'streak', 1, 30, '', NULL),
					(5, 'streak', 1, 7, '', '2026-01-01 00:00:00');
				UPDATE habits SET deleted_at = '2026-01-02 00:00:00' WHERE id = 1`)

			if err := repo.Delete(context.Background(), tt.id); !errors.Is(err, tt.wantErr) {
				t.Errorf("Delete error = %v, want %v", err, tt.wantErr)
			}

			var got string
			if err := conn.QueryRow(`SELECT group_concat(id) FROM (SELECT id FROM achievements ORDER BY id)`).Scan(&got); err != nil {
				t.Fatalf("query ids: %v", err)
			}
			if got != tt.wantRemaining {
				t.Errorf("remaining ids = %q, want %q", got, tt.wantRemaining)
			}
		})
	}
}

func TestAchievementRepository_Achieve(t *testing.T) {
	repo, conn := newAchievementRepository(t)
	mustExec(t, conn, `INSERT INTO achievements (id, type, habit_id, target, reward, achieved_at) VALUES
		(1, 'level', NULL, 13, '', NULL),
		(2, 'level', NULL, 14, '', NULL),
		(3, 'level', NULL, 12, '', NULL),
		(4, 'level', NULL, 5, '', '2026-01-01 00:00:00'),
		(5, 'streak', 1, 3, '', NULL)`)
	ctx := context.Background()
	before := time.Now().Add(-time.Second) // achieved_at は秒単位

	if err := repo.Achieve(ctx, []int64{1, 3, 4}); err != nil {
		t.Fatalf("Achieve: %v", err)
	}

	achieved, err := repo.FindAchieved(ctx)
	if err != nil {
		t.Fatalf("FindAchieved: %v", err)
	}
	if ids := achievementIDs(achieved); !slices.Equal(ids, []int64{3, 1, 4}) {
		t.Fatalf("achieved ids = %v, want [3 1 4]", ids)
	}
	for _, a := range achieved[:2] {
		if a.AchievedAt.Before(before) || a.AchievedAt.After(time.Now()) {
			t.Errorf("achievement %d: AchievedAt = %v, want now", a.ID, a.AchievedAt)
		}
	}
	if want := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC); !achieved[2].AchievedAt.Equal(want) {
		t.Errorf("achievement 4: AchievedAt = %v, want it unchanged", achieved[2].AchievedAt)
	}
}

func TestAchievementRepository_Achieve_NothingWithoutIDs(t *testing.T) {
	repo, conn := newAchievementRepository(t)
	mustExec(t, conn, `INSERT INTO achievements (type, target, reward) VALUES ('level', 5, '')`)
	ctx := context.Background()

	if err := repo.Achieve(ctx, nil); err != nil {
		t.Fatalf("Achieve: %v", err)
	}

	if achieved, err := repo.FindAchieved(ctx); err != nil || len(achieved) != 0 {
		t.Errorf("FindAchieved = %+v, %v, want nothing", achieved, err)
	}
}
