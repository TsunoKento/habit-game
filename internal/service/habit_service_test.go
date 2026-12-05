package service_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"habit-game/internal/model"
	"habit-game/internal/service"
)

type stubHabitRepository struct {
	habits     []model.Habit
	err        error
	updatedExp map[int64]int
	added      *addCall
	deleted    *softDeleteCall
	settings   []model.Habit
}

func (r *stubHabitRepository) UpdateSettings(_ context.Context, habits []model.Habit) error {
	r.settings = habits
	return nil
}

type softDeleteCall struct {
	id            int64
	redistributed map[int64]int
}

func (r *stubHabitRepository) SoftDelete(_ context.Context, id int64, redistributed map[int64]int) error {
	r.deleted = &softDeleteCall{id: id, redistributed: redistributed}
	return nil
}

type addCall struct {
	name          string
	expPerDone    int
	redistributed map[int64]int
}

func (r *stubHabitRepository) FindAll(context.Context) ([]model.Habit, error) {
	if r.err != nil {
		return nil, r.err
	}
	return r.habits, nil
}

func (r *stubHabitRepository) UpdateExpPerDone(_ context.Context, updates map[int64]int) error {
	r.updatedExp = updates
	return nil
}

func (r *stubHabitRepository) Add(_ context.Context, name string, expPerDone int, redistributed map[int64]int) error {
	r.added = &addCall{name: name, expPerDone: expPerDone, redistributed: redistributed}
	return nil
}

// threeHabits returns the initial habits with ids 1–3.
func threeHabits() []model.Habit {
	return []model.Habit{
		{ID: 1, Name: "早起き", ExpPerDone: 33},
		{ID: 2, Name: "英語学習", ExpPerDone: 33},
		{ID: 3, Name: "運動", ExpPerDone: 34},
	}
}

func TestHabitService_Add_TrimsNameAndDistributesEvenly(t *testing.T) {
	repo := &stubHabitRepository{habits: threeHabits()}
	svc := service.NewHabitService(repo)

	if err := svc.Add(context.Background(), "  読書　"); err != nil {
		t.Fatalf("Add: %v", err)
	}

	if repo.added == nil {
		t.Fatal("expected repository Add to be called")
	}
	if repo.added.name != "読書" {
		t.Errorf("added name = %q, want %q", repo.added.name, "読書")
	}
	if repo.added.expPerDone != 25 {
		t.Errorf("added expPerDone = %d, want 25", repo.added.expPerDone)
	}
	if !maps.Equal(repo.added.redistributed, map[int64]int{1: 25, 2: 25, 3: 25}) {
		t.Errorf("redistributed = %v, want map[1:25 2:25 3:25]", repo.added.redistributed)
	}
}

func TestHabitService_Add_RejectsEmptyName(t *testing.T) {
	for _, name := range []string{"", "   ", "　"} {
		repo := &stubHabitRepository{habits: threeHabits()}
		svc := service.NewHabitService(repo)

		err := svc.Add(context.Background(), name)
		if !errors.Is(err, service.ErrHabitNameEmpty) {
			t.Errorf("Add(%q) error = %v, want ErrHabitNameEmpty", name, err)
		}
		if repo.added != nil {
			t.Errorf("Add(%q): repository should not be called", name)
		}
	}
}

func TestHabitService_Add_NameLengthLimit(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr error
	}{
		{"30文字は追加できる", strings.Repeat("あ", 30), nil},
		{"31文字はエラー", strings.Repeat("あ", 31), service.ErrHabitNameTooLong},
		{"前後の空白は文字数に含めない", " " + strings.Repeat("あ", 30) + " ", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &stubHabitRepository{habits: threeHabits()}
			svc := service.NewHabitService(repo)

			err := svc.Add(context.Background(), tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Add error = %v, want %v", err, tt.wantErr)
			}
			if called := repo.added != nil; called != (tt.wantErr == nil) {
				t.Fatalf("repository Add called = %v, want %v", called, tt.wantErr == nil)
			}
		})
	}
}

// nHabits returns n habits with ids 1..n.
func nHabits(n int) []model.Habit {
	habits := make([]model.Habit, n)
	for i := range habits {
		habits[i] = model.Habit{ID: int64(i + 1), Name: fmt.Sprintf("習慣%d", i+1), ExpPerDone: 1}
	}
	return habits
}

func TestHabitService_Add_HabitCountLimit(t *testing.T) {
	t.Run("99件なら追加できる", func(t *testing.T) {
		repo := &stubHabitRepository{habits: nHabits(99)}
		svc := service.NewHabitService(repo)

		if err := svc.Add(context.Background(), "読書"); err != nil {
			t.Fatalf("Add: %v", err)
		}
		if repo.added == nil || repo.added.expPerDone != 1 || len(repo.added.redistributed) != 99 {
			t.Fatalf("repository Add call = %+v, want expPerDone 1 and 99 redistributed habits", repo.added)
		}
	})

	t.Run("100件ならエラー", func(t *testing.T) {
		repo := &stubHabitRepository{habits: nHabits(100)}
		svc := service.NewHabitService(repo)

		err := svc.Add(context.Background(), "読書")
		if !errors.Is(err, service.ErrHabitLimitReached) {
			t.Fatalf("Add error = %v, want ErrHabitLimitReached", err)
		}
		if repo.added != nil {
			t.Fatal("repository should not be called")
		}
	})
}

func TestHabitService_Add_RejectsDuplicateName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr error
	}{
		{"現在の習慣と同じ名前はエラー", "英語学習", service.ErrHabitNameDuplicate},
		{"前後の空白を除くと同じ名前もエラー", " 運動 ", service.ErrHabitNameDuplicate},
		// 論理削除済みの習慣は FindAll が返さないため重複にならない
		{"現在の習慣にない名前は追加できる", "読書", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &stubHabitRepository{habits: threeHabits()}
			svc := service.NewHabitService(repo)

			err := svc.Add(context.Background(), tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Add error = %v, want %v", err, tt.wantErr)
			}
			if called := repo.added != nil; called != (tt.wantErr == nil) {
				t.Fatalf("repository Add called = %v, want %v", called, tt.wantErr == nil)
			}
		})
	}
}

func TestHabitService_Delete_DistributesEvenlyAmongRemaining(t *testing.T) {
	repo := &stubHabitRepository{habits: threeHabits()}
	svc := service.NewHabitService(repo)

	if err := svc.Delete(context.Background(), 2); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	if repo.deleted == nil {
		t.Fatal("expected repository SoftDelete to be called")
	}
	if repo.deleted.id != 2 {
		t.Errorf("deleted id = %d, want 2", repo.deleted.id)
	}
	if !maps.Equal(repo.deleted.redistributed, map[int64]int{1: 50, 3: 50}) {
		t.Errorf("redistributed = %v, want map[1:50 3:50]", repo.deleted.redistributed)
	}
}

func TestHabitService_Delete_AllowsLastHabit(t *testing.T) {
	repo := &stubHabitRepository{habits: nHabits(1)}
	svc := service.NewHabitService(repo)

	if err := svc.Delete(context.Background(), 1); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	if repo.deleted == nil {
		t.Fatal("expected repository SoftDelete to be called")
	}
	if repo.deleted.id != 1 {
		t.Errorf("deleted id = %d, want 1", repo.deleted.id)
	}
	if len(repo.deleted.redistributed) != 0 {
		t.Errorf("redistributed = %v, want empty", repo.deleted.redistributed)
	}
}

func TestHabitService_Delete_ReturnsNotFoundForInactiveHabit(t *testing.T) {
	repo := &stubHabitRepository{habits: threeHabits()}
	svc := service.NewHabitService(repo)

	err := svc.Delete(context.Background(), 99)
	if !errors.Is(err, service.ErrHabitNotFound) {
		t.Fatalf("Delete error = %v, want ErrHabitNotFound", err)
	}
	if repo.deleted != nil {
		t.Fatal("repository should not be called")
	}
}

func TestHabitService_UpdateSettings_TrimsNames(t *testing.T) {
	repo := &stubHabitRepository{habits: threeHabits()}
	svc := service.NewHabitService(repo)

	err := svc.UpdateSettings(context.Background(), []model.Habit{
		{ID: 1, Name: " 朝活 ", ExpPerDone: 50},
		{ID: 2, Name: "英語学習", ExpPerDone: 25},
		{ID: 3, Name: "運動　", ExpPerDone: 25},
	})
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}

	want := []model.Habit{
		{ID: 1, Name: "朝活", ExpPerDone: 50},
		{ID: 2, Name: "英語学習", ExpPerDone: 25},
		{ID: 3, Name: "運動", ExpPerDone: 25},
	}
	if !slices.Equal(repo.settings, want) {
		t.Fatalf("repository UpdateSettings got %+v, want %+v", repo.settings, want)
	}
}

func TestHabitService_UpdateSettings_ReportsErrorsPerHabitAndField(t *testing.T) {
	tests := []struct {
		name      string
		habits    []model.Habit
		wantNames map[int64]error
		wantExps  map[int64]error
		wantTotal error
	}{
		{
			name: "習慣名と基本経験値のエラーを習慣ごとにまとめて返す",
			habits: []model.Habit{
				{ID: 1, Name: "　", ExpPerDone: 0},
				{ID: 2, Name: "運動", ExpPerDone: 50},
				{ID: 3, Name: "運動", ExpPerDone: 50},
			},
			wantNames: map[int64]error{1: service.ErrHabitNameEmpty, 3: service.ErrHabitNameDuplicate},
			wantExps:  map[int64]error{1: service.ErrExpValueInvalid},
		},
		{
			name: "合計のエラーは習慣に紐づけない",
			habits: []model.Habit{
				{ID: 1, Name: "早起き", ExpPerDone: 50},
				{ID: 2, Name: "英語学習", ExpPerDone: 30},
				{ID: 3, Name: "運動", ExpPerDone: 10},
			},
			wantNames: map[int64]error{},
			wantExps:  map[int64]error{},
			wantTotal: service.ErrExpSumInvalid,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &stubHabitRepository{habits: threeHabits()}
			svc := service.NewHabitService(repo)

			err := svc.UpdateSettings(context.Background(), tt.habits)

			var settingsErr *service.SettingsError
			if !errors.As(err, &settingsErr) {
				t.Fatalf("UpdateSettings error = %v, want *SettingsError", err)
			}
			if !maps.Equal(settingsErr.Names, tt.wantNames) {
				t.Errorf("Names = %v, want %v", settingsErr.Names, tt.wantNames)
			}
			if !maps.Equal(settingsErr.Exps, tt.wantExps) {
				t.Errorf("Exps = %v, want %v", settingsErr.Exps, tt.wantExps)
			}
			if settingsErr.Total != tt.wantTotal {
				t.Errorf("Total = %v, want %v", settingsErr.Total, tt.wantTotal)
			}
			if repo.settings != nil {
				t.Fatal("repository should not be called when validation fails")
			}
		})
	}
}

func TestHabitService_UpdateSettings_NoHabitsSkipsTotalCheck(t *testing.T) {
	repo := &stubHabitRepository{habits: []model.Habit{}}
	svc := service.NewHabitService(repo)

	if err := svc.UpdateSettings(context.Background(), []model.Habit{}); err != nil {
		t.Fatalf("UpdateSettings with no habits: %v", err)
	}
}

func TestHabitService_UpdateSettings_ValidatesNames(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr error
	}{
		{"空はエラー", "　", service.ErrHabitNameEmpty},
		{"31文字はエラー", strings.Repeat("あ", 31), service.ErrHabitNameTooLong},
		{"30文字は保存できる", strings.Repeat("あ", 30), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &stubHabitRepository{habits: threeHabits()}
			svc := service.NewHabitService(repo)

			err := svc.UpdateSettings(context.Background(), []model.Habit{
				{ID: 1, Name: "早起き", ExpPerDone: 33},
				{ID: 2, Name: tt.input, ExpPerDone: 33},
				{ID: 3, Name: "運動", ExpPerDone: 34},
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("UpdateSettings error = %v, want %v", err, tt.wantErr)
			}
			if called := repo.settings != nil; called != (tt.wantErr == nil) {
				t.Fatalf("repository UpdateSettings called = %v, want %v", called, tt.wantErr == nil)
			}
		})
	}
}

func TestHabitService_UpdateSettings_ValidatesExp(t *testing.T) {
	tests := []struct {
		name    string
		exp     [3]int
		wantErr error
	}{
		{"合計が100でないとエラー", [3]int{50, 30, 10}, service.ErrExpSumInvalid},
		{"0はエラー", [3]int{0, 50, 50}, service.ErrExpValueInvalid},
		{"負の値はエラー", [3]int{-50, 100, 50}, service.ErrExpValueInvalid},
		// MaxInt64*2 + 102 = 2^64 + 100, which wraps around to exactly 100.
		{"合計が桁あふれして100になってもエラー", [3]int{math.MaxInt64, math.MaxInt64, 102}, service.ErrExpSumInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &stubHabitRepository{habits: threeHabits()}
			svc := service.NewHabitService(repo)

			err := svc.UpdateSettings(context.Background(), []model.Habit{
				{ID: 1, Name: "早起き", ExpPerDone: tt.exp[0]},
				{ID: 2, Name: "英語学習", ExpPerDone: tt.exp[1]},
				{ID: 3, Name: "運動", ExpPerDone: tt.exp[2]},
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("UpdateSettings error = %v, want %v", err, tt.wantErr)
			}
			if repo.settings != nil {
				t.Fatal("repository should not be called when validation fails")
			}
		})
	}
}

func TestHabitService_UpdateSettings_RejectsDuplicateNames(t *testing.T) {
	tests := []struct {
		name    string
		names   [3]string
		wantErr error
	}{
		{"同じ名前はエラー", [3]string{"早起き", "早起き", "運動"}, service.ErrHabitNameDuplicate},
		{"前後の空白を除くと同じ名前もエラー", [3]string{"早起き", "英語学習", " 早起き　"}, service.ErrHabitNameDuplicate},
		{"名前の入れ替えは保存できる", [3]string{"英語学習", "早起き", "運動"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &stubHabitRepository{habits: threeHabits()}
			svc := service.NewHabitService(repo)

			err := svc.UpdateSettings(context.Background(), []model.Habit{
				{ID: 1, Name: tt.names[0], ExpPerDone: 33},
				{ID: 2, Name: tt.names[1], ExpPerDone: 33},
				{ID: 3, Name: tt.names[2], ExpPerDone: 34},
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("UpdateSettings error = %v, want %v", err, tt.wantErr)
			}
			if called := repo.settings != nil; called != (tt.wantErr == nil) {
				t.Fatalf("repository UpdateSettings called = %v, want %v", called, tt.wantErr == nil)
			}
		})
	}
}

func TestHabitService_Distribute(t *testing.T) {
	repo := &stubHabitRepository{habits: []model.Habit{
		{ID: 1, Name: "早起き", ExpPerDone: 50},
		{ID: 2, Name: "英語学習", ExpPerDone: 30},
		{ID: 5, Name: "読書", ExpPerDone: 20},
	}}
	svc := service.NewHabitService(repo)

	if err := svc.Distribute(context.Background()); err != nil {
		t.Fatalf("Distribute: %v", err)
	}

	if !maps.Equal(repo.updatedExp, map[int64]int{1: 33, 2: 33, 5: 34}) {
		t.Fatalf("repository UpdateExpPerDone got %v, want map[1:33 2:33 5:34]", repo.updatedExp)
	}
}

func TestHabitService_Distribute_NoHabitsDoesNotPanic(t *testing.T) {
	repo := &stubHabitRepository{habits: []model.Habit{}}
	svc := service.NewHabitService(repo)

	if err := svc.Distribute(context.Background()); err != nil {
		t.Fatalf("Distribute: %v", err)
	}
	if len(repo.updatedExp) != 0 {
		t.Fatalf("repository UpdateExpPerDone got %v, want empty", repo.updatedExp)
	}
}

func TestHabitService_FindAll(t *testing.T) {
	repo := &stubHabitRepository{
		habits: []model.Habit{
			{ID: 1, Name: "早起き", ExpPerDone: 10},
			{ID: 2, Name: "英語学習", ExpPerDone: 10},
		},
	}

	svc := service.NewHabitService(repo)

	habits, err := svc.FindAll(context.Background())
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}

	if len(habits) != 2 {
		t.Fatalf("expected 2 habits, got %d", len(habits))
	}
	if habits[0].Name != "早起き" {
		t.Fatalf("habits[0].Name = %q, want %q", habits[0].Name, "早起き")
	}
	if habits[1].Name != "英語学習" {
		t.Fatalf("habits[1].Name = %q, want %q", habits[1].Name, "英語学習")
	}
}

func TestHabitService_FindAll_ReturnsWrappedError(t *testing.T) {
	rootErr := errors.New("boom")
	repo := &stubHabitRepository{err: rootErr}

	svc := service.NewHabitService(repo)

	_, err := svc.FindAll(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, rootErr) {
		t.Fatalf("expected wrapped root error, got %v", err)
	}
	if err.Error() != "find all habits: boom" {
		t.Fatalf("err = %q, want %q", err.Error(), "find all habits: boom")
	}
}
