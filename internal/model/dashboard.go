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
	// Achieved are the achievements just achieved, shown above the habit list.
	Achieved []Achievement
	// Error is shown above the habit list, e.g. after trying to mark a
	// deleted habit as done from a page opened before it was deleted.
	Error string
}

// DayData は過去日画面の表示データ。
type DayData struct {
	Date     string // 表示用（例: 2026年03月20日(金)）
	DateKey  string // URL 用（例: 2026-03-20）
	MonthKey string // 履歴に戻るリンク用（例: 2026-03）
	Habits   []HabitCard
	// Achieved are the achievements just achieved, shown above the habit list.
	Achieved []Achievement
	// Error is shown above the habit list, e.g. after trying to mark a
	// deleted habit as done from a page opened before it was deleted.
	Error string
}
