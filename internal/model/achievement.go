package model

import (
	"fmt"
	"time"
)

// The conditions of an achievement, as stored in achievements.type.
const (
	// AchievementTypeLevel is reaching a total level.
	AchievementTypeLevel = "level"
	// AchievementTypeStreak is doing one habit on consecutive days.
	AchievementTypeStreak = "streak"
)

type Achievement struct {
	ID   int64
	Type string
	// HabitID and HabitName are the habit of a streak, and zero otherwise.
	HabitID   int64
	HabitName string
	Target    int
	// Current is the value compared with Target, filled in while unachieved.
	Current    int
	Reward     string
	AchievedAt time.Time // zero while unachieved
	// AchievedDate is AchievedAt as a JST date (YYYY-MM-DD), for display.
	AchievedDate string
}

// Title returns the condition and the target as shown on the pages.
// Achievements have no name of their own.
func (a Achievement) Title() string {
	if a.Type == AchievementTypeStreak {
		return fmt.Sprintf("「%s」を%d日連続で達成", a.HabitName, a.Target)
	}
	return fmt.Sprintf("総合 Lv.%d に到達", a.Target)
}

// CurrentText returns Current as shown on the pages.
func (a Achievement) CurrentText() string {
	if a.Type == AchievementTypeStreak {
		return fmt.Sprintf("%d日連続", a.Current)
	}
	return fmt.Sprintf("Lv.%d", a.Current)
}

type AchievementList struct {
	// Habits are the habits that a new streak achievement can be for.
	Habits     []Habit
	Unachieved []Achievement
	Achieved   []Achievement
}

type AchievementsData struct {
	AchievementList

	// Notice is the message shown after a successful action, e.g. "追加しました".
	Notice string
	// Error is shown at the top when it belongs to no input, e.g. the
	// achievement to delete was already deleted.
	Error string

	// Error messages shown under the input of the add form they belong to.
	TypeError   string
	TargetError string
	RewardError string

	// NewType, NewTarget and NewReward are the values kept in the add form
	// after a failed add, as submitted. NewType may not be an option, e.g. a habit
	// deleted meanwhile, and NewTarget may not be a number.
	NewType   string
	NewTarget string
	NewReward string

	// EditedID is the achievement whose reward could not be saved. Its input
	// keeps EditedReward as typed and shows EditError. It is 0 otherwise.
	EditedID     int64
	EditedReward string
	EditError    string
}
