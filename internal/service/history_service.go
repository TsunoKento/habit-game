package service

import (
	"context"
	"fmt"
	"slices"
	"time"

	"habit-game/internal/model"
)

const (
	// MonthLayout is the format of the month that BuildHistory takes.
	MonthLayout = "2006-01"
	// historyPastMonths is how many months before the current one can be shown.
	historyPastMonths = 6
)

type habitFinder interface {
	FindAll(ctx context.Context) ([]model.Habit, error)
}

type dateRangeFinder interface {
	FindByDateRange(ctx context.Context, from, to string) (map[string]map[int64]bool, error)
}

type HistoryService struct {
	habits  habitFinder
	records dateRangeFinder
	now     func() time.Time
}

func NewHistoryService(habits habitFinder, records dateRangeFinder, now func() time.Time) *HistoryService {
	if now == nil {
		now = time.Now
	}
	return &HistoryService{habits: habits, records: records, now: now}
}

// BuildHistory returns the history of the given month (YYYY-MM), or of the
// current month if month is not one of the selectable months.
func (s *HistoryService) BuildHistory(ctx context.Context, month string) (*model.HistoryData, error) {
	habits, err := s.habits.FindAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("find habits: %w", err)
	}

	today := s.now().In(JST)
	months := selectableMonths(today)
	if !slices.Contains(months, month) {
		month = today.Format(MonthLayout)
	}

	from, err := time.ParseInLocation(MonthLayout, month, JST)
	if err != nil {
		return nil, fmt.Errorf("parse month: %w", err)
	}
	to := from.AddDate(0, 1, -1)
	if to.After(today) {
		to = today
	}

	fromStr := from.Format(time.DateOnly)
	toStr := to.Format(time.DateOnly)

	records, err := s.records.FindByDateRange(ctx, fromStr, toStr)
	if err != nil {
		return nil, fmt.Errorf("find records: %w", err)
	}

	addedDates := make(map[int64]string, len(habits))
	for _, h := range habits {
		addedDates[h.ID] = dateKey(h.CreatedAt)
	}

	var rows []model.HistoryRow
	for d := to; !d.Before(from); d = d.AddDate(0, 0, -1) {
		dateStr := d.Format(time.DateOnly)
		row := model.HistoryRow{Date: dateStr, DoneByHabit: records[dateStr]}
		for _, h := range habits {
			// YYYY-MM-DD strings compare in date order.
			if dateStr < addedDates[h.ID] && !row.DoneByHabit[h.ID] {
				if row.BeforeAdded == nil {
					row.BeforeAdded = make(map[int64]bool)
				}
				row.BeforeAdded[h.ID] = true
			}
		}
		rows = append(rows, row)
	}

	return &model.HistoryData{
		Habits:        habits,
		Rows:          rows,
		Months:        months,
		SelectedMonth: month,
	}, nil
}

// selectableMonths returns the months (YYYY-MM) that the history can show,
// from the oldest to the current one.
func selectableMonths(today time.Time) []string {
	months := make([]string, 0, historyPastMonths+1)
	for i := historyPastMonths; i >= 0; i-- {
		// Counting back from today itself would skip short months: February 31
		// normalizes to March.
		first := time.Date(today.Year(), today.Month()-time.Month(i), 1, 0, 0, 0, 0, JST)
		months = append(months, first.Format(MonthLayout))
	}
	return months
}
