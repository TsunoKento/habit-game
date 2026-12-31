package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"habit-game/internal/model"
)

// ErrAchievementNotFound is returned when the target achievement does not
// exist, e.g. it was deleted in another tab.
var ErrAchievementNotFound = errors.New("achievement not found")

// ErrAlreadyAchieved is returned when a change is only possible on an
// unachieved achievement.
var ErrAlreadyAchieved = errors.New("achievement is already achieved")

// shownCondition leaves out the unachieved achievements of deleted habits. No
// page shows them any more, so changing one is reported as not found.
const shownCondition = `(achieved_at IS NOT NULL OR habit_id IS NULL
	OR EXISTS (SELECT 1 FROM habits WHERE habits.id = habit_id AND deleted_at IS NULL))`

type SQLiteAchievementRepository struct {
	db *sql.DB
}

func NewSQLiteAchievementRepository(db *sql.DB) *SQLiteAchievementRepository {
	return &SQLiteAchievementRepository{db: db}
}

// Create adds an unachieved achievement with the type, habit, target and
// reward of a.
func (r *SQLiteAchievementRepository) Create(ctx context.Context, a model.Achievement) error {
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO achievements (type, habit_id, target, reward) VALUES (?, NULLIF(?, 0), ?, ?)`,
		a.Type, a.HabitID, a.Target, a.Reward,
	); err != nil {
		return fmt.Errorf("insert achievement: %w", err)
	}
	return nil
}

// FindUnachieved returns the unachieved achievements in the order they were
// added, without those of deleted habits.
func (r *SQLiteAchievementRepository) FindUnachieved(ctx context.Context) ([]model.Achievement, error) {
	return r.find(ctx, `WHERE a.achieved_at IS NULL AND h.deleted_at IS NULL ORDER BY a.id`)
}

// FindAchieved returns the achieved achievements, most recently achieved
// first.
func (r *SQLiteAchievementRepository) FindAchieved(ctx context.Context) ([]model.Achievement, error) {
	return r.find(ctx, `WHERE a.achieved_at IS NOT NULL ORDER BY a.achieved_at DESC, a.id DESC`)
}

// find returns the achievements (a) with their habits (h) that the given
// WHERE and ORDER BY clauses select.
func (r *SQLiteAchievementRepository) find(ctx context.Context, clauses string) ([]model.Achievement, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT a.id, a.type, COALESCE(a.habit_id, 0), COALESCE(h.name, ''), a.target, a.reward, a.achieved_at
		FROM achievements a LEFT JOIN habits h ON h.id = a.habit_id
	`+clauses)
	if err != nil {
		return nil, fmt.Errorf("find achievements: %w", err)
	}
	defer rows.Close()

	var achievements []model.Achievement
	for rows.Next() {
		var a model.Achievement
		var achievedAt sql.NullTime
		if err := rows.Scan(&a.ID, &a.Type, &a.HabitID, &a.HabitName, &a.Target, &a.Reward, &achievedAt); err != nil {
			return nil, fmt.Errorf("scan achievement: %w", err)
		}
		a.AchievedAt = achievedAt.Time
		achievements = append(achievements, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate achievements: %w", err)
	}
	return achievements, nil
}

// UpdateReward changes the reward of an unachieved achievement.
func (r *SQLiteAchievementRepository) UpdateReward(ctx context.Context, id int64, reward string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE achievements SET reward = ? WHERE id = ? AND achieved_at IS NULL AND `+shownCondition, reward, id,
	)
	if err != nil {
		return fmt.Errorf("update reward: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if affected == 0 {
		return r.RequireUnachieved(ctx, id)
	}
	return nil
}

// RequireUnachieved returns ErrAchievementNotFound or ErrAlreadyAchieved
// unless the achievement exists and is unachieved.
func (r *SQLiteAchievementRepository) RequireUnachieved(ctx context.Context, id int64) error {
	var achieved bool
	err := r.db.QueryRowContext(ctx,
		`SELECT achieved_at IS NOT NULL FROM achievements WHERE id = ? AND `+shownCondition, id,
	).Scan(&achieved)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("achievement %d: %w", id, ErrAchievementNotFound)
	case err != nil:
		return fmt.Errorf("find achievement %d: %w", id, err)
	case achieved:
		return fmt.Errorf("achievement %d: %w", id, ErrAlreadyAchieved)
	}
	return nil
}

// Delete removes the achievement, whether achieved or not.
func (r *SQLiteAchievementRepository) Delete(ctx context.Context, id int64) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM achievements WHERE id = ? AND `+shownCondition, id)
	if err != nil {
		return fmt.Errorf("delete achievement %d: %w", id, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("achievement %d: %w", id, ErrAchievementNotFound)
	}
	return nil
}

// Achieve marks the unachieved achievements among ids as achieved now.
func (r *SQLiteAchievementRepository) Achieve(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	if _, err := r.db.ExecContext(ctx, `
		UPDATE achievements SET achieved_at = CURRENT_TIMESTAMP
		WHERE achieved_at IS NULL AND id IN (?`+strings.Repeat(", ?", len(ids)-1)+`)
	`, args...); err != nil {
		return fmt.Errorf("achieve achievements %v: %w", ids, err)
	}
	return nil
}
