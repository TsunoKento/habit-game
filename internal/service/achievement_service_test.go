package service_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"habit-game/internal/model"
	"habit-game/internal/service"
)

type achievementRepositoryMock struct {
	unachieved []model.Achievement
	achieved   []model.Achievement
	err        error
	created    []model.Achievement

	// statusErr is what RequireUnachieved reports.
	statusErr error
	// rewards are the updated rewards, keyed by achievement id.
	rewards map[int64]string
	deleted []int64

	// nowAchieved are the ids passed to Achieve, which returns achieveErr.
	nowAchieved []int64
	achieveErr  error
}

func (m *achievementRepositoryMock) Achieve(_ context.Context, ids []int64) error {
	m.nowAchieved = append(m.nowAchieved, ids...)
	return m.achieveErr
}

func (m *achievementRepositoryMock) Delete(_ context.Context, id int64) error {
	m.deleted = append(m.deleted, id)
	return m.err
}

func (m *achievementRepositoryMock) RequireUnachieved(context.Context, int64) error {
	return m.statusErr
}

func (m *achievementRepositoryMock) UpdateReward(_ context.Context, id int64, reward string) error {
	if m.rewards == nil {
		m.rewards = map[int64]string{}
	}
	m.rewards[id] = reward
	return m.err
}

func (m *achievementRepositoryMock) Create(_ context.Context, a model.Achievement) error {
	m.created = append(m.created, a)
	return m.err
}

func (m *achievementRepositoryMock) FindUnachieved(context.Context) ([]model.Achievement, error) {
	return m.unachieved, m.err
}

func (m *achievementRepositoryMock) FindAchieved(context.Context) ([]model.Achievement, error) {
	return m.achieved, m.err
}

// expCalculatorMock returns level as the current level.
type expCalculatorMock struct {
	level int
	err   error
}

func (m expCalculatorMock) Calculate(context.Context) (*service.ExpResult, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &service.ExpResult{Level: m.level}, nil
}

// streakCalculatorMock returns the current streaks keyed by habit id.
type streakCalculatorMock struct {
	streaks map[int64]int
	err     error
}

func (m streakCalculatorMock) Streak(_ context.Context, habitID int64) (int, error) {
	return m.streaks[habitID], m.err
}

// activeHabitsMock is what FindAll returns.
type activeHabitsMock struct {
	habits []model.Habit
	err    error
}

func (m activeHabitsMock) FindAll(context.Context) ([]model.Habit, error) {
	return m.habits, m.err
}

// newAchievementService returns a service on which habit 1 has a streak of 5
// days and habit 2 one of 30 days.
func newAchievementService(repo *achievementRepositoryMock, exp expCalculatorMock) *service.AchievementService {
	return service.NewAchievementService(repo, exp,
		streakCalculatorMock{streaks: map[int64]int{1: 5, 2: 30}},
		activeHabitsMock{habits: []model.Habit{{ID: 1, Name: "早起き"}, {ID: 2, Name: "運動"}}})
}

func TestAchievementService_List(t *testing.T) {
	repo := &achievementRepositoryMock{
		unachieved: []model.Achievement{
			{ID: 2, Type: model.AchievementTypeLevel, Target: 100, Reward: "旅行"},
			{ID: 3, Type: model.AchievementTypeStreak, HabitID: 1, Target: 30},
			{ID: 4, Type: model.AchievementTypeStreak, HabitID: 2, Target: 50},
		},
		achieved: []model.Achievement{
			// 日本時間では翌日になる時刻
			{ID: 1, Target: 5, AchievedAt: time.Date(2026, 3, 11, 15, 0, 0, 0, time.UTC)},
		},
	}
	svc := newAchievementService(repo, expCalculatorMock{level: 12})

	got, err := svc.List(context.Background())

	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got.Habits) != 2 || got.Habits[0].Name != "早起き" || got.Habits[1].Name != "運動" {
		t.Errorf("Habits = %+v, want 早起き and 運動", got.Habits)
	}
	current := map[int64]int{}
	for _, a := range got.Unachieved {
		current[a.ID] = a.Current
	}
	if want := map[int64]int{2: 12, 3: 5, 4: 30}; !maps.Equal(current, want) {
		t.Errorf("current values by achievement id = %v, want %v", current, want)
	}
	if len(got.Achieved) != 1 || got.Achieved[0].AchievedDate != "2026-03-12" {
		t.Errorf("Achieved = %+v, want achievement 1 achieved on 2026-03-12 (JST)", got.Achieved)
	}
}

func TestAchievementService_List_ReturnsErrors(t *testing.T) {
	wantErr := errors.New("db down")
	unachieved := []model.Achievement{
		{ID: 1, Type: model.AchievementTypeLevel, Target: 100},
		{ID: 2, Type: model.AchievementTypeStreak, HabitID: 1, Target: 30},
	}
	tests := []struct {
		name    string
		repo    *achievementRepositoryMock
		exp     expCalculatorMock
		streaks streakCalculatorMock
		habits  activeHabitsMock
	}{
		{"実績の取得に失敗", &achievementRepositoryMock{err: wantErr}, expCalculatorMock{level: 1}, streakCalculatorMock{}, activeHabitsMock{}},
		{"レベルの計算に失敗", &achievementRepositoryMock{unachieved: unachieved}, expCalculatorMock{err: wantErr}, streakCalculatorMock{}, activeHabitsMock{}},
		{"連続日数の計算に失敗", &achievementRepositoryMock{unachieved: unachieved}, expCalculatorMock{level: 1}, streakCalculatorMock{err: wantErr}, activeHabitsMock{}},
		{"習慣の取得に失敗", &achievementRepositoryMock{}, expCalculatorMock{level: 1}, streakCalculatorMock{}, activeHabitsMock{err: wantErr}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.NewAchievementService(tt.repo, tt.exp, tt.streaks, tt.habits).List(context.Background())
			if !errors.Is(err, wantErr) {
				t.Errorf("List error = %v, want %v", err, wantErr)
			}
		})
	}
}

func TestAchievementService_Add(t *testing.T) {
	tests := []struct {
		name       string
		typ        string
		habitID    int64
		reward     string
		wantReward string
	}{
		{"連続日数", "streak", 1, "旅行に行く", "旅行に行く"},
		{"報酬あり", "level", 0, "旅行に行く", "旅行に行く"},
		{"前後の空白を取り除く", "level", 0, " \t　旅行に 行く　\n", "旅行に 行く"},
		{"報酬なし", "level", 0, "", ""},
		{"空白だけの報酬", "level", 0, "　 ", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &achievementRepositoryMock{}
			svc := newAchievementService(repo, expCalculatorMock{level: 12})

			if err := svc.Add(context.Background(), model.Achievement{Type: tt.typ, HabitID: tt.habitID, Target: 100, Reward: tt.reward}); err != nil {
				t.Fatalf("Add: %v", err)
			}

			if want := (model.Achievement{Type: tt.typ, HabitID: tt.habitID, Target: 100, Reward: tt.wantReward}); len(repo.created) != 1 || repo.created[0] != want {
				t.Errorf("created = %+v, want %+v", repo.created, want)
			}
		})
	}
}

func TestAchievementService_Add_ReturnsErrors(t *testing.T) {
	wantErr := errors.New("db down")
	svc := newAchievementService(&achievementRepositoryMock{err: wantErr}, expCalculatorMock{level: 1})

	if err := svc.Add(context.Background(), model.Achievement{Type: model.AchievementTypeLevel, Target: 100}); !errors.Is(err, wantErr) {
		t.Errorf("Add error = %v, want %v", err, wantErr)
	}
}

func TestAchievementService_Add_RejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		typ    string
		target int
		reward string
		want   service.AchievementInputError
	}{
		{"選択肢にない条件", "exp", 100, "", service.AchievementInputError{Type: service.ErrAchievementTypeInvalid}},
		{"目標値が1未満", "level", 0, "", service.AchievementInputError{Target: service.ErrTargetOutOfRange}},
		{"目標値が9999を超える", "level", 10000, "", service.AchievementInputError{Target: service.ErrTargetOutOfRange}},
		{"現在のレベルと同じ目標値", "level", 12, "", service.AchievementInputError{Target: service.ErrTargetAlreadyReached}},
		{"現在のレベルより低い目標値", "level", 1, "", service.AchievementInputError{Target: service.ErrTargetAlreadyReached}},
		{"51文字の報酬", "level", 100, strings.Repeat("寿", 51), service.AchievementInputError{Reward: service.ErrRewardTooLong}},
		{"すべて不正", "", -1, strings.Repeat("寿", 51), service.AchievementInputError{
			Type: service.ErrAchievementTypeInvalid, Target: service.ErrTargetOutOfRange, Reward: service.ErrRewardTooLong,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &achievementRepositoryMock{}
			svc := newAchievementService(repo, expCalculatorMock{level: 12})

			err := svc.Add(context.Background(), model.Achievement{Type: tt.typ, Target: tt.target, Reward: tt.reward})

			var got *service.AchievementInputError
			if !errors.As(err, &got) {
				t.Fatalf("Add error = %v, want *AchievementInputError", err)
			}
			if *got != tt.want {
				t.Errorf("Add error = %+v, want %+v", *got, tt.want)
			}
			if len(repo.created) != 0 {
				t.Errorf("created = %+v, want nothing", repo.created)
			}
		})
	}
}

func TestAchievementService_Add_RejectsStreakOfInactiveHabit(t *testing.T) {
	repo := &achievementRepositoryMock{}
	// 習慣 3 は一覧にない。目標値が範囲外なら、そのエラーも一緒に返す。
	err := newAchievementService(repo, expCalculatorMock{level: 12}).Add(context.Background(),
		model.Achievement{Type: model.AchievementTypeStreak, HabitID: 3, Target: 0})

	var got *service.AchievementInputError
	if !errors.As(err, &got) {
		t.Fatalf("Add error = %v, want *AchievementInputError", err)
	}
	if want := (service.AchievementInputError{Type: service.ErrHabitNotFound, Target: service.ErrTargetOutOfRange}); *got != want {
		t.Errorf("Add error = %+v, want %+v", *got, want)
	}
	if len(repo.created) != 0 {
		t.Errorf("created = %+v, want nothing", repo.created)
	}
}

func TestAchievementService_Add_ComparesStreakTargetWithCurrentStreak(t *testing.T) {
	tests := []struct {
		name   string
		target int
		want   error
	}{
		{"現在の連続日数より短い目標値", 4, service.ErrTargetAlreadyReached},
		{"現在の連続日数と同じ目標値", 5, service.ErrTargetAlreadyReached},
		{"現在の連続日数の次の目標値", 6, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &achievementRepositoryMock{}
			// 総合レベルは目標値を超えているが、連続日数の判定には関係しない。
			err := newAchievementService(repo, expCalculatorMock{level: 12}).Add(context.Background(),
				model.Achievement{Type: model.AchievementTypeStreak, HabitID: 1, Target: tt.target})

			if tt.want == nil {
				if err != nil || len(repo.created) != 1 {
					t.Errorf("Add error = %v, created = %+v, want one achievement", err, repo.created)
				}
				return
			}
			var got *service.AchievementInputError
			if !errors.As(err, &got) || *got != (service.AchievementInputError{Target: tt.want}) {
				t.Errorf("Add error = %v, want target error %v", err, tt.want)
			}
			if len(repo.created) != 0 {
				t.Errorf("created = %+v, want nothing", repo.created)
			}
		})
	}
}

func TestAchievementService_Add_ReturnsStreakError(t *testing.T) {
	wantErr := errors.New("db down")
	svc := service.NewAchievementService(&achievementRepositoryMock{}, expCalculatorMock{level: 1},
		streakCalculatorMock{err: wantErr}, activeHabitsMock{habits: []model.Habit{{ID: 1}}})

	err := svc.Add(context.Background(), model.Achievement{Type: model.AchievementTypeStreak, HabitID: 1, Target: 30})

	if !errors.Is(err, wantErr) {
		t.Errorf("Add error = %v, want %v", err, wantErr)
	}
}

func TestAchievementService_Add_ReturnsHabitsError(t *testing.T) {
	wantErr := errors.New("db down")
	svc := service.NewAchievementService(&achievementRepositoryMock{}, expCalculatorMock{level: 1},
		streakCalculatorMock{}, activeHabitsMock{err: wantErr})

	err := svc.Add(context.Background(), model.Achievement{Type: model.AchievementTypeStreak, HabitID: 1, Target: 30})

	if !errors.Is(err, wantErr) {
		t.Errorf("Add error = %v, want %v", err, wantErr)
	}
}

func TestAchievementService_Add_AcceptsBoundaryValues(t *testing.T) {
	tests := []struct {
		name   string
		target int
		reward string
	}{
		{"現在のレベルの次の目標値", 13, ""},
		{"9999の目標値", 9999, ""},
		{"空白を除いて50文字の報酬", 100, " " + strings.Repeat("寿", 50) + " "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &achievementRepositoryMock{}
			svc := newAchievementService(repo, expCalculatorMock{level: 12})

			if err := svc.Add(context.Background(), model.Achievement{Type: model.AchievementTypeLevel, Target: tt.target, Reward: tt.reward}); err != nil {
				t.Fatalf("Add: %v", err)
			}
			if len(repo.created) != 1 {
				t.Errorf("created = %+v, want one achievement", repo.created)
			}
		})
	}
}

func TestAchievementService_Add_ReturnsLevelError(t *testing.T) {
	wantErr := errors.New("db down")
	svc := newAchievementService(&achievementRepositoryMock{}, expCalculatorMock{err: wantErr})

	if err := svc.Add(context.Background(), model.Achievement{Type: model.AchievementTypeLevel, Target: 100}); !errors.Is(err, wantErr) {
		t.Errorf("Add error = %v, want %v", err, wantErr)
	}
}

func TestAchievementService_UpdateReward(t *testing.T) {
	repo := &achievementRepositoryMock{}
	svc := newAchievementService(repo, expCalculatorMock{level: 12})

	if err := svc.UpdateReward(context.Background(), 3, "　旅行に行く "); err != nil {
		t.Fatalf("UpdateReward: %v", err)
	}

	if got := repo.rewards[3]; got != "旅行に行く" {
		t.Errorf("reward = %q, want 旅行に行く", got)
	}
}

func TestAchievementService_UpdateReward_Rejects(t *testing.T) {
	tooLong := strings.Repeat("寿", 51)
	tests := []struct {
		name      string
		statusErr error
		reward    string
		want      error
	}{
		{"51文字の報酬", nil, tooLong, service.ErrRewardTooLong},
		{"達成済みの実績", service.ErrAlreadyAchieved, "旅行", service.ErrAlreadyAchieved},
		{"削除済みの実績", service.ErrAchievementNotFound, "旅行", service.ErrAchievementNotFound},
		// 入力欄がもう画面にないので、入力エラーでは伝わらない
		{"削除済みの実績に51文字の報酬", service.ErrAchievementNotFound, tooLong, service.ErrAchievementNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &achievementRepositoryMock{statusErr: tt.statusErr}
			svc := newAchievementService(repo, expCalculatorMock{level: 12})

			if err := svc.UpdateReward(context.Background(), 3, tt.reward); !errors.Is(err, tt.want) {
				t.Errorf("UpdateReward error = %v, want %v", err, tt.want)
			}
			if len(repo.rewards) != 0 {
				t.Errorf("rewards = %v, want no update", repo.rewards)
			}
		})
	}
}

func TestAchievementService_Delete(t *testing.T) {
	repo := &achievementRepositoryMock{}
	svc := newAchievementService(repo, expCalculatorMock{level: 12})

	if err := svc.Delete(context.Background(), 3); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if len(repo.deleted) != 1 || repo.deleted[0] != 3 {
		t.Errorf("deleted = %v, want [3]", repo.deleted)
	}

	repo.err = service.ErrAchievementNotFound
	if err := svc.Delete(context.Background(), 3); !errors.Is(err, service.ErrAchievementNotFound) {
		t.Errorf("Delete error = %v, want %v", err, service.ErrAchievementNotFound)
	}
}

func TestAchievementService_AchieveReached_ComparesTargetsWithCurrentValues(t *testing.T) {
	const level, streak = model.AchievementTypeLevel, model.AchievementTypeStreak
	repo := &achievementRepositoryMock{unachieved: []model.Achievement{
		{ID: 1, Type: level, Target: 12},
		{ID: 2, Type: level, Target: 13},
		{ID: 3, Type: level, Target: 14},
		// 習慣 1 は 5 日連続、習慣 2 は 30 日連続
		{ID: 4, Type: streak, HabitID: 1, Target: 4},
		{ID: 5, Type: streak, HabitID: 1, Target: 5},
		{ID: 6, Type: streak, HabitID: 1, Target: 6},
		{ID: 7, Type: streak, HabitID: 2, Target: 6},
	}}

	got, err := newAchievementService(repo, expCalculatorMock{level: 13}).AchieveReached(context.Background())

	if err != nil {
		t.Fatalf("AchieveReached: %v", err)
	}
	want := []int64{1, 2, 4, 5, 7}
	if !slices.Equal(got, want) {
		t.Errorf("AchieveReached = %v, want %v", got, want)
	}
	if !slices.Equal(repo.nowAchieved, want) {
		t.Errorf("Achieve called with %v, want %v", repo.nowAchieved, want)
	}
}

func TestAchievementService_AchieveReached_ReturnsErrors(t *testing.T) {
	wantErr := errors.New("db down")
	unachieved := []model.Achievement{
		{ID: 1, Type: model.AchievementTypeLevel, Target: 1},
		{ID: 2, Type: model.AchievementTypeStreak, HabitID: 1, Target: 30},
	}
	tests := []struct {
		name    string
		repo    *achievementRepositoryMock
		exp     expCalculatorMock
		streaks streakCalculatorMock
	}{
		{"実績の取得に失敗", &achievementRepositoryMock{err: wantErr}, expCalculatorMock{level: 1}, streakCalculatorMock{}},
		{"レベルの計算に失敗", &achievementRepositoryMock{unachieved: unachieved}, expCalculatorMock{err: wantErr}, streakCalculatorMock{}},
		{"連続日数の計算に失敗", &achievementRepositoryMock{unachieved: unachieved}, expCalculatorMock{level: 1}, streakCalculatorMock{err: wantErr}},
		{"達成の保存に失敗", &achievementRepositoryMock{unachieved: unachieved, achieveErr: wantErr}, expCalculatorMock{level: 1}, streakCalculatorMock{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := service.NewAchievementService(tt.repo, tt.exp, tt.streaks, activeHabitsMock{})
			if _, err := svc.AchieveReached(context.Background()); !errors.Is(err, wantErr) {
				t.Errorf("AchieveReached error = %v, want %v", err, wantErr)
			}
		})
	}
}

func TestAchievementService_CountUnachievedByHabit(t *testing.T) {
	repo := &achievementRepositoryMock{unachieved: []model.Achievement{
		{ID: 1, Type: model.AchievementTypeLevel, Target: 100},
		{ID: 2, Type: model.AchievementTypeStreak, HabitID: 1, Target: 30},
		{ID: 3, Type: model.AchievementTypeStreak, HabitID: 2, Target: 50},
		{ID: 4, Type: model.AchievementTypeStreak, HabitID: 1, Target: 60},
	}}
	svc := newAchievementService(repo, expCalculatorMock{level: 1})

	got, err := svc.CountUnachievedByHabit(context.Background())

	if err != nil {
		t.Fatalf("CountUnachievedByHabit: %v", err)
	}
	if want := map[int64]int{1: 2, 2: 1}; !maps.Equal(got, want) {
		t.Errorf("CountUnachievedByHabit = %v, want %v", got, want)
	}

	repo.err = errors.New("db down")
	if _, err := svc.CountUnachievedByHabit(context.Background()); !errors.Is(err, repo.err) {
		t.Errorf("CountUnachievedByHabit error = %v, want %v", err, repo.err)
	}
}

func TestAchievementService_FindAchieved_ReturnsOnlyGivenAchievedOnes(t *testing.T) {
	repo := &achievementRepositoryMock{
		unachieved: []model.Achievement{{ID: 1, Target: 100}},
		achieved:   []model.Achievement{{ID: 5, Target: 13}, {ID: 4, Target: 9}, {ID: 2, Target: 12}},
	}
	svc := newAchievementService(repo, expCalculatorMock{level: 13})

	got, err := svc.FindAchieved(context.Background(), []int64{1, 2, 5, 99})

	if err != nil {
		t.Fatalf("FindAchieved: %v", err)
	}
	if want := []model.Achievement{{ID: 5, Target: 13}, {ID: 2, Target: 12}}; !slices.Equal(got, want) {
		t.Errorf("FindAchieved = %+v, want %+v", got, want)
	}

	repo.err = errors.New("db down")
	if _, err := svc.FindAchieved(context.Background(), []int64{2}); !errors.Is(err, repo.err) {
		t.Errorf("FindAchieved error = %v, want %v", err, repo.err)
	}
}
