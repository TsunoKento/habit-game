package repository

import (
	"context"
	"database/sql"
	"fmt"

	"habit-game/internal/model"
)

type SQLiteAchievementRepository struct {
	db *sql.DB
}

func NewSQLiteAchievementRepository(db *sql.DB) *SQLiteAchievementRepository {
	return &SQLiteAchievementRepository{db: db}
}

// Create adds an unachieved achievement for reaching the total level target.
func (r *SQLiteAchievementRepository) Create(ctx context.Context, target int, reward string) error {
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO achievements (type, target, reward) VALUES ('level', ?, ?)`, target, reward,
	); err != nil {
		return fmt.Errorf("insert achievement: %w", err)
	}
	return nil
}

// FindUnachieved returns the unachieved achievements in the order they were
// added.
func (r *SQLiteAchievementRepository) FindUnachieved(ctx context.Context) ([]model.Achievement, error) {
	return r.find(ctx, `
		SELECT id, target, reward, achieved_at FROM achievements
		WHERE achieved_at IS NULL
		ORDER BY id
	`)
}

// FindAchieved returns the achieved achievements, most recently achieved
// first.
func (r *SQLiteAchievementRepository) FindAchieved(ctx context.Context) ([]model.Achievement, error) {
	return r.find(ctx, `
		SELECT id, target, reward, achieved_at FROM achievements
		WHERE achieved_at IS NOT NULL
		ORDER BY achieved_at DESC, id DESC
	`)
}

func (r *SQLiteAchievementRepository) find(ctx context.Context, query string) ([]model.Achievement, error) {
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("find achievements: %w", err)
	}
	defer rows.Close()

	var achievements []model.Achievement
	for rows.Next() {
		var a model.Achievement
		var achievedAt sql.NullTime
		if err := rows.Scan(&a.ID, &a.Target, &a.Reward, &achievedAt); err != nil {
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
