package model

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

	// NewHabitName is the name kept in the add form after a failed add.
	NewHabitName string
}

// TotalExp returns the sum of exp_per_done over Habits.
func (d SettingsData) TotalExp() int {
	var total int
	for _, h := range d.Habits {
		total += h.ExpPerDone
	}
	return total
}
