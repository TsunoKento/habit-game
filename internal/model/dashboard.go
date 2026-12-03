package model

type HabitCard struct {
	ID     int64
	Name   string
	Done   bool
	Streak int
}

type DashboardData struct {
	Today      string
	TotalLevel int
	TotalExp   int
	Habits     []HabitCard
	// Error is shown above the habit list, e.g. after trying to mark a
	// deleted habit as done from a page opened before it was deleted.
	Error string
}
