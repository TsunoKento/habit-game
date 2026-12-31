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
	Create(ctx context.Context, a model.Achievement) error
	RequireUnachieved(ctx context.Context, id int64) error
	UpdateReward(ctx context.Context, id int64, reward string) error
	Delete(ctx context.Context, id int64) error
	Achieve(ctx context.Context, ids []int64) error
	FindUnachieved(ctx context.Context) ([]model.Achievement, error)
	FindAchieved(ctx context.Context) ([]model.Achievement, error)
}

type expCalculator interface {
	Calculate(ctx context.Context) (*ExpResult, error)
}

type streakCalculator interface {
	Streak(ctx context.Context, habitID int64) (int, error)
}

type AchievementService struct {
	repo    achievementRepository
	exp     expCalculator
	streaks streakCalculator
	habits  habitFinder
}

func NewAchievementService(repo achievementRepository, exp expCalculator, streaks streakCalculator, habits habitFinder) *AchievementService {
	return &AchievementService{repo: repo, exp: exp, streaks: streaks, habits: habits}
}

// List returns every achievement, the unachieved ones with their current
// values, and the habits to choose from when adding one.
func (s *AchievementService) List(ctx context.Context) (*model.AchievementList, error) {
	unachieved, err := s.findUnachieved(ctx)
	if err != nil {
		return nil, err
	}
	achieved, err := s.repo.FindAchieved(ctx)
	if err != nil {
		return nil, fmt.Errorf("find achieved: %w", err)
	}
	for i := range achieved {
		achieved[i].AchievedDate = dateKey(achieved[i].AchievedAt)
	}
	habits, err := s.habits.FindAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("find habits: %w", err)
	}
	return &model.AchievementList{Habits: habits, Unachieved: unachieved, Achieved: achieved}, nil
}

// findUnachieved returns the unachieved achievements with their current values.
func (s *AchievementService) findUnachieved(ctx context.Context) ([]model.Achievement, error) {
	unachieved, err := s.repo.FindUnachieved(ctx)
	if err != nil {
		return nil, fmt.Errorf("find unachieved: %w", err)
	}
	for i, a := range unachieved {
		if unachieved[i].Current, err = s.currentValue(ctx, a.Type, a.HabitID); err != nil {
			return nil, err
		}
	}
	return unachieved, nil
}

// CountUnachievedByHabit returns the number of unachieved streak achievements
// of each habit, keyed by habit id. Habits without any are left out.
func (s *AchievementService) CountUnachievedByHabit(ctx context.Context) (map[int64]int, error) {
	unachieved, err := s.repo.FindUnachieved(ctx)
	if err != nil {
		return nil, fmt.Errorf("find unachieved: %w", err)
	}
	counts := make(map[int64]int)
	for _, a := range unachieved {
		if a.Type == model.AchievementTypeStreak {
			counts[a.HabitID]++
		}
	}
	return counts, nil
}

// currentValue returns the value that is compared with the target of an
// achievement of the given type. habitID is only used for a streak.
func (s *AchievementService) currentValue(ctx context.Context, typ string, habitID int64) (int, error) {
	if typ == model.AchievementTypeStreak {
		streak, err := s.streaks.Streak(ctx, habitID)
		if err != nil {
			return 0, fmt.Errorf("calculate streak: %w", err)
		}
		return streak, nil
	}
	exp, err := s.exp.Calculate(ctx)
	if err != nil {
		return 0, fmt.Errorf("calculate level: %w", err)
	}
	return exp.Level, nil
}

// Add adds an unachieved achievement with the type, habit, target and reward
// of a. Invalid input is reported as an *AchievementInputError.
func (s *AchievementService) Add(ctx context.Context, a model.Achievement) error {
	var invalid AchievementInputError
	switch a.Type {
	case model.AchievementTypeLevel:
	case model.AchievementTypeStreak:
		habits, err := s.habits.FindAll(ctx)
		if err != nil {
			return fmt.Errorf("find habits: %w", err)
		}
		if !slices.ContainsFunc(habits, func(h model.Habit) bool { return h.ID == a.HabitID }) {
			invalid.Type = ErrHabitNotFound
		}
	default:
		invalid.Type = ErrAchievementTypeInvalid
	}
	switch {
	case a.Target < 1 || a.Target > maxAchievementTarget:
		invalid.Target = ErrTargetOutOfRange
	case invalid.Type == nil: // otherwise there is no value to compare with
		current, err := s.currentValue(ctx, a.Type, a.HabitID)
		if err != nil {
			return err
		}
		if a.Target <= current {
			invalid.Target = ErrTargetAlreadyReached
		}
	}
	a.Reward, invalid.Reward = normalizeReward(a.Reward)
	if invalid != (AchievementInputError{}) {
		return &invalid
	}

	if err := s.repo.Create(ctx, a); err != nil {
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
// as achieved, and returns their ids. It is called after a
// completion is recorded; achievements missed by an earlier failure are
// included.
func (s *AchievementService) AchieveReached(ctx context.Context) ([]int64, error) {
	unachieved, err := s.findUnachieved(ctx)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, a := range unachieved {
		if a.Current >= a.Target {
			ids = append(ids, a.ID)
		}
	}
	if err := s.repo.Achieve(ctx, ids); err != nil {
		return nil, fmt.Errorf("achieve: %w", err)
	}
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
