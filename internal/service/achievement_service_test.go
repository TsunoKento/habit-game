package service_test

import (
	"context"
	"errors"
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
}

func (m *achievementRepositoryMock) Create(_ context.Context, target int, reward string) error {
	m.created = append(m.created, model.Achievement{Target: target, Reward: reward})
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

func TestAchievementService_List(t *testing.T) {
	repo := &achievementRepositoryMock{
		unachieved: []model.Achievement{{ID: 2, Target: 100, Reward: "旅行"}},
		achieved: []model.Achievement{
			// 日本時間では翌日になる時刻
			{ID: 1, Target: 5, AchievedAt: time.Date(2026, 3, 11, 15, 0, 0, 0, time.UTC)},
		},
	}
	svc := service.NewAchievementService(repo, expCalculatorMock{level: 12})

	got, err := svc.List(context.Background())

	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if got.Level != 12 {
		t.Errorf("Level = %d, want 12", got.Level)
	}
	if len(got.Unachieved) != 1 || got.Unachieved[0].ID != 2 {
		t.Errorf("Unachieved = %+v, want achievement 2", got.Unachieved)
	}
	if len(got.Achieved) != 1 || got.Achieved[0].AchievedDate != "2026-03-12" {
		t.Errorf("Achieved = %+v, want achievement 1 achieved on 2026-03-12 (JST)", got.Achieved)
	}
}

func TestAchievementService_List_ReturnsErrors(t *testing.T) {
	wantErr := errors.New("db down")
	tests := []struct {
		name string
		repo *achievementRepositoryMock
		exp  expCalculatorMock
	}{
		{"実績の取得に失敗", &achievementRepositoryMock{err: wantErr}, expCalculatorMock{level: 1}},
		{"レベルの計算に失敗", &achievementRepositoryMock{}, expCalculatorMock{err: wantErr}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.NewAchievementService(tt.repo, tt.exp).List(context.Background())
			if !errors.Is(err, wantErr) {
				t.Errorf("List error = %v, want %v", err, wantErr)
			}
		})
	}
}

func TestAchievementService_Add(t *testing.T) {
	tests := []struct {
		name       string
		reward     string
		wantReward string
	}{
		{"報酬あり", "旅行に行く", "旅行に行く"},
		{"前後の空白を取り除く", " \t　旅行に 行く　\n", "旅行に 行く"},
		{"報酬なし", "", ""},
		{"空白だけの報酬", "　 ", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &achievementRepositoryMock{}
			svc := service.NewAchievementService(repo, expCalculatorMock{level: 12})

			if err := svc.Add(context.Background(), service.AchievementTypeLevel, 100, tt.reward); err != nil {
				t.Fatalf("Add: %v", err)
			}

			if want := (model.Achievement{Target: 100, Reward: tt.wantReward}); len(repo.created) != 1 || repo.created[0] != want {
				t.Errorf("created = %+v, want %+v", repo.created, want)
			}
		})
	}
}

func TestAchievementService_Add_ReturnsErrors(t *testing.T) {
	wantErr := errors.New("db down")
	svc := service.NewAchievementService(&achievementRepositoryMock{err: wantErr}, expCalculatorMock{level: 1})

	if err := svc.Add(context.Background(), service.AchievementTypeLevel, 100, ""); !errors.Is(err, wantErr) {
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
			svc := service.NewAchievementService(repo, expCalculatorMock{level: 12})

			err := svc.Add(context.Background(), tt.typ, tt.target, tt.reward)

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
			svc := service.NewAchievementService(repo, expCalculatorMock{level: 12})

			if err := svc.Add(context.Background(), service.AchievementTypeLevel, tt.target, tt.reward); err != nil {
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
	svc := service.NewAchievementService(&achievementRepositoryMock{}, expCalculatorMock{err: wantErr})

	if err := svc.Add(context.Background(), service.AchievementTypeLevel, 100, ""); !errors.Is(err, wantErr) {
		t.Errorf("Add error = %v, want %v", err, wantErr)
	}
}
