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
}

// DayData は過去日画面の表示データ。
type DayData struct {
	Date    string // 表示用（例: 2026年03月20日(金)）
	DateKey string // URL 用（例: 2026-03-20）
	Habits  []HabitCard
}
