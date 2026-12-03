package service_test

import (
	"slices"
	"testing"
	"time"

	"habit-game/internal/model"
	"habit-game/internal/service"
)

func TestHabitsAddedBy_ExcludesHabitsAddedAfterTheDate(t *testing.T) {
	habits := []model.Habit{
		{ID: 1, Name: "前日に追加", CreatedAt: time.Date(2026, 3, 19, 12, 0, 0, 0, time.UTC)},
		// 2026-03-20 00:30 JST
		{ID: 2, Name: "当日に追加", CreatedAt: time.Date(2026, 3, 19, 15, 30, 0, 0, time.UTC)},
		// 2026-03-21 01:00 JST（UTC ではまだ 3/20）
		{ID: 3, Name: "翌日に追加", CreatedAt: time.Date(2026, 3, 20, 16, 0, 0, 0, time.UTC)},
	}
	date := time.Date(2026, 3, 20, 0, 0, 0, 0, service.JST)

	got := service.HabitsAddedBy(habits, date)

	var gotIDs []int64
	for _, h := range got {
		gotIDs = append(gotIDs, h.ID)
	}
	if want := []int64{1, 2}; !slices.Equal(gotIDs, want) {
		t.Fatalf("HabitsAddedBy IDs = %v, want %v", gotIDs, want)
	}
}

func TestHabitsAddedBy_ReturnsNoHabitsWhenAllWereAddedLater(t *testing.T) {
	habits := []model.Habit{
		{ID: 1, Name: "早起き", CreatedAt: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)},
	}
	date := time.Date(2026, 3, 20, 0, 0, 0, 0, service.JST)

	if got := service.HabitsAddedBy(habits, date); len(got) != 0 {
		t.Fatalf("HabitsAddedBy = %+v, want no habits", got)
	}
}
