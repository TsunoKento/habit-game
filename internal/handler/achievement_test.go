package handler_test

import (
	"context"
	"errors"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"habit-game/internal/handler"
	"habit-game/internal/model"
	"habit-game/templates"
)

type achievementServiceStub struct {
	list model.AchievementList
	err  error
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
		Level: 12,
		Unachieved: []model.Achievement{
			{ID: 1, Target: 100, Reward: "旅行に行く"},
			{ID: 3, Target: 20},
		},
		Achieved: []model.Achievement{
			{ID: 4, Target: 10, Reward: "新しい本を買う", AchievedDate: "2026-03-12"},
			{ID: 2, Target: 5, AchievedDate: "2026-02-01"},
		},
	}})

	body := getBody(t, h, "/achievements")

	assertInOrder(t, body,
		`href="/"`,
		"未達成",
		"総合 Lv.100 に到達", "現在 Lv.12", "旅行に行く",
		"総合 Lv.20 に到達", "現在 Lv.12",
		"達成済み",
		"総合 Lv.10 に到達", "報酬: 新しい本を買う", "2026-03-12 に達成",
		"総合 Lv.5 に到達", "2026-02-01 に達成",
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
