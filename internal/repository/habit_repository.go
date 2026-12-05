package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"habit-game/internal/model"
)

// ErrHabitNotFound is returned when the target habit does not exist or is
// already deleted.
var ErrHabitNotFound = errors.New("habit not found")

// ErrHabitNameDuplicate is returned when an active habit already has the name.
var ErrHabitNameDuplicate = errors.New("habit name is already used")

// ErrHabitsChanged is returned when the active habits are no longer the ones
// the change was computed from, e.g. another tab added or deleted a habit in
// the meantime. Nothing is changed.
var ErrHabitsChanged = errors.New("active habits changed")

type HabitRepository interface {
	FindAll(ctx context.Context) ([]model.Habit, error)
	UpdateExpPerDone(ctx context.Context, updates map[int64]int) error
	UpdateSettings(ctx context.Context, habits []model.Habit) error
	Add(ctx context.Context, name string, expPerDone int, redistributed map[int64]int) error
	SoftDelete(ctx context.Context, id int64, redistributed map[int64]int) error
}

type SQLiteHabitRepository struct {
	db *sql.DB
}

func NewSQLiteHabitRepository(db *sql.DB) *SQLiteHabitRepository {
	return &SQLiteHabitRepository{db: db}
}

func (r *SQLiteHabitRepository) UpdateExpPerDone(ctx context.Context, updates map[int64]int) error {
	return r.withTx(ctx, func(tx *sql.Tx) error {
		if err := updateExpPerDone(ctx, tx, updates); err != nil {
			return err
		}
		return requireActiveCount(ctx, tx, len(updates))
	})
}

// UpdateSettings updates the name and exp_per_done of the given habits in a
// single transaction.
func (r *SQLiteHabitRepository) UpdateSettings(ctx context.Context, habits []model.Habit) error {
	return r.withTx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `UPDATE habits SET name = ?, exp_per_done = ? WHERE id = ? AND deleted_at IS NULL`)
		if err != nil {
			return fmt.Errorf("prepare update: %w", err)
		}
		defer stmt.Close()

		for _, h := range habits {
			result, err := stmt.ExecContext(ctx, h.Name, h.ExpPerDone, h.ID)
			if err != nil {
				return fmt.Errorf("update habit %d: %w", h.ID, err)
			}
			if err := requireHabitAffected(result, h.ID, ErrHabitsChanged); err != nil {
				return err
			}
		}
		return requireActiveCount(ctx, tx, len(habits))
	})
}

// Add inserts a new habit and applies the redistributed exp_per_done of the
// existing habits in a single transaction.
func (r *SQLiteHabitRepository) Add(ctx context.Context, name string, expPerDone int, redistributed map[int64]int) error {
	return r.withTx(ctx, func(tx *sql.Tx) error {
		var duplicate bool
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM habits WHERE name = ? AND deleted_at IS NULL)`, name,
		).Scan(&duplicate); err != nil {
			return fmt.Errorf("check habit name: %w", err)
		}
		if duplicate {
			return fmt.Errorf("habit name %q: %w", name, ErrHabitNameDuplicate)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO habits (name, exp_per_done) VALUES (?, ?)`, name, expPerDone,
		); err != nil {
			return fmt.Errorf("insert habit: %w", err)
		}
		if err := updateExpPerDone(ctx, tx, redistributed); err != nil {
			return err
		}
		return requireActiveCount(ctx, tx, len(redistributed)+1)
	})
}

// SoftDelete marks a habit as deleted and applies the redistributed
// exp_per_done of the remaining habits in a single transaction.
// The habit's daily_records are kept.
func (r *SQLiteHabitRepository) SoftDelete(ctx context.Context, id int64, redistributed map[int64]int) error {
	return r.withTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx,
			`UPDATE habits SET deleted_at = CURRENT_TIMESTAMP WHERE id = ? AND deleted_at IS NULL`, id,
		)
		if err != nil {
			return fmt.Errorf("soft delete habit %d: %w", id, err)
		}
		if err := requireHabitAffected(result, id, ErrHabitNotFound); err != nil {
			return err
		}
		if err := updateExpPerDone(ctx, tx, redistributed); err != nil {
			return err
		}
		return requireActiveCount(ctx, tx, len(redistributed))
	})
}

func (r *SQLiteHabitRepository) FindAll(ctx context.Context) ([]model.Habit, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, exp_per_done, created_at
		FROM habits
		WHERE deleted_at IS NULL
		ORDER BY id
	`)
	if err != nil {
		return nil, fmt.Errorf("find all habits: %w", err)
	}
	defer rows.Close()

	habits := make([]model.Habit, 0)
	for rows.Next() {
		var habit model.Habit
		if err := rows.Scan(&habit.ID, &habit.Name, &habit.ExpPerDone, &habit.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan habit: %w", err)
		}
		habits = append(habits, habit)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate habits: %w", err)
	}

	return habits, nil
}

// withTx runs fn in a transaction and commits it when fn succeeds.
func (r *SQLiteHabitRepository) withTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := fn(tx); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// updateExpPerDone updates exp_per_done of the given active habits. A habit
// that is no longer active means the updates were computed from a stale
// habit list, so it is reported as ErrHabitsChanged.
func updateExpPerDone(ctx context.Context, tx *sql.Tx, updates map[int64]int) error {
	stmt, err := tx.PrepareContext(ctx, `UPDATE habits SET exp_per_done = ? WHERE id = ? AND deleted_at IS NULL`)
	if err != nil {
		return fmt.Errorf("prepare update: %w", err)
	}
	defer stmt.Close()

	for id, exp := range updates {
		result, err := stmt.ExecContext(ctx, exp, id)
		if err != nil {
			return fmt.Errorf("update habit %d: %w", id, err)
		}
		if err := requireHabitAffected(result, id, ErrHabitsChanged); err != nil {
			return err
		}
	}
	return nil
}

// requireHabitAffected returns an error wrapping errMissing when a statement
// targeting the habit id changed no rows, i.e. the habit does not exist or
// is already deleted.
func requireHabitAffected(result sql.Result, id int64, errMissing error) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("habit %d: %w", id, errMissing)
	}
	return nil
}

// requireActiveCount returns an error when the number of active habits is not
// want. It detects updates computed from a stale habit list (e.g. a concurrent
// add or delete), which would otherwise break the total of exp_per_done.
func requireActiveCount(ctx context.Context, tx *sql.Tx, want int) error {
	var count int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM habits WHERE deleted_at IS NULL`,
	).Scan(&count); err != nil {
		return fmt.Errorf("count active habits: %w", err)
	}
	if count != want {
		return fmt.Errorf("got %d active habits, want %d: %w", count, want, ErrHabitsChanged)
	}
	return nil
}
