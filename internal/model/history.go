package model

type HistoryRow struct {
	Date        string
	DoneByHabit map[int64]bool
	// BeforeAdded marks habits that had not been added yet on Date and have
	// no record on that day. Such cells are shown blank, unlike "not done".
	BeforeAdded map[int64]bool
}

type HistoryData struct {
	Habits       []Habit
	Rows         []HistoryRow
	CurrentRange string
}
