package service

import (
	"time"

	"habit-game/internal/model"
)

// HabitsAddedBy returns, in order, the habits that had been added by date
// (compared as JST dates), leaving out habits added after it.
func HabitsAddedBy(habits []model.Habit, date time.Time) []model.Habit {
	day := dateKey(date)
	added := make([]model.Habit, 0, len(habits))
	for _, h := range habits {
		// YYYY-MM-DD strings compare in date order.
		if dateKey(h.CreatedAt) <= day {
			added = append(added, h)
		}
	}
	return added
}
