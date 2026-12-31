package model

import (
	"fmt"
	"time"
)

type Achievement struct {
	ID         int64
	Target     int
	Reward     string
	AchievedAt time.Time // zero while unachieved
	// AchievedDate is AchievedAt as a JST date (YYYY-MM-DD), for display.
	AchievedDate string
}

// Title returns the condition and the target as shown on the pages.
// Achievements have no name of their own.
func (a Achievement) Title() string {
	return fmt.Sprintf("総合 Lv.%d に到達", a.Target)
}

type AchievementList struct {
	// Level is the current total level.
	Level      int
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

	// NewTarget and NewReward are the values kept in the add form after a
	// failed add. NewTarget is as typed, so it may not be a number.
	NewTarget string
	NewReward string

	// EditedID is the achievement whose reward could not be saved. Its input
	// keeps EditedReward as typed and shows EditError. It is 0 otherwise.
	EditedID     int64
	EditedReward string
	EditError    string
}
