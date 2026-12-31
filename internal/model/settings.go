package model

import "math/big"

type SettingsData struct {
	Habits []Habit

	// Notice is the message shown after a successful action, e.g. "保存しました".
	Notice string
	// Error is shown at the top when it belongs to no input, e.g. the habit
	// to delete was already deleted.
	Error string

	// Error messages shown under the input they belong to.
	NameErrors map[int64]string // keyed by habit id
	ExpErrors  map[int64]string // keyed by habit id
	TotalError string
	AddError   string

	// ExpInputs are the exp_per_done values as typed, keyed by habit id. They
	// are shown instead of Habits' ExpPerDone after a failed save, so that an
	// empty or non-numeric value is not replaced with 0.
	ExpInputs map[int64]string
	// SavedNames are the names as saved, keyed by habit id. After a failed
	// save, Habits hold the typed names, but the delete button still deletes
	// the habit under its saved name.
	SavedNames map[int64]string
	// UnachievedCounts are the numbers of unachieved achievements that are
	// hidden when the habit is deleted, keyed by habit id.
	UnachievedCounts map[int64]int

	// NewHabitName is the name kept in the add form after a failed add.
	NewHabitName string
}

// SavedName returns the saved name of h.
func (d SettingsData) SavedName(h Habit) string {
	if name, ok := d.SavedNames[h.ID]; ok {
		return name
	}
	return h.Name
}

// TotalExp returns the sum of exp_per_done over Habits, as shown on the page.
// After a failed save the values are as typed and their int sum can wrap
// around (even to 100), so it is summed exactly.
func (d SettingsData) TotalExp() string {
	total := new(big.Int)
	for _, h := range d.Habits {
		total.Add(total, big.NewInt(int64(h.ExpPerDone)))
	}
	return total.String()
}
