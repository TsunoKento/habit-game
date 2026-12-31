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
}
