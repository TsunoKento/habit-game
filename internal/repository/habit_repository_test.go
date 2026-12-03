package repository_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"habit-game/internal/db"
	"habit-game/internal/model"
	"habit-game/internal/repository"
	"habit-game/migrations"
)

func TestSQLiteHabitRepository_FindAll(t *testing.T) {
	conn, err := db.Open(":memory:", migrations.FS)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	repo := repository.NewSQLiteHabitRepository(conn)

	habits, err := repo.FindAll(context.Background())
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}

	if len(habits) != 3 {
		t.Fatalf("expected 3 habits, got %d", len(habits))
	}

	tests := []struct {
		id         int64
		name       string
		expPerDone int
	}{
		{1, "早起き", 33},
		{2, "英語学習", 33},
		{3, "運動", 34},
	}

	for i, tt := range tests {
		habit := habits[i]
		if habit.ID != tt.id {
			t.Errorf("habits[%d].ID = %d, want %d", i, habit.ID, tt.id)
		}
		if habit.Name != tt.name {
			t.Errorf("habits[%d].Name = %q, want %q", i, habit.Name, tt.name)
		}
		if habit.ExpPerDone != tt.expPerDone {
			t.Errorf("habits[%d].ExpPerDone = %d, want %d", i, habit.ExpPerDone, tt.expPerDone)
		}
		if habit.CreatedAt.IsZero() {
			t.Errorf("habits[%d].CreatedAt is zero", i)
		}
	}
}

func TestSQLiteHabitRepository_FindAll_ExcludesDeleted(t *testing.T) {
	conn, err := db.Open(":memory:", migrations.FS)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`UPDATE habits SET deleted_at = CURRENT_TIMESTAMP WHERE id = 2`); err != nil {
		t.Fatalf("soft delete habit 2: %v", err)
	}

	repo := repository.NewSQLiteHabitRepository(conn)

	habits, err := repo.FindAll(context.Background())
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}

	if len(habits) != 2 || habits[0].ID != 1 || habits[1].ID != 3 {
		t.Fatalf("FindAll = %#v, want habits 1 and 3", habits)
	}
}

func TestSQLiteHabitRepository_Add(t *testing.T) {
	conn, err := db.Open(":memory:", migrations.FS)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	repo := repository.NewSQLiteHabitRepository(conn)
	ctx := context.Background()

	if err := repo.Add(ctx, "読書", 25, map[int64]int{1: 25, 2: 25, 3: 25}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	habits, err := repo.FindAll(ctx)
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}

	want := []struct {
		id         int64
		name       string
		expPerDone int
	}{
		{1, "早起き", 25},
		{2, "英語学習", 25},
		{3, "運動", 25},
		{4, "読書", 25},
	}
	if len(habits) != len(want) {
		t.Fatalf("FindAll returned %d habits, want %d: %#v", len(habits), len(want), habits)
	}
	for i, w := range want {
		h := habits[i]
		if h.ID != w.id || h.Name != w.name || h.ExpPerDone != w.expPerDone {
			t.Errorf("habits[%d] = {ID:%d Name:%q ExpPerDone:%d}, want {ID:%d Name:%q ExpPerDone:%d}",
				i, h.ID, h.Name, h.ExpPerDone, w.id, w.name, w.expPerDone)
		}
	}
	if habits[3].CreatedAt.IsZero() {
		t.Error("added habit CreatedAt is zero")
	}
}

func TestSQLiteHabitRepository_Add_RollsBackWhenRedistributionTargetIsNotActive(t *testing.T) {
	tests := []struct {
		name     string
		targetID int64
	}{
		{"存在しない習慣", 99},
		{"削除済みの習慣", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn, err := db.Open(":memory:", migrations.FS)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer conn.Close()

			if _, err := conn.Exec(`UPDATE habits SET deleted_at = CURRENT_TIMESTAMP WHERE id = 3`); err != nil {
				t.Fatalf("soft delete habit 3: %v", err)
			}

			repo := repository.NewSQLiteHabitRepository(conn)
			ctx := context.Background()

			err = repo.Add(ctx, "読書", 34, map[int64]int{1: 33, tt.targetID: 33})
			if !errors.Is(err, repository.ErrHabitsChanged) {
				t.Fatalf("Add error = %v, want ErrHabitsChanged", err)
			}

			habits, err := repo.FindAll(ctx)
			if err != nil {
				t.Fatalf("FindAll: %v", err)
			}
			if len(habits) != 2 || habits[0].ExpPerDone != 33 || habits[1].ExpPerDone != 33 {
				t.Fatalf("FindAll after failed Add = %#v, want habits 1 and 2 unchanged", habits)
			}
		})
	}
}

func TestSQLiteHabitRepository_SoftDelete(t *testing.T) {
	conn, err := db.Open(":memory:", migrations.FS)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	habitRepo := repository.NewSQLiteHabitRepository(conn)
	dailyRepo := repository.NewDailyRecord(conn)
	ctx := context.Background()

	// habit 2 (exp 33) と habit 3 (exp 34) の達成記録 → 合計 67
	if err := dailyRepo.Create(ctx, 2, "2026-05-01"); err != nil {
		t.Fatalf("Create habit 2: %v", err)
	}
	if err := dailyRepo.Create(ctx, 3, "2026-05-01"); err != nil {
		t.Fatalf("Create habit 3: %v", err)
	}

	if err := habitRepo.SoftDelete(ctx, 2, map[int64]int{1: 50, 3: 50}); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}

	habits, err := habitRepo.FindAll(ctx)
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}
	if len(habits) != 2 ||
		habits[0].ID != 1 || habits[0].ExpPerDone != 50 ||
		habits[1].ID != 3 || habits[1].ExpPerDone != 50 {
		t.Fatalf("FindAll after SoftDelete = %#v, want habits 1 and 3 with exp 50", habits)
	}

	var deletedAt sql.NullTime
	if err := conn.QueryRowContext(ctx, `SELECT deleted_at FROM habits WHERE id = 2`).Scan(&deletedAt); err != nil {
		t.Fatalf("query deleted_at: %v", err)
	}
	if !deletedAt.Valid {
		t.Error("habit 2 deleted_at is NULL, want a timestamp")
	}

	dates, err := dailyRepo.FindDatesByHabitID(ctx, 2)
	if err != nil {
		t.Fatalf("FindDatesByHabitID: %v", err)
	}
	if len(dates) != 1 || dates[0] != "2026-05-01" {
		t.Errorf("habit 2 dates after SoftDelete = %v, want [2026-05-01]", dates)
	}

	total, err := dailyRepo.SumExpEarned(ctx)
	if err != nil {
		t.Fatalf("SumExpEarned: %v", err)
	}
	if total != 67 {
		t.Errorf("SumExpEarned after SoftDelete = %d, want 67", total)
	}
}

func TestSQLiteHabitRepository_SoftDelete_LastHabitLeavesNoHabits(t *testing.T) {
	conn, err := db.Open(":memory:", migrations.FS)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	repo := repository.NewSQLiteHabitRepository(conn)
	ctx := context.Background()

	if err := repo.SoftDelete(ctx, 1, map[int64]int{2: 50, 3: 50}); err != nil {
		t.Fatalf("SoftDelete habit 1: %v", err)
	}
	if err := repo.SoftDelete(ctx, 2, map[int64]int{3: 100}); err != nil {
		t.Fatalf("SoftDelete habit 2: %v", err)
	}
	if err := repo.SoftDelete(ctx, 3, map[int64]int{}); err != nil {
		t.Fatalf("SoftDelete the last habit: %v", err)
	}

	habits, err := repo.FindAll(ctx)
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}
	if len(habits) != 0 {
		t.Fatalf("FindAll after deleting every habit = %#v, want none", habits)
	}
}

func TestSQLiteHabitRepository_SoftDelete_ReturnsErrorWhenHabitIsNotActive(t *testing.T) {
	tests := []struct {
		name     string
		targetID int64
	}{
		{"存在しない習慣", 99},
		{"削除済みの習慣", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn, err := db.Open(":memory:", migrations.FS)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer conn.Close()

			if _, err := conn.Exec(`UPDATE habits SET deleted_at = '2026-05-01 00:00:00' WHERE id = 3`); err != nil {
				t.Fatalf("soft delete habit 3: %v", err)
			}

			repo := repository.NewSQLiteHabitRepository(conn)
			ctx := context.Background()

			err = repo.SoftDelete(ctx, tt.targetID, map[int64]int{1: 50, 2: 50})
			if !errors.Is(err, repository.ErrHabitNotFound) {
				t.Fatalf("SoftDelete error = %v, want ErrHabitNotFound", err)
			}

			habits, err := repo.FindAll(ctx)
			if err != nil {
				t.Fatalf("FindAll: %v", err)
			}
			if len(habits) != 2 || habits[0].ExpPerDone != 33 || habits[1].ExpPerDone != 33 {
				t.Fatalf("FindAll after failed SoftDelete = %#v, want habits 1 and 2 unchanged", habits)
			}

			var deletedAt string
			if err := conn.QueryRowContext(ctx, `SELECT deleted_at FROM habits WHERE id = 3`).Scan(&deletedAt); err != nil {
				t.Fatalf("query deleted_at: %v", err)
			}
			if deletedAt != "2026-05-01T00:00:00Z" {
				t.Errorf("habit 3 deleted_at = %q, want it unchanged", deletedAt)
			}
		})
	}
}

func TestSQLiteHabitRepository_SoftDelete_ReturnsHabitsChangedWhenAnotherHabitIsNotActive(t *testing.T) {
	conn, err := db.Open(":memory:", migrations.FS)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	// Another tab deleted habit 2 after this delete read the habits.
	if _, err := conn.Exec(`UPDATE habits SET deleted_at = CURRENT_TIMESTAMP WHERE id = 2`); err != nil {
		t.Fatalf("soft delete habit 2: %v", err)
	}

	repo := repository.NewSQLiteHabitRepository(conn)
	ctx := context.Background()

	err = repo.SoftDelete(ctx, 1, map[int64]int{2: 50, 3: 50})
	if !errors.Is(err, repository.ErrHabitsChanged) {
		t.Fatalf("SoftDelete error = %v, want ErrHabitsChanged", err)
	}
	if errors.Is(err, repository.ErrHabitNotFound) {
		t.Fatalf("SoftDelete error = %v, should not report the target habit as not found", err)
	}

	habits, err := repo.FindAll(ctx)
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}
	if len(habits) != 2 || habits[0].ID != 1 || habits[1].ID != 3 {
		t.Fatalf("FindAll after failed SoftDelete = %#v, want habits 1 and 3 still active", habits)
	}
}

func TestSQLiteHabitRepository_UpdateSettings(t *testing.T) {
	conn, err := db.Open(":memory:", migrations.FS)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	repo := repository.NewSQLiteHabitRepository(conn)
	ctx := context.Background()

	settings := []model.Habit{
		{ID: 1, Name: "朝活", ExpPerDone: 50},
		{ID: 2, Name: "読書", ExpPerDone: 25},
		{ID: 3, Name: "運動", ExpPerDone: 25},
	}
	if err := repo.UpdateSettings(ctx, settings); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}

	habits, err := repo.FindAll(ctx)
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}
	if len(habits) != len(settings) {
		t.Fatalf("FindAll returned %d habits, want %d", len(habits), len(settings))
	}
	for i, want := range settings {
		got := habits[i]
		if got.ID != want.ID || got.Name != want.Name || got.ExpPerDone != want.ExpPerDone {
			t.Errorf("habits[%d] = {ID:%d Name:%q ExpPerDone:%d}, want {ID:%d Name:%q ExpPerDone:%d}",
				i, got.ID, got.Name, got.ExpPerDone, want.ID, want.Name, want.ExpPerDone)
		}
	}
}

func TestSQLiteHabitRepository_UpdateSettings_RollsBackWhenHabitIsNotActive(t *testing.T) {
	conn, err := db.Open(":memory:", migrations.FS)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`UPDATE habits SET deleted_at = CURRENT_TIMESTAMP WHERE id = 3`); err != nil {
		t.Fatalf("soft delete habit 3: %v", err)
	}

	repo := repository.NewSQLiteHabitRepository(conn)
	ctx := context.Background()

	err = repo.UpdateSettings(ctx, []model.Habit{
		{ID: 1, Name: "朝活", ExpPerDone: 50},
		{ID: 3, Name: "筋トレ", ExpPerDone: 50},
	})
	if !errors.Is(err, repository.ErrHabitsChanged) {
		t.Fatalf("UpdateSettings error = %v, want ErrHabitsChanged", err)
	}

	habits, err := repo.FindAll(ctx)
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}
	if len(habits) != 2 || habits[0].Name != "早起き" || habits[0].ExpPerDone != 33 {
		t.Fatalf("FindAll after failed UpdateSettings = %#v, want habit 1 unchanged", habits)
	}
}

func TestSQLiteHabitRepository_RollsBackWhenActiveHabitsChanged(t *testing.T) {
	tests := []struct {
		name string
		run  func(ctx context.Context, repo *repository.SQLiteHabitRepository) error
	}{
		// Each call omits active habit 3, as if computed from a stale habit list.
		{"Add", func(ctx context.Context, repo *repository.SQLiteHabitRepository) error {
			return repo.Add(ctx, "読書", 34, map[int64]int{1: 33, 2: 33})
		}},
		{"SoftDelete", func(ctx context.Context, repo *repository.SQLiteHabitRepository) error {
			return repo.SoftDelete(ctx, 1, map[int64]int{2: 100})
		}},
		{"UpdateExpPerDone", func(ctx context.Context, repo *repository.SQLiteHabitRepository) error {
			return repo.UpdateExpPerDone(ctx, map[int64]int{1: 50, 2: 50})
		}},
		{"UpdateSettings", func(ctx context.Context, repo *repository.SQLiteHabitRepository) error {
			return repo.UpdateSettings(ctx, []model.Habit{
				{ID: 1, Name: "早起き", ExpPerDone: 50},
				{ID: 2, Name: "英語学習", ExpPerDone: 50},
			})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn, err := db.Open(":memory:", migrations.FS)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer conn.Close()

			repo := repository.NewSQLiteHabitRepository(conn)
			ctx := context.Background()

			if err := tt.run(ctx, repo); !errors.Is(err, repository.ErrHabitsChanged) {
				t.Fatalf("error = %v, want ErrHabitsChanged", err)
			}

			habits, err := repo.FindAll(ctx)
			if err != nil {
				t.Fatalf("FindAll: %v", err)
			}
			if len(habits) != 3 || habits[0].ExpPerDone != 33 || habits[1].ExpPerDone != 33 || habits[2].ExpPerDone != 34 {
				t.Fatalf("FindAll after failed call = %#v, want initial habits unchanged", habits)
			}
		})
	}
}

func TestSQLiteHabitRepository_Add_RejectsDuplicateActiveName(t *testing.T) {
	conn, err := db.Open(":memory:", migrations.FS)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	repo := repository.NewSQLiteHabitRepository(conn)
	ctx := context.Background()

	if err := repo.Add(ctx, "運動", 25, map[int64]int{1: 25, 2: 25, 3: 25}); !errors.Is(err, repository.ErrHabitNameDuplicate) {
		t.Fatalf("Add error = %v, want %v", err, repository.ErrHabitNameDuplicate)
	}

	habits, err := repo.FindAll(ctx)
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}
	if len(habits) != 3 {
		t.Fatalf("len(habits) = %d, want 3", len(habits))
	}
}

func TestSQLiteHabitRepository_UpdateExpPerDone(t *testing.T) {
	conn, err := db.Open(":memory:", migrations.FS)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	repo := repository.NewSQLiteHabitRepository(conn)

	updates := map[int64]int{1: 50, 2: 30, 3: 20}
	if err := repo.UpdateExpPerDone(context.Background(), updates); err != nil {
		t.Fatalf("UpdateExpPerDone: %v", err)
	}

	habits, err := repo.FindAll(context.Background())
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}

	want := map[int64]int{1: 50, 2: 30, 3: 20}
	if len(habits) != len(want) {
		t.Fatalf("unexpected habit count: got %d, want %d", len(habits), len(want))
	}
	for _, h := range habits {
		expected, ok := want[h.ID]
		if !ok {
			t.Fatalf("unexpected habit id: %d", h.ID)
		}
		if h.ExpPerDone != expected {
			t.Errorf("habit %d: ExpPerDone = %d, want %d", h.ID, h.ExpPerDone, expected)
		}
	}
}

func TestSQLiteHabitRepository_FindAll_OrdersByID(t *testing.T) {
	conn, err := db.Open(":memory:", migrations.FS)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`UPDATE habits SET created_at = ? WHERE id = 1`, time.Date(2000, 1, 2, 3, 4, 5, 0, time.UTC)); err != nil {
		t.Fatalf("update created_at: %v", err)
	}

	repo := repository.NewSQLiteHabitRepository(conn)

	habits, err := repo.FindAll(context.Background())
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}

	if len(habits) < 3 {
		t.Fatalf("expected at least 3 habits, got %d", len(habits))
	}

	if habits[0].ID != 1 || habits[1].ID != 2 || habits[2].ID != 3 {
		t.Fatalf("unexpected order: %#v", habits)
	}
	if !habits[0].CreatedAt.Equal(time.Date(2000, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Fatalf("habits[0].CreatedAt = %v, want %v", habits[0].CreatedAt, time.Date(2000, 1, 2, 3, 4, 5, 0, time.UTC))
	}
}
