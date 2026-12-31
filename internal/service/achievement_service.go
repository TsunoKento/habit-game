package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"habit-game/internal/model"
	"habit-game/internal/repository"
)

// AchievementTypeLevel is the condition of reaching a total level.
const AchievementTypeLevel = "level"

const (
	maxAchievementTarget = 9999
	maxRewardLength      = 50
)

var (
	ErrAchievementTypeInvalid = errors.New("unknown achievement type")
	ErrTargetOutOfRange       = errors.New("target must be between 1 and 9999")
	ErrTargetAlreadyReached   = errors.New("target is already reached")
	ErrRewardTooLong          = errors.New("reward must be at most 50 characters")
	// ErrAchievementNotFound and ErrAlreadyAchieved are the repository's
	// errors, so they are reported the same way whichever layer notices them.
	ErrAchievementNotFound = repository.ErrAchievementNotFound
	ErrAlreadyAchieved     = repository.ErrAlreadyAchieved
)

// AchievementInputError reports every invalid input of an achievement, so
// that each error can be shown next to its input. Valid inputs have nil.
type AchievementInputError struct {
	Type   error
	Target error
	Reward error
}

func (e *AchievementInputError) Error() string {
	return fmt.Sprintf("invalid achievement: type %v, target %v, reward %v", e.Type, e.Target, e.Reward)
}

type achievementRepository interface {
	Create(ctx context.Context, target int, reward string) error
	RequireUnachieved(ctx context.Context, id int64) error
	UpdateReward(ctx context.Context, id int64, reward string) error
	Delete(ctx context.Context, id int64) error
	AchieveLevel(ctx context.Context, level int) ([]int64, error)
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

// Add adds an achievement of the given type. Invalid input is reported as an
// *AchievementInputError.
func (s *AchievementService) Add(ctx context.Context, typ string, target int, reward string) error {
	exp, err := s.exp.Calculate(ctx)
	if err != nil {
		return fmt.Errorf("calculate level: %w", err)
	}

	var invalid AchievementInputError
	if typ != AchievementTypeLevel {
		invalid.Type = ErrAchievementTypeInvalid
	}
	switch {
	case target < 1 || target > maxAchievementTarget:
		invalid.Target = ErrTargetOutOfRange
	case target <= exp.Level:
		invalid.Target = ErrTargetAlreadyReached
	}
	reward, invalid.Reward = normalizeReward(reward)
	if invalid != (AchievementInputError{}) {
		return &invalid
	}

	if err := s.repo.Create(ctx, target, reward); err != nil {
		return fmt.Errorf("create achievement: %w", err)
	}
	return nil
}

// UpdateReward changes the reward of an unachieved achievement.
func (s *AchievementService) UpdateReward(ctx context.Context, id int64, reward string) error {
	// Checked before the reward: when the achievement can no longer be edited,
	// the page has no input to show an input error under.
	if err := s.repo.RequireUnachieved(ctx, id); err != nil {
		return fmt.Errorf("check achievement: %w", err)
	}
	reward, err := normalizeReward(reward)
	if err != nil {
		return err
	}
	if err := s.repo.UpdateReward(ctx, id, reward); err != nil {
		return fmt.Errorf("update reward: %w", err)
	}
	return nil
}

// Delete deletes an achievement, whether achieved or not.
func (s *AchievementService) Delete(ctx context.Context, id int64) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete achievement: %w", err)
	}
	return nil
}

// AchieveReached marks every unachieved achievement whose condition is met now
// as achieved, and returns their ids in ascending order. It is called after a
// completion is recorded; achievements missed by an earlier failure are
// included.
func (s *AchievementService) AchieveReached(ctx context.Context) ([]int64, error) {
	exp, err := s.exp.Calculate(ctx)
	if err != nil {
		return nil, fmt.Errorf("calculate level: %w", err)
	}
	ids, err := s.repo.AchieveLevel(ctx, exp.Level)
	if err != nil {
		return nil, fmt.Errorf("achieve level: %w", err)
	}
	slices.Sort(ids)
	return ids, nil
}

// FindAchieved returns the achieved achievements among ids, most recently
// achieved first. Unknown and unachieved ids are left out.
func (s *AchievementService) FindAchieved(ctx context.Context, ids []int64) ([]model.Achievement, error) {
	achieved, err := s.repo.FindAchieved(ctx)
	if err != nil {
		return nil, fmt.Errorf("find achieved: %w", err)
	}
	return slices.DeleteFunc(achieved, func(a model.Achievement) bool {
		return !slices.Contains(ids, a.ID)
	}), nil
}

// normalizeReward trims surrounding whitespace and validates the length.
func normalizeReward(reward string) (string, error) {
	reward = strings.TrimSpace(reward)
	if utf8.RuneCountInString(reward) > maxRewardLength {
		return "", ErrRewardTooLong
	}
	return reward, nil
}
