package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"habit-game/internal/model"
)

// ErrAchievementNotFound is returned when the target achievement does not
// exist, e.g. it was deleted in another tab.
var ErrAchievementNotFound = errors.New("achievement not found")

// ErrAlreadyAchieved is returned when a change is only possible on an
// unachieved achievement.
var ErrAlreadyAchieved = errors.New("achievement is already achieved")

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
// added.
func (r *SQLiteAchievementRepository) FindUnachieved(ctx context.Context) ([]model.Achievement, error) {
	return r.find(ctx, `WHERE a.achieved_at IS NULL ORDER BY a.id`)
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
		`UPDATE achievements SET reward = ? WHERE id = ? AND achieved_at IS NULL`, reward, id,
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
		`SELECT achieved_at IS NOT NULL FROM achievements WHERE id = ?`, id,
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
	result, err := r.db.ExecContext(ctx, `DELETE FROM achievements WHERE id = ?`, id)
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

// AchieveLevel marks the unachieved achievements whose target is at most the
// given total level as achieved now, and returns their ids in no particular
// order.
func (r *SQLiteAchievementRepository) AchieveLevel(ctx context.Context, level int) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `
		UPDATE achievements SET achieved_at = CURRENT_TIMESTAMP
		WHERE type = 'level' AND achieved_at IS NULL AND target <= ?
		RETURNING id
	`, level)
	if err != nil {
		return nil, fmt.Errorf("achieve level %d: %w", level, err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan achieved id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate achieved ids: %w", err)
	}
	return ids, nil
}
