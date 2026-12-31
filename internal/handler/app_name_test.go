package handler_test

import (
	"context"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"habit-game/internal/handler"
	"habit-game/internal/model"
	"habit-game/templates"
)

func TestPages_ShowAppNameInTitle(t *testing.T) {
	h := handler.New(handler.Deps{
		HistoryTmpl:  template.Must(template.ParseFS(templates.FS, "history.html")),
		SettingsTmpl: template.Must(template.ParseFS(templates.FS, "settings.html")),
		DayTmpl:      template.Must(template.ParseFS(templates.FS, "day.html")),
		NotFoundTmpl: template.Must(template.ParseFS(templates.FS, "notfound.html")),
		Service:      &mockHabitService{},
		DoneService:  habitDoneServiceStub{},
		HistoryService: historyServiceStub{
			buildHistoryFn: func(context.Context, string) (*model.HistoryData, error) {
				return &model.HistoryData{}, nil
			},
		},
		AchievementService: achievementServiceStub{},
	})

	tests := []struct {
		path string
		want string
	}{
		{"/history", "<title>履歴 - 習慣レベル</title>"},
		{"/settings", "<title>設定 - 習慣レベル</title>"},
		{"/days/2026-03-20", "<title>過去の記録 - 習慣レベル</title>"},
		{"/no-such-page", "<title>ページが見つかりません - 習慣レベル</title>"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if !strings.Contains(w.Body.String(), tt.want) {
				t.Errorf("body does not contain %q", tt.want)
			}
		})
	}
}
