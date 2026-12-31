package service

import (
	"context"
	"fmt"

	"habit-game/internal/model"
)

type achievementRepository interface {
	FindUnachieved(ctx context.Context) ([]model.Achievement, error)
	FindAchieved(ctx context.Context) ([]model.Achievement, error)
}

type expCalculator interface {
	Calculate(ctx context.Context) (*ExpResult, error)
}

type AchievementService struct {
	repo achievementRepository
	exp  expCalculator
}

func NewAchievementService(repo achievementRepository, exp expCalculator) *AchievementService {
	return &AchievementService{repo: repo, exp: exp}
}

// List returns every achievement along with the current level.
func (s *AchievementService) List(ctx context.Context) (*model.AchievementList, error) {
	exp, err := s.exp.Calculate(ctx)
	if err != nil {
		return nil, fmt.Errorf("calculate level: %w", err)
	}
	unachieved, err := s.repo.FindUnachieved(ctx)
	if err != nil {
		return nil, fmt.Errorf("find unachieved: %w", err)
	}
	achieved, err := s.repo.FindAchieved(ctx)
	if err != nil {
		return nil, fmt.Errorf("find achieved: %w", err)
	}
	for i := range achieved {
		achieved[i].AchievedDate = dateKey(achieved[i].AchievedAt)
	}
	return &model.AchievementList{Level: exp.Level, Unachieved: unachieved, Achieved: achieved}, nil
}
