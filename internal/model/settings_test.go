package model_test

import (
	"math"
	"testing"

	"habit-game/internal/model"
)

func TestSettingsData_TotalExp(t *testing.T) {
	tests := []struct {
		name   string
		values []int
		want   string
	}{
		{"合計100", []int{33, 33, 34}, "100"},
		{"習慣なし", nil, "0"},
		// After a failed save the values are as typed. These would wrap
		// around to 100 if summed as int.
		{"int に収まらない合計", []int{math.MaxInt64, math.MaxInt64, 102}, "18446744073709551716"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var data model.SettingsData
			for i, v := range tt.values {
				data.Habits = append(data.Habits, model.Habit{ID: int64(i + 1), ExpPerDone: v})
			}

			if got := data.TotalExp(); got != tt.want {
				t.Errorf("TotalExp() = %q, want %q", got, tt.want)
			}
		})
	}
}
