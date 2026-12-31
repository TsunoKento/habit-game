package handler_test

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"habit-game/internal/handler"
	"habit-game/internal/model"
	"habit-game/internal/service"
	"habit-game/templates"
)

type achievementServiceStub struct {
	list  model.AchievementList
	err   error
	addFn func(ctx context.Context, a model.Achievement) error

	updateRewardFn func(ctx context.Context, id int64, reward string) error
	deleteFn       func(ctx context.Context, id int64) error

	achieveReachedFn func(ctx context.Context) ([]int64, error)

	// unachievedCounts is what CountUnachievedByHabit returns.
	unachievedCounts map[int64]int
}

func (s achievementServiceStub) CountUnachievedByHabit(context.Context) (map[int64]int, error) {
	return s.unachievedCounts, s.err
}

func (s achievementServiceStub) FindAchieved(context.Context, []int64) ([]model.Achievement, error) {
	return nil, nil
}

func (s achievementServiceStub) AchieveReached(ctx context.Context) ([]int64, error) {
	if s.achieveReachedFn != nil {
		return s.achieveReachedFn(ctx)
	}
	return nil, nil
}

func (s achievementServiceStub) Delete(ctx context.Context, id int64) error {
	return s.deleteFn(ctx, id)
}

func (s achievementServiceStub) UpdateReward(ctx context.Context, id int64, reward string) error {
	return s.updateRewardFn(ctx, id, reward)
}

func (s achievementServiceStub) Add(ctx context.Context, a model.Achievement) error {
	return s.addFn(ctx, a)
}

func (s achievementServiceStub) List(context.Context) (*model.AchievementList, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &s.list, nil
}

// newAchievementHandler returns a handler that renders the real achievements
// template with the given service.
func newAchievementHandler(svc achievementServiceStub) http.Handler {
	return handler.New(handler.Deps{
		AchievementsTmpl:   template.Must(template.ParseFS(templates.FS, "achievements.html")),
		AchievementService: svc,
	})
}

func TestGetDashboard_HasAchievementsLink(t *testing.T) {
	body := getBody(t, newTestHandler(&mockHabitService{}), "/")

	if !strings.Contains(body, `href="/achievements"`) {
		t.Error("body does not contain a link to /achievements")
	}
}

func TestGetAchievements_ShowsUnachievedThenAchieved(t *testing.T) {
	h := newAchievementHandler(achievementServiceStub{list: model.AchievementList{
		Unachieved: []model.Achievement{
			{ID: 1, Type: model.AchievementTypeLevel, Target: 100, Reward: "旅行に行く", Current: 12},
			{ID: 3, Type: model.AchievementTypeStreak, HabitName: "早起き", Target: 30, Current: 5},
		},
		Achieved: []model.Achievement{
			{ID: 4, Target: 10, Reward: "新しい本を買う", AchievedDate: "2026-03-12"},
			{ID: 2, Type: model.AchievementTypeStreak, HabitName: "運動", Target: 7, AchievedDate: "2026-02-01"},
		},
	}})

	body := getBody(t, h, "/achievements")

	assertInOrder(t, body,
		`href="/"`,
		"未達成",
		"総合 Lv.100 に到達", "現在 Lv.12", `value="旅行に行く"`,
		"「早起き」を30日連続で達成", "現在 5日連続",
		"達成済み",
		"総合 Lv.10 に到達", "報酬: 新しい本を買う", "2026-03-12 に達成",
		"「運動」を7日連続で達成", "2026-02-01 に達成",
	)
}

func TestGetAchievements_HidesEmptyRewardOfAchieved(t *testing.T) {
	h := newAchievementHandler(achievementServiceStub{list: model.AchievementList{
		Achieved: []model.Achievement{{ID: 2, Target: 5, AchievedDate: "2026-02-01"}},
	}})

	if body := getBody(t, h, "/achievements"); strings.Contains(body, "報酬: ") {
		t.Error("body shows a reward line for an achievement without a reward")
	}
}

func TestGetAchievements_ShowsEmptyState(t *testing.T) {
	body := getBody(t, newAchievementHandler(achievementServiceStub{}), "/achievements")

	if !strings.Contains(body, "未達成の実績がありません") {
		t.Error("body does not say that there are no unachieved achievements")
	}
	if strings.Contains(body, "達成済み") {
		t.Error("body shows the achieved section without achieved achievements")
	}
}

func TestGetAchievements_Returns500WhenServiceFails(t *testing.T) {
	h := newAchievementHandler(achievementServiceStub{err: errors.New("db down")})

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/achievements", nil))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", w.Code)
	}
}

func TestGetAchievements_HasAddForm(t *testing.T) {
	h := newAchievementHandler(achievementServiceStub{list: model.AchievementList{
		Habits: []model.Habit{{ID: 1, Name: "早起き"}, {ID: 3, Name: "運動"}},
	}})

	body := getBody(t, h, "/achievements")

	assertInOrder(t, body,
		`<form class="add-form" method="post" action="/achievements"`,
		`name="type"`, `<option value="level">総合レベル</option>`,
		`<option value="streak:1">「早起き」の連続日数</option>`, `<option value="streak:3">「運動」の連続日数</option>`,
		`name="target"`, `name="reward"`, `<button class="primary-btn" type="submit">追加</button>`)
}

func TestPostAchievements_AddsAndRedirects(t *testing.T) {
	tests := []struct {
		typ  string // as submitted by the form
		want model.Achievement
	}{
		{"level", model.Achievement{Type: "level", Target: 100, Reward: "旅行に行く"}},
		{"streak:3", model.Achievement{Type: "streak", HabitID: 3, Target: 100, Reward: "旅行に行く"}},
	}
	for _, tt := range tests {
		t.Run(tt.typ, func(t *testing.T) {
			var got model.Achievement
			h := newAchievementHandler(achievementServiceStub{
				addFn: func(_ context.Context, a model.Achievement) error { got = a; return nil },
			})

			w := postForm(h, "/achievements", "type="+tt.typ+"&target=100&reward=旅行に行く")

			assertRedirect(t, w, "/achievements?notice=added")
			if got != tt.want {
				t.Errorf("Add called with %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestPostAchievements_ErrorStatus(t *testing.T) {
	h := newAchievementHandler(achievementServiceStub{
		addFn: func(context.Context, model.Achievement) error { return errors.New("db down") },
	})

	if w := postForm(h, "/achievements", "type=level&target=100"); w.Code != http.StatusInternalServerError {
		t.Errorf("service failure: expected status 500, got %d", w.Code)
	}
	if w := postForm(h, "/achievements", "target=%zz"); w.Code != http.StatusBadRequest {
		t.Errorf("unreadable form: expected status 400, got %d", w.Code)
	}
}

func assertRedirect(t *testing.T, w *httptest.ResponseRecorder, wantLocation string) {
	t.Helper()
	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Code)
	}
	if location := w.Header().Get("Location"); location != wantLocation {
		t.Fatalf("Location = %q, want %q", location, wantLocation)
	}
}

func TestPostAchievements_ShowsErrorsUnderTheirInputs(t *testing.T) {
	const (
		typeInput   = `name="type"`
		targetInput = `name="target"`
		rewardInput = `name="reward"`
		addButton   = ">追加</button>"
	)
	tests := []struct {
		name string
		err  *service.AchievementInputError
		want []string
	}{
		{"条件", &service.AchievementInputError{Type: service.ErrAchievementTypeInvalid},
			[]string{typeInput, "条件を選んでください", targetInput}},
		{"削除された習慣", &service.AchievementInputError{Type: service.ErrHabitNotFound},
			[]string{typeInput, "この習慣はすでに削除されています", targetInput}},
		{"目標値の範囲", &service.AchievementInputError{Target: service.ErrTargetOutOfRange},
			[]string{targetInput, "1〜9999の整数を入力してください", rewardInput}},
		{"達成済みの目標値", &service.AchievementInputError{Target: service.ErrTargetAlreadyReached},
			[]string{targetInput, "すでに達成しています", rewardInput}},
		{"報酬", &service.AchievementInputError{Reward: service.ErrRewardTooLong},
			[]string{rewardInput, "報酬は50文字以内にしてください", addButton}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newAchievementHandler(achievementServiceStub{
				list:  model.AchievementList{Unachieved: []model.Achievement{{ID: 1, Target: 77}}},
				addFn: func(context.Context, model.Achievement) error { return tt.err },
			})

			w := postForm(h, "/achievements", "type=level&target=abc&reward=旅行に行く")

			if w.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d", w.Code)
			}
			body := w.Body.String()
			assertInOrder(t, body, append([]string{"総合 Lv.77 に到達", `class="add-form"`}, tt.want...)...)
			assertInOrder(t, body, `class="add-form"`, `value="abc"`, `value="旅行に行く"`)
			if n := strings.Count(body, `class="field-error"`); n != 1 {
				t.Errorf("%d errors are shown, want 1", n)
			}
		})
	}
}

func TestPostAchievements_KeepsSelectedTypeOnError(t *testing.T) {
	h := newAchievementHandler(achievementServiceStub{
		list: model.AchievementList{Habits: []model.Habit{{ID: 1, Name: "早起き"}, {ID: 3, Name: "運動"}}},
		addFn: func(context.Context, model.Achievement) error {
			return &service.AchievementInputError{Target: service.ErrTargetOutOfRange}
		},
	})

	body := postForm(h, "/achievements", "type=streak:3&target=0").Body.String()

	if !strings.Contains(body, `<option value="streak:3" selected>`) {
		t.Error("the submitted condition is not selected")
	}
	if n := strings.Count(body, " selected>"); n != 1 {
		t.Errorf("%d options are selected, want 1", n)
	}
}

func TestPostAchievements_AsksToChooseAgainWhenTypeIsNotAnOption(t *testing.T) {
	const chooseOption = `<option value="" selected disabled>選んでください</option>`
	h, conn := newAppHandler(t, nil)
	execSQL(t, conn, `UPDATE habits SET deleted_at = '2026-01-01 00:00:00' WHERE id = 1`)

	tests := []struct {
		name     string
		typeForm string
		wantMsg  string
	}{
		{"削除された習慣", "type=streak:1&", "この習慣はすでに削除されています"},
		{"不正な値", "type=exp&", "条件を選んでください"},
		// 選び直さずに送信すると、disabled の項目の値は送られない。
		{"選び直していない", "", "条件を選んでください"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := postForm(h, "/achievements", tt.typeForm+"target=30&reward=旅行に行く")

			if w.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d", w.Code)
			}
			body := w.Body.String()
			assertInOrder(t, body, `name="type"`, chooseOption, `<option value="level">`, tt.wantMsg,
				`name="target" value="30"`, `name="reward" value="旅行に行く"`)
			if n := strings.Count(body, " selected"); n != 1 {
				t.Errorf("%d options are selected, want 1", n)
			}
			var count int
			if err := conn.QueryRow(`SELECT COUNT(*) FROM achievements`).Scan(&count); err != nil {
				t.Fatalf("count achievements: %v", err)
			}
			if count != 0 {
				t.Errorf("%d achievements added, want none", count)
			}
		})
	}
	if strings.Contains(getBody(t, h, "/achievements"), chooseOption) {
		t.Error("the page asks to choose again before anything was submitted")
	}
}

func TestPostAchievements_TreatsNonIntegerTargetAsOutOfRange(t *testing.T) {
	for _, target := range []string{"", "abc", "1.5", "99999999999999999999"} {
		t.Run(target, func(t *testing.T) {
			var got int
			h := newAchievementHandler(achievementServiceStub{
				addFn: func(_ context.Context, a model.Achievement) error {
					got = a.Target
					return &service.AchievementInputError{Target: service.ErrTargetOutOfRange}
				},
			})

			postForm(h, "/achievements", "type=level&target="+target)

			if 1 <= got && got <= 9999 {
				t.Errorf("Add called with target %d, want one out of range", got)
			}
		})
	}
}

func TestGetAchievements_OnlyUnachievedRewardsAreEditable(t *testing.T) {
	h := newAchievementHandler(achievementServiceStub{list: model.AchievementList{
		Unachieved: []model.Achievement{{ID: 1, Target: 100, Reward: "旅行"}},
		Achieved:   []model.Achievement{{ID: 2, Target: 5, Reward: "本", AchievedDate: "2026-02-01"}},
	}})

	body := getBody(t, h, "/achievements")

	assertInOrder(t, body, `action="/achievements/1/reward"`, `name="reward" value="旅行"`, ">保存</button>")
	if strings.Contains(body, "/achievements/2/reward") {
		t.Error("the reward of an achieved achievement is editable")
	}
}

func TestPostAchievementReward_UpdatesAndRedirects(t *testing.T) {
	var gotID int64
	var gotReward string
	h := newAchievementHandler(achievementServiceStub{
		updateRewardFn: func(_ context.Context, id int64, reward string) error {
			gotID, gotReward = id, reward
			return nil
		},
	})

	w := postForm(h, "/achievements/3/reward", "reward=旅行に行く")

	assertRedirect(t, w, "/achievements?notice=saved")
	if gotID != 3 || gotReward != "旅行に行く" {
		t.Errorf("UpdateReward called with (%d, %q), want (3, 旅行に行く)", gotID, gotReward)
	}
}

func TestPostAchievementReward_ShowsErrorUnderItsInput(t *testing.T) {
	h := newAchievementHandler(achievementServiceStub{
		list: model.AchievementList{Unachieved: []model.Achievement{
			{ID: 1, Target: 20, Reward: "本"},
			{ID: 3, Target: 100, Reward: "旅行"},
			{ID: 4, Target: 200, Reward: "寿司"},
		}},
		updateRewardFn: func(context.Context, int64, string) error { return service.ErrRewardTooLong },
	})

	w := postForm(h, "/achievements/3/reward", "reward=長すぎる報酬")

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	body := w.Body.String()
	assertInOrder(t, body, `value="本"`, "総合 Lv.100 に到達", `value="長すぎる報酬"`,
		"報酬は50文字以内にしてください", "総合 Lv.200 に到達", `value="寿司"`)
	if n := strings.Count(body, `class="field-error"`); n != 1 {
		t.Errorf("%d errors are shown, want 1", n)
	}
}

func TestPostAchievementReward_RedirectsWithErrorWhenNotEditable(t *testing.T) {
	tests := []struct {
		err          error
		wantLocation string
		wantMsg      string
	}{
		{service.ErrAlreadyAchieved, "/achievements?error=achievement-achieved", "この実績はすでに達成したため、報酬を変更できません"},
		{service.ErrAchievementNotFound, "/achievements?error=achievement-deleted", "この実績はすでに削除されています"},
	}
	for _, tt := range tests {
		t.Run(tt.wantLocation, func(t *testing.T) {
			h := newAchievementHandler(achievementServiceStub{
				updateRewardFn: func(context.Context, int64, string) error { return fmt.Errorf("update: %w", tt.err) },
			})

			assertRedirect(t, postForm(h, "/achievements/3/reward", "reward=旅行"), tt.wantLocation)

			assertInOrder(t, getBody(t, h, tt.wantLocation), "<main>", tt.wantMsg, "未達成")
		})
	}
}

func TestPostAchievementReward_ErrorStatus(t *testing.T) {
	h := newAchievementHandler(achievementServiceStub{
		updateRewardFn: func(context.Context, int64, string) error { return errors.New("db down") },
	})
	tests := []struct {
		name, path, form string
		want             int
	}{
		{"id が数値でない", "/achievements/abc/reward", "reward=旅行", http.StatusBadRequest},
		{"フォームを読めない", "/achievements/3/reward", "reward=%zz", http.StatusBadRequest},
		{"保存に失敗", "/achievements/3/reward", "reward=旅行", http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if w := postForm(h, tt.path, tt.form); w.Code != tt.want {
				t.Errorf("expected status %d, got %d", tt.want, w.Code)
			}
		})
	}
}

func TestGetAchievements_DeleteButtonsAskForConfirmation(t *testing.T) {
	h := newAchievementHandler(achievementServiceStub{list: model.AchievementList{
		Unachieved: []model.Achievement{{ID: 1, Target: 100}},
		Achieved:   []model.Achievement{{ID: 2, Target: 5, AchievedDate: "2026-02-01"}},
	}})

	body := getBody(t, h, "/achievements")

	assertInOrder(t, body,
		`action="/achievements/1/delete"`, "confirm('「総合 Lv.100 に到達」を削除しますか？')", ">削除</button>",
		`action="/achievements/2/delete"`, "confirm('「総合 Lv.5 に到達」を削除しますか？')", ">削除</button>")
}

func TestPostAchievementDelete(t *testing.T) {
	tests := []struct {
		name         string
		err          error
		wantStatus   int
		wantLocation string
	}{
		{"成功", nil, http.StatusSeeOther, "/achievements?notice=deleted"},
		{"すでに削除", fmt.Errorf("delete: %w", service.ErrAchievementNotFound), http.StatusSeeOther, "/achievements?error=achievement-deleted"},
		{"失敗", errors.New("db down"), http.StatusInternalServerError, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotID int64
			h := newAchievementHandler(achievementServiceStub{
				deleteFn: func(_ context.Context, id int64) error { gotID = id; return tt.err },
			})

			w := postForm(h, "/achievements/3/delete", "")

			if w.Code != tt.wantStatus || w.Header().Get("Location") != tt.wantLocation {
				t.Errorf("got %d %q, want %d %q", w.Code, w.Header().Get("Location"), tt.wantStatus, tt.wantLocation)
			}
			if gotID != 3 {
				t.Errorf("Delete called with id %d, want 3", gotID)
			}
		})
	}
}

func TestPostAchievementDelete_ReturnsBadRequestForInvalidID(t *testing.T) {
	if w := postForm(newAchievementHandler(achievementServiceStub{}), "/achievements/abc/delete", ""); w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
}

func TestGetAchievements_ShowsNoticeAtTheTop(t *testing.T) {
	tests := []struct {
		notice  string
		wantMsg string
	}{
		{"added", "追加しました"},
		{"saved", "保存しました"},
		{"deleted", "削除しました"},
	}
	for _, tt := range tests {
		t.Run(tt.notice, func(t *testing.T) {
			body := getBody(t, newAchievementHandler(achievementServiceStub{}), "/achievements?notice="+tt.notice)

			assertInOrder(t, body, "<main>", `role="status">`+tt.wantMsg, "未達成")
		})
	}
}

func TestGetAchievements_IgnoresUnknownMessageKeys(t *testing.T) {
	body := getBody(t, newAchievementHandler(achievementServiceStub{}), "/achievements?notice=foo&error=<script>")

	for _, unwanted := range []string{`role="status"`, `role="alert"`, "<script>"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("body contains %q", unwanted)
		}
	}
}
