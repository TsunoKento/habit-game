package model

type HistoryRow struct {
	Date        string
	DoneByHabit map[int64]bool
	// BeforeAdded marks habits that had not been added yet on Date and have
	// no record on that day. Such cells are shown blank, unlike "not done".
	BeforeAdded map[int64]bool
}

type HistoryData struct {
	// Months lists the selectable months (YYYY-MM), oldest first.
	Months []string
	// SelectedMonth is the month shown in Rows (YYYY-MM).
	Habits        []Habit
	Rows          []HistoryRow
	SelectedMonth string
}
