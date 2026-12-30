package service_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"habit-game/internal/model"
	"habit-game/internal/service"
)

type stubHabitFinder struct {
	habits []model.Habit
	err    error
}

func (s *stubHabitFinder) FindAll(_ context.Context) ([]model.Habit, error) {
	return s.habits, s.err
}

type stubDateRangeFinder struct {
	result map[string]map[int64]bool
	err    error
}

func (s *stubDateRangeFinder) FindByDateRange(_ context.Context, from, to string) (map[string]map[int64]bool, error) {
	inRange := make(map[string]map[int64]bool)
	for date, done := range s.result {
		if from <= date && date <= to {
			inRange[date] = done
		}
	}
	return inRange, s.err
}

func fixedNow(year int, month time.Month, day int) func() time.Time {
	return func() time.Time {
		return time.Date(year, month, day, 12, 0, 0, 0, service.JST)
	}
}

func TestHistoryService_BuildHistory_Month(t *testing.T) {
	habits := []model.Habit{
		{ID: 1, Name: "早起き"},
		{ID: 2, Name: "英語学習"},
	}
	records := map[string]map[int64]bool{
		"2026-04-01": {1: true, 2: true},
		"2026-04-03": {1: true},
	}

	svc := service.NewHistoryService(
		&stubHabitFinder{habits: habits},
		&stubDateRangeFinder{result: records},
		fixedNow(2026, time.April, 5),
	)

	data, err := svc.BuildHistory(context.Background(), "2026-04")
	if err != nil {
		t.Fatalf("BuildHistory: %v", err)
	}

	if data.SelectedMonth != "2026-04" {
		t.Errorf("SelectedMonth = %q, want %q", data.SelectedMonth, "2026-04")
	}
	if len(data.Habits) != 2 {
		t.Fatalf("expected 2 habits, got %d", len(data.Habits))
	}
	// 当月1日〜今日 = 5日分の行
	if len(data.Rows) != 5 {
		t.Fatalf("expected 5 rows, got %d", len(data.Rows))
	}
	// 4/1 の habit 1 は達成
	found := false
	for _, row := range data.Rows {
		if row.Date == "2026-04-01" {
			found = true
			if !row.DoneByHabit[1] {
				t.Error("expected habit 1 done on 2026-04-01")
			}
			if !row.DoneByHabit[2] {
				t.Error("expected habit 2 done on 2026-04-01")
			}
		}
		if row.Date == "2026-04-02" {
			if row.DoneByHabit[1] {
				t.Error("expected habit 1 not done on 2026-04-02")
			}
		}
	}
	if !found {
		t.Error("2026-04-01 row not found")
	}
}

func TestHistoryService_BuildHistory_PastMonth(t *testing.T) {
	tests := []struct {
		name      string
		month     string
		wantFirst string
		wantLast  string
		wantRows  int
	}{
		{"先月は1日から末日まで", "2026-02", "2026-02-28", "2026-02-01", 28},
		{"6か月前の月も1日から末日まで", "2025-09", "2025-09-30", "2025-09-01", 30},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := service.NewHistoryService(
				&stubHabitFinder{habits: []model.Habit{{ID: 1, Name: "早起き"}}},
				&stubDateRangeFinder{result: map[string]map[int64]bool{
					tt.wantFirst: {1: true},
					tt.wantLast:  {1: true},
				}},
				fixedNow(2026, time.March, 12),
			)

			data, err := svc.BuildHistory(context.Background(), tt.month)
			if err != nil {
				t.Fatalf("BuildHistory: %v", err)
			}

			if data.SelectedMonth != tt.month {
				t.Errorf("SelectedMonth = %q, want %q", data.SelectedMonth, tt.month)
			}
			if len(data.Rows) != tt.wantRows {
				t.Fatalf("expected %d rows, got %d", tt.wantRows, len(data.Rows))
			}
			first, last := data.Rows[0], data.Rows[len(data.Rows)-1]
			if first.Date != tt.wantFirst || !first.DoneByHabit[1] {
				t.Errorf("first row = %+v, want %s done", first, tt.wantFirst)
			}
			if last.Date != tt.wantLast || !last.DoneByHabit[1] {
				t.Errorf("last row = %+v, want %s done", last, tt.wantLast)
			}
		})
	}
}

func TestHistoryService_BuildHistory_DescendingOrder(t *testing.T) {
	habits := []model.Habit{
		{ID: 1, Name: "早起き"},
	}

	svc := service.NewHistoryService(
		&stubHabitFinder{habits: habits},
		&stubDateRangeFinder{result: map[string]map[int64]bool{}},
		fixedNow(2026, time.April, 3),
	)

	data, err := svc.BuildHistory(context.Background(), "2026-04")
	if err != nil {
		t.Fatalf("BuildHistory: %v", err)
	}

	// 3日分: 4/3, 4/2, 4/1 の順（新しい順）
	if len(data.Rows) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(data.Rows))
	}
	if data.Rows[0].Date != "2026-04-03" {
		t.Errorf("first row = %q, want %q", data.Rows[0].Date, "2026-04-03")
	}
	if data.Rows[2].Date != "2026-04-01" {
		t.Errorf("last row = %q, want %q", data.Rows[2].Date, "2026-04-01")
	}
}

func TestHistoryService_BuildHistory_MarksDaysBeforeHabitWasAdded(t *testing.T) {
	habits := []model.Habit{
		{ID: 1, Name: "早起き", CreatedAt: time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)},
		// UTC 4/2 15:30 は JST 4/3 0:30 なので、追加日は 4/3
		{ID: 2, Name: "読書", CreatedAt: time.Date(2026, time.April, 2, 15, 30, 0, 0, time.UTC)},
	}
	records := map[string]map[int64]bool{
		// 追加日より前でも記録があれば達成扱い
		"2026-04-01": {2: true},
	}

	svc := service.NewHistoryService(
		&stubHabitFinder{habits: habits},
		&stubDateRangeFinder{result: records},
		fixedNow(2026, time.April, 5),
	)

	data, err := svc.BuildHistory(context.Background(), "2026-04")
	if err != nil {
		t.Fatalf("BuildHistory: %v", err)
	}

	wantBeforeAdded := map[string]bool{
		"2026-04-05": false,
		"2026-04-04": false,
		"2026-04-03": false, // 追加日
		"2026-04-02": true,
		"2026-04-01": false, // 記録がある
	}
	if len(data.Rows) != len(wantBeforeAdded) {
		t.Fatalf("expected %d rows, got %d", len(wantBeforeAdded), len(data.Rows))
	}
	for _, row := range data.Rows {
		if got := row.BeforeAdded[2]; got != wantBeforeAdded[row.Date] {
			t.Errorf("%s: BeforeAdded[2] = %v, want %v", row.Date, got, wantBeforeAdded[row.Date])
		}
		if row.BeforeAdded[1] {
			t.Errorf("%s: BeforeAdded[1] = true, want false", row.Date)
		}
	}
}

func TestHistoryService_BuildHistory_MarksDaysBeforeHabitWasAddedInPastMonth(t *testing.T) {
	svc := service.NewHistoryService(
		&stubHabitFinder{habits: []model.Habit{
			{ID: 1, Name: "読書", CreatedAt: time.Date(2026, time.January, 30, 0, 0, 0, 0, time.UTC)},
		}},
		&stubDateRangeFinder{},
		fixedNow(2026, time.March, 12),
	)

	// 追加した月は、追加日より前だけが空欄になる
	added, err := svc.BuildHistory(context.Background(), "2026-01")
	if err != nil {
		t.Fatalf("BuildHistory: %v", err)
	}
	for _, row := range added.Rows {
		if want := row.Date < "2026-01-30"; row.BeforeAdded[1] != want {
			t.Errorf("%s: BeforeAdded[1] = %v, want %v", row.Date, row.BeforeAdded[1], want)
		}
	}

	// 追加した月より前の月は、すべて空欄になる
	before, err := svc.BuildHistory(context.Background(), "2025-12")
	if err != nil {
		t.Fatalf("BuildHistory: %v", err)
	}
	if len(before.Rows) != 31 {
		t.Fatalf("expected 31 rows, got %d", len(before.Rows))
	}
	for _, row := range before.Rows {
		if !row.BeforeAdded[1] {
			t.Errorf("%s: BeforeAdded[1] = false, want true", row.Date)
		}
	}
}

func TestHistoryService_BuildHistory_FallsBackToCurrentMonth(t *testing.T) {
	tests := []struct {
		name  string
		month string
	}{
		{"指定なし", ""},
		{"7か月前", "2025-08"},
		{"未来の月", "2026-04"},
		{"存在しない月", "2026-13"},
		{"ゼロ埋めなし", "2026-2"},
		{"月でない値", "week"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := service.NewHistoryService(
				&stubHabitFinder{habits: []model.Habit{{ID: 1, Name: "早起き"}}},
				&stubDateRangeFinder{},
				fixedNow(2026, time.March, 12),
			)

			data, err := svc.BuildHistory(context.Background(), tt.month)
			if err != nil {
				t.Fatalf("BuildHistory: %v", err)
			}

			if data.SelectedMonth != "2026-03" {
				t.Errorf("SelectedMonth = %q, want %q", data.SelectedMonth, "2026-03")
			}
			// 当月1日〜今日 = 12日分の行
			if len(data.Rows) != 12 {
				t.Errorf("expected 12 rows, got %d", len(data.Rows))
			}
		})
	}
}

func TestHistoryService_BuildHistory_ListsMonthsOldestFirst(t *testing.T) {
	tests := []struct {
		name string
		now  func() time.Time
		want []string
	}{
		{
			"年をまたぐ",
			fixedNow(2026, time.March, 12),
			[]string{"2025-09", "2025-10", "2025-11", "2025-12", "2026-01", "2026-02", "2026-03"},
		},
		{
			"31日でも日数の少ない月を飛ばさない",
			fixedNow(2026, time.August, 31),
			[]string{"2026-02", "2026-03", "2026-04", "2026-05", "2026-06", "2026-07", "2026-08"},
		},
		{
			"UTC では前月でも JST で月が変わっていれば当月とする",
			func() time.Time { return time.Date(2026, time.March, 31, 15, 0, 0, 0, time.UTC) },
			[]string{"2025-10", "2025-11", "2025-12", "2026-01", "2026-02", "2026-03", "2026-04"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := service.NewHistoryService(&stubHabitFinder{}, &stubDateRangeFinder{}, tt.now)

			data, err := svc.BuildHistory(context.Background(), "")
			if err != nil {
				t.Fatalf("BuildHistory: %v", err)
			}

			if !slices.Equal(data.Months, tt.want) {
				t.Errorf("Months = %v, want %v", data.Months, tt.want)
			}
		})
	}
}
