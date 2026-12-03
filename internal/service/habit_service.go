package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"habit-game/internal/model"
	"habit-game/internal/repository"
)

var (
	ErrExpSumInvalid    = errors.New("total exp_per_done must equal 100")
	ErrExpValueInvalid  = errors.New("each exp_per_done must be at least 1")
	ErrHabitNameEmpty   = errors.New("habit name must not be empty")
	ErrHabitNameTooLong = errors.New("habit name must be at most 30 characters")
	// Only active habits are compared; a deleted habit's name can be reused.
	// It is the repository's error, so a duplicate the repository finds
	// (e.g. after a concurrent add) is reported the same way.
	ErrHabitNameDuplicate = repository.ErrHabitNameDuplicate
	// Every habit needs exp_per_done of at least 1 and the total is 100,
	// so there can be at most 100 habits.
	ErrHabitLimitReached = errors.New("cannot add more than 100 habits")
	// ErrHabitNotFound is the repository's error, so a habit that is missing
	// or already deleted is reported the same way whichever layer notices it.
	ErrHabitNotFound = repository.ErrHabitNotFound
	// ErrHabitsChanged is the repository's error for a change computed from
	// habits that another tab has added or deleted since.
	ErrHabitsChanged = repository.ErrHabitsChanged
)

const maxHabitNameLength = 30

// SettingsError reports every invalid input of UpdateSettings, so that each
// error can be shown next to its input. The values are the Err* validation
// errors above.
type SettingsError struct {
	Names map[int64]error // keyed by habit id
	Exps  map[int64]error // keyed by habit id
	Total error           // ErrExpSumInvalid, or nil
}

func (e *SettingsError) Error() string {
	return fmt.Sprintf("invalid settings: names %v, exps %v, total %v", e.Names, e.Exps, e.Total)
}

// Unwrap returns the individual errors, so errors.Is matches any of them.
func (e *SettingsError) Unwrap() []error {
	errs := make([]error, 0, len(e.Names)+len(e.Exps)+1)
	for _, err := range e.Names {
		errs = append(errs, err)
	}
	for _, err := range e.Exps {
		errs = append(errs, err)
	}
	if e.Total != nil {
		errs = append(errs, e.Total)
	}
	return errs
}

func (e *SettingsError) hasErrors() bool {
	return len(e.Names) > 0 || len(e.Exps) > 0 || e.Total != nil
}

type HabitService interface {
	FindAll(ctx context.Context) ([]model.Habit, error)
	Add(ctx context.Context, name string) error
	Delete(ctx context.Context, id int64) error
	UpdateSettings(ctx context.Context, habits []model.Habit) error
	Distribute(ctx context.Context) error
}

type DefaultHabitService struct {
	repo repository.HabitRepository
}

func NewHabitService(repo repository.HabitRepository) *DefaultHabitService {
	return &DefaultHabitService{repo: repo}
}

// UpdateSettings updates the name and exp_per_done of the given habits.
// Names must be unique among the given habits, so names can be swapped in
// one save. Invalid input is reported as a *SettingsError.
func (s *DefaultHabitService) UpdateSettings(ctx context.Context, habits []model.Habit) error {
	normalized := make([]model.Habit, len(habits))
	invalid := &SettingsError{Names: map[int64]error{}, Exps: map[int64]error{}}
	seen := make(map[string]bool, len(habits))
	var sum int
	for i, h := range habits {
		name, err := normalizeHabitName(h.Name)
		switch {
		case err != nil:
			invalid.Names[h.ID] = err
		case seen[name]:
			invalid.Names[h.ID] = ErrHabitNameDuplicate
		default:
			seen[name] = true
		}
		if h.ExpPerDone < 1 {
			invalid.Exps[h.ID] = ErrExpValueInvalid
		}
		// A value above totalExpPerDone can never be part of a valid total,
		// and adding it to sum could overflow int and wrap around to 100.
		if h.ExpPerDone > totalExpPerDone {
			invalid.Total = ErrExpSumInvalid
		} else {
			sum += h.ExpPerDone
		}
		h.Name = name
		normalized[i] = h
	}
	// With no habits there is nothing to add up to totalExpPerDone.
	if len(habits) > 0 && sum != totalExpPerDone {
		invalid.Total = ErrExpSumInvalid
	}
	if invalid.hasErrors() {
		return invalid
	}

	if err := s.repo.UpdateSettings(ctx, normalized); err != nil {
		return fmt.Errorf("update settings: %w", err)
	}
	return nil
}

// Distribute redistributes exp_per_done evenly among all habits.
func (s *DefaultHabitService) Distribute(ctx context.Context) error {
	habits, err := s.repo.FindAll(ctx)
	if err != nil {
		return fmt.Errorf("find all habits: %w", err)
	}

	if err := s.repo.UpdateExpPerDone(ctx, distributeAmong(habits)); err != nil {
		return fmt.Errorf("update exp_per_done: %w", err)
	}
	return nil
}

// Add adds a habit and redistributes exp_per_done evenly among all habits.
func (s *DefaultHabitService) Add(ctx context.Context, name string) error {
	name, err := normalizeHabitName(name)
	if err != nil {
		return err
	}

	habits, err := s.repo.FindAll(ctx)
	if err != nil {
		return fmt.Errorf("find all habits: %w", err)
	}
	if len(habits) >= totalExpPerDone {
		return ErrHabitLimitReached
	}
	for _, h := range habits {
		if h.Name == name {
			return ErrHabitNameDuplicate
		}
	}

	// The new habit gets the largest id, so it takes the last value.
	values := DistributeEvenly(len(habits) + 1)
	if err := s.repo.Add(ctx, name, values[len(habits)], expByID(habits, values)); err != nil {
		return fmt.Errorf("add habit: %w", err)
	}
	return nil
}

// Delete soft-deletes a habit and redistributes exp_per_done evenly among the
// remaining habits.
func (s *DefaultHabitService) Delete(ctx context.Context, id int64) error {
	habits, err := s.repo.FindAll(ctx)
	if err != nil {
		return fmt.Errorf("find all habits: %w", err)
	}

	remaining := make([]model.Habit, 0, len(habits))
	for _, h := range habits {
		if h.ID != id {
			remaining = append(remaining, h)
		}
	}
	if len(remaining) == len(habits) {
		return ErrHabitNotFound
	}

	if err := s.repo.SoftDelete(ctx, id, distributeAmong(remaining)); err != nil {
		return fmt.Errorf("soft delete habit: %w", err)
	}
	return nil
}

func (s *DefaultHabitService) FindAll(ctx context.Context) ([]model.Habit, error) {
	habits, err := s.repo.FindAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("find all habits: %w", err)
	}

	return habits, nil
}

// normalizeHabitName trims surrounding whitespace and validates the length.
func normalizeHabitName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", ErrHabitNameEmpty
	}
	if utf8.RuneCountInString(name) > maxHabitNameLength {
		return "", ErrHabitNameTooLong
	}
	return name, nil
}
