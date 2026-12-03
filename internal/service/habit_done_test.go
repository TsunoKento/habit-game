package service_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"habit-game/internal/repository"
	"habit-game/internal/service"
)

type dailyRecordRepositoryMock struct {
	findDoneHabitIDsByDateFn func(ctx context.Context, date string) (map[int64]bool, error)
	findDatesByHabitIDFn     func(ctx context.Context, habitID int64) ([]string, error)
	createFn                 func(ctx context.Context, habitID int64, date string) error
	deleteFn                 func(ctx context.Context, habitID int64, date string) error
}

func (m *dailyRecordRepositoryMock) FindDatesByHabitID(ctx context.Context, habitID int64) ([]string, error) {
	if m.findDatesByHabitIDFn != nil {
		return m.findDatesByHabitIDFn(ctx, habitID)
	}
	return nil, nil
}

func (m *dailyRecordRepositoryMock) FindDoneHabitIDsByDate(ctx context.Context, date string) (map[int64]bool, error) {
	if m.findDoneHabitIDsByDateFn != nil {
		return m.findDoneHabitIDsByDateFn(ctx, date)
	}
	return map[int64]bool{}, nil
}

func (m *dailyRecordRepositoryMock) Create(ctx context.Context, habitID int64, date string) error {
	if m.createFn != nil {
		return m.createFn(ctx, habitID, date)
	}
	return nil
}

func (m *dailyRecordRepositoryMock) DeleteByHabitAndDate(ctx context.Context, habitID int64, date string) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, habitID, date)
	}
	return nil
}

func TestHabitDoneService_MarkDoneCreatesRecord(t *testing.T) {
	tokyoNow := time.Date(2026, 3, 26, 8, 30, 0, 0, time.FixedZone("JST", 9*60*60))

	var gotHabitID int64
	var gotDate string
	repo := &dailyRecordRepositoryMock{
		createFn: func(ctx context.Context, habitID int64, date string) error {
			gotHabitID = habitID
			gotDate = date
			return nil
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time { return tokyoNow })

	if err := svc.MarkDone(context.Background(), 3); err != nil {
		t.Fatalf("MarkDone: %v", err)
	}
	if gotHabitID != 3 {
		t.Fatalf("Create habitID = %d, want 3", gotHabitID)
	}
	if gotDate != "2026-03-26" {
		t.Fatalf("Create date = %q, want 2026-03-26", gotDate)
	}
}

func TestHabitDoneService_MarkDoneOnCreatesRecordForPastDate(t *testing.T) {
	tokyoNow := time.Date(2026, 3, 26, 8, 30, 0, 0, service.JST)

	var gotHabitID int64
	var gotDate string
	repo := &dailyRecordRepositoryMock{
		createFn: func(ctx context.Context, habitID int64, date string) error {
			gotHabitID = habitID
			gotDate = date
			return nil
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time { return tokyoNow })

	past := time.Date(2026, 3, 20, 0, 0, 0, 0, service.JST)
	if err := svc.MarkDoneOn(context.Background(), 2, past); err != nil {
		t.Fatalf("MarkDoneOn: %v", err)
	}
	if gotHabitID != 2 {
		t.Fatalf("Create habitID = %d, want 2", gotHabitID)
	}
	if gotDate != "2026-03-20" {
		t.Fatalf("Create date = %q, want 2026-03-20", gotDate)
	}
}

func TestHabitDoneService_MarkDoneOnRejectsFutureDate(t *testing.T) {
	tokyoNow := time.Date(2026, 3, 26, 23, 59, 0, 0, service.JST)

	created := false
	repo := &dailyRecordRepositoryMock{
		createFn: func(ctx context.Context, habitID int64, date string) error {
			created = true
			return nil
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time { return tokyoNow })

	tomorrow := time.Date(2026, 3, 27, 0, 0, 0, 0, service.JST)
	err := svc.MarkDoneOn(context.Background(), 1, tomorrow)
	if !errors.Is(err, service.ErrFutureDate) {
		t.Fatalf("MarkDoneOn error = %v, want %v", err, service.ErrFutureDate)
	}
	if created {
		t.Fatal("Create was called for a future date")
	}
}

func TestHabitDoneService_MarkDoneIsIdempotent(t *testing.T) {
	callCount := 0
	repo := &dailyRecordRepositoryMock{
		createFn: func(ctx context.Context, habitID int64, date string) error {
			callCount++
			return nil
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time {
		return time.Date(2026, 3, 26, 9, 0, 0, 0, time.UTC)
	})

	if err := svc.MarkDone(context.Background(), 1); err != nil {
		t.Fatalf("first MarkDone: %v", err)
	}
	if err := svc.MarkDone(context.Background(), 1); err != nil {
		t.Fatalf("second MarkDone: %v", err)
	}
	if callCount != 2 {
		t.Fatalf("Create call count = %d, want 2", callCount)
	}
}

func TestHabitDoneService_DoneHabitIDsReturnsDoneSet(t *testing.T) {
	tokyoNow := time.Date(2026, 3, 26, 8, 30, 0, 0, time.FixedZone("JST", 9*60*60))

	repo := &dailyRecordRepositoryMock{
		findDoneHabitIDsByDateFn: func(ctx context.Context, date string) (map[int64]bool, error) {
			if date != "2026-03-26" {
				t.Fatalf("unexpected date %q", date)
			}
			return map[int64]bool{1: true, 3: true}, nil
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time { return tokyoNow })

	ids, err := svc.DoneHabitIDs(context.Background())
	if err != nil {
		t.Fatalf("DoneHabitIDs: %v", err)
	}
	if !ids[1] {
		t.Error("expected habit 1 to be done")
	}
	if ids[2] {
		t.Error("expected habit 2 to not be done")
	}
	if !ids[3] {
		t.Error("expected habit 3 to be done")
	}
}

func TestHabitDoneService_DoneHabitIDsOnReturnsDoneSetForDate(t *testing.T) {
	tokyoNow := time.Date(2026, 3, 26, 8, 30, 0, 0, service.JST)

	var gotDate string
	repo := &dailyRecordRepositoryMock{
		findDoneHabitIDsByDateFn: func(ctx context.Context, date string) (map[int64]bool, error) {
			gotDate = date
			return map[int64]bool{2: true}, nil
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time { return tokyoNow })

	past := time.Date(2026, 3, 20, 0, 0, 0, 0, service.JST)
	ids, err := svc.DoneHabitIDsOn(context.Background(), past)
	if err != nil {
		t.Fatalf("DoneHabitIDsOn: %v", err)
	}
	if gotDate != "2026-03-20" {
		t.Fatalf("FindDoneHabitIDsByDate date = %q, want 2026-03-20", gotDate)
	}
	if !ids[2] || len(ids) != 1 {
		t.Fatalf("ids = %v, want map[2:true]", ids)
	}
}

func TestHabitDoneService_DoneHabitIDsOnRejectsFutureDate(t *testing.T) {
	tokyoNow := time.Date(2026, 3, 26, 23, 59, 0, 0, service.JST)

	svc := service.NewHabitDone(&dailyRecordRepositoryMock{}, func() time.Time { return tokyoNow })

	tomorrow := time.Date(2026, 3, 27, 0, 0, 0, 0, service.JST)
	_, err := svc.DoneHabitIDsOn(context.Background(), tomorrow)
	if !errors.Is(err, service.ErrFutureDate) {
		t.Fatalf("DoneHabitIDsOn error = %v, want %v", err, service.ErrFutureDate)
	}
}

func TestHabitDoneService_IsToday(t *testing.T) {
	tokyoNow := time.Date(2026, 3, 26, 23, 59, 0, 0, service.JST)
	svc := service.NewHabitDone(&dailyRecordRepositoryMock{}, func() time.Time { return tokyoNow })

	tests := map[string]struct {
		date time.Time
		want bool
	}{
		"today":     {time.Date(2026, 3, 26, 0, 0, 0, 0, service.JST), true},
		"yesterday": {time.Date(2026, 3, 25, 0, 0, 0, 0, service.JST), false},
		"tomorrow":  {time.Date(2026, 3, 27, 0, 0, 0, 0, service.JST), false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := svc.IsToday(tt.date); got != tt.want {
				t.Fatalf("IsToday(%s) = %v, want %v", tt.date.Format(time.DateOnly), got, tt.want)
			}
		})
	}
}

func TestHabitDoneService_MarkUndoneDeletesRecord(t *testing.T) {
	tokyoNow := time.Date(2026, 3, 26, 8, 30, 0, 0, time.FixedZone("JST", 9*60*60))

	var gotHabitID int64
	var gotDate string
	repo := &dailyRecordRepositoryMock{
		deleteFn: func(ctx context.Context, habitID int64, date string) error {
			gotHabitID = habitID
			gotDate = date
			return nil
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time { return tokyoNow })

	if err := svc.MarkUndone(context.Background(), 2); err != nil {
		t.Fatalf("MarkUndone: %v", err)
	}
	if gotHabitID != 2 {
		t.Fatalf("DeleteByHabitAndDate habitID = %d, want 2", gotHabitID)
	}
	if gotDate != "2026-03-26" {
		t.Fatalf("DeleteByHabitAndDate date = %q, want 2026-03-26", gotDate)
	}
}

func TestHabitDoneService_MarkUndoneReturnsRepositoryError(t *testing.T) {
	wantErr := errors.New("delete boom")
	repo := &dailyRecordRepositoryMock{
		deleteFn: func(ctx context.Context, habitID int64, date string) error {
			return wantErr
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time {
		return time.Date(2026, 3, 26, 9, 0, 0, 0, time.UTC)
	})

	err := svc.MarkUndone(context.Background(), 1)
	if !errors.Is(err, wantErr) {
		t.Fatalf("MarkUndone error = %v, want wrapped %v", err, wantErr)
	}
}

func TestHabitDoneService_ReportsDeletedHabitAsNotFound(t *testing.T) {
	notFound := func(context.Context, int64, string) error {
		return fmt.Errorf("habit 2: %w", repository.ErrHabitNotFound)
	}
	repo := &dailyRecordRepositoryMock{createFn: notFound, deleteFn: notFound}
	svc := service.NewHabitDone(repo, func() time.Time {
		return time.Date(2026, 3, 26, 9, 0, 0, 0, time.UTC)
	})

	if err := svc.MarkDone(context.Background(), 2); !errors.Is(err, service.ErrHabitNotFound) {
		t.Errorf("MarkDone error = %v, want ErrHabitNotFound", err)
	}
	if err := svc.MarkUndone(context.Background(), 2); !errors.Is(err, service.ErrHabitNotFound) {
		t.Errorf("MarkUndone error = %v, want ErrHabitNotFound", err)
	}
}

func TestHabitDoneService_MarkDoneReturnsRepositoryError(t *testing.T) {
	wantErr := errors.New("boom")
	repo := &dailyRecordRepositoryMock{
		createFn: func(ctx context.Context, habitID int64, date string) error {
			return wantErr
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time {
		return time.Date(2026, 3, 26, 9, 0, 0, 0, time.UTC)
	})

	err := svc.MarkDone(context.Background(), 1)
	if !errors.Is(err, wantErr) {
		t.Fatalf("MarkDone error = %v, want wrapped %v", err, wantErr)
	}
}

func TestHabitDoneService_Streak_ThreeConsecutiveDays(t *testing.T) {
	// 今日=2026-04-07、4/5,4/6,4/7 の3日連続
	repo := &dailyRecordRepositoryMock{
		findDatesByHabitIDFn: func(ctx context.Context, habitID int64) ([]string, error) {
			return []string{"2026-04-05", "2026-04-06", "2026-04-07"}, nil
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time {
		return time.Date(2026, 4, 7, 10, 0, 0, 0, time.FixedZone("JST", 9*60*60))
	})

	streak, err := svc.Streak(context.Background(), 1)
	if err != nil {
		t.Fatalf("Streak: %v", err)
	}
	if streak != 3 {
		t.Fatalf("streak = %d, want 3", streak)
	}
}

func TestHabitDoneService_Streak_TodayNotDone_YesterdayConsecutive(t *testing.T) {
	// 今日=2026-04-07 だが記録なし、昨日まで2日連続 → 2
	repo := &dailyRecordRepositoryMock{
		findDatesByHabitIDFn: func(ctx context.Context, habitID int64) ([]string, error) {
			return []string{"2026-04-05", "2026-04-06"}, nil
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time {
		return time.Date(2026, 4, 7, 10, 0, 0, 0, time.FixedZone("JST", 9*60*60))
	})

	streak, err := svc.Streak(context.Background(), 1)
	if err != nil {
		t.Fatalf("Streak: %v", err)
	}
	if streak != 2 {
		t.Fatalf("streak = %d, want 2", streak)
	}
}

func TestHabitDoneService_Streak_TodayAndYesterdayNotDone(t *testing.T) {
	// 今日=2026-04-07、昨日もなし、一昨日だけあり → 0
	repo := &dailyRecordRepositoryMock{
		findDatesByHabitIDFn: func(ctx context.Context, habitID int64) ([]string, error) {
			return []string{"2026-04-04", "2026-04-05"}, nil
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time {
		return time.Date(2026, 4, 7, 10, 0, 0, 0, time.FixedZone("JST", 9*60*60))
	})

	streak, err := svc.Streak(context.Background(), 1)
	if err != nil {
		t.Fatalf("Streak: %v", err)
	}
	if streak != 0 {
		t.Fatalf("streak = %d, want 0", streak)
	}
}

func TestHabitDoneService_Streak_GapInMiddle(t *testing.T) {
	// 今日=2026-04-07、4/4,4/6,4/7 → 4/5 が空白なので 2日連続
	repo := &dailyRecordRepositoryMock{
		findDatesByHabitIDFn: func(ctx context.Context, habitID int64) ([]string, error) {
			return []string{"2026-04-04", "2026-04-06", "2026-04-07"}, nil
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time {
		return time.Date(2026, 4, 7, 10, 0, 0, 0, time.FixedZone("JST", 9*60*60))
	})

	streak, err := svc.Streak(context.Background(), 1)
	if err != nil {
		t.Fatalf("Streak: %v", err)
	}
	if streak != 2 {
		t.Fatalf("streak = %d, want 2", streak)
	}
}

func TestHabitDoneService_Streak_NoRecords(t *testing.T) {
	repo := &dailyRecordRepositoryMock{
		findDatesByHabitIDFn: func(ctx context.Context, habitID int64) ([]string, error) {
			return nil, nil
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time {
		return time.Date(2026, 4, 7, 10, 0, 0, 0, time.FixedZone("JST", 9*60*60))
	})

	streak, err := svc.Streak(context.Background(), 1)
	if err != nil {
		t.Fatalf("Streak: %v", err)
	}
	if streak != 0 {
		t.Fatalf("streak = %d, want 0", streak)
	}
}

func TestHabitDoneService_Streak_OnlyToday(t *testing.T) {
	repo := &dailyRecordRepositoryMock{
		findDatesByHabitIDFn: func(ctx context.Context, habitID int64) ([]string, error) {
			return []string{"2026-04-07"}, nil
		},
	}

	svc := service.NewHabitDone(repo, func() time.Time {
		return time.Date(2026, 4, 7, 10, 0, 0, 0, time.FixedZone("JST", 9*60*60))
	})

	streak, err := svc.Streak(context.Background(), 1)
	if err != nil {
		t.Fatalf("Streak: %v", err)
	}
	if streak != 1 {
		t.Fatalf("streak = %d, want 1", streak)
	}
}
