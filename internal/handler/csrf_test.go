package handler_test

import (
	"context"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"habit-game/internal/handler"
	"habit-game/internal/model"
	"habit-game/templates"
)

// postRoutes lists every POST route with a form that succeeds, and where the
// route redirects to on success.
var postRoutes = []struct {
	path         string
	form         string
	wantLocation string
}{
	{"/habits", "name=読書", "/settings?notice=added"},
	{"/habits/1/delete", "", "/settings?notice=deleted"},
	{"/habits/1/done", "", "/"},
	{"/days/2026-01-01/habits/1/done", "", "/days/2026-01-01"},
	{"/settings", "name_1=早起き&exp_1=100", "/settings?notice=saved"},
	{"/settings/distribute", "", "/settings?notice=distributed"},
	{"/achievements", "type=level&target=100", "/achievements?notice=added"},
	{"/achievements/1/reward", "reward=旅行", "/achievements?notice=saved"},
	{"/achievements/1/delete", "", "/achievements?notice=deleted"},
}

// newChangeCountingHandler returns a handler whose services count the calls
// that change data in changes.
func newChangeCountingHandler(changes *int) http.Handler {
	changeByID := func(context.Context, int64) error { *changes++; return nil }
	return handler.New(handler.Deps{
		SettingsTmpl: template.Must(template.ParseFS(templates.FS, "settings.html")),
		Service: &mockHabitService{
			habits:       []model.Habit{{ID: 1, Name: "早起き", ExpPerDone: 100}},
			addFn:        func(context.Context, string) error { *changes++; return nil },
			deleteFn:     changeByID,
			settingsFn:   func(context.Context, []model.Habit) error { *changes++; return nil },
			distributeFn: func(context.Context) error { *changes++; return nil },
		},
		DoneService: habitDoneServiceStub{
			markDoneFn:   changeByID,
			markDoneOnFn: func(context.Context, int64, time.Time) error { *changes++; return nil },
		},
		ExpService: expServiceStub{},
		AchievementService: achievementServiceStub{
			addFn:          func(context.Context, string, int, string) error { *changes++; return nil },
			updateRewardFn: func(context.Context, int64, string) error { *changes++; return nil },
			deleteFn:       changeByID,
		},
	})
}

// postFormWithHeaders sends a form POST to h at http://localhost:8080 with
// the given headers and returns the recorded response.
func postFormWithHeaders(h http.Handler, path, form string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8080"+path, strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestPost_RejectsCrossOriginRequests(t *testing.T) {
	origins := []struct {
		name    string
		headers map[string]string
	}{
		{"別サイト", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}},
		{"同じホストの別ポート", map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "http://localhost:3000"}},
		{"Sec-Fetch-Site を送らないブラウザ", map[string]string{"Origin": "https://evil.example"}},
	}
	for _, route := range postRoutes {
		for _, origin := range origins {
			t.Run(route.path+" "+origin.name, func(t *testing.T) {
				changes := 0

				w := postFormWithHeaders(newChangeCountingHandler(&changes), route.path, route.form, origin.headers)

				if w.Code != http.StatusForbidden {
					t.Errorf("expected status 403, got %d", w.Code)
				}
				if changes != 0 {
					t.Errorf("data was changed %d times, want 0", changes)
				}
			})
		}
	}
}

func TestPost_AcceptsSameOriginAndNonBrowserRequests(t *testing.T) {
	senders := []struct {
		name    string
		headers map[string]string
	}{
		{"同一オリジン", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://localhost:8080"}},
		{"Sec-Fetch-Site を送らないブラウザの同一オリジン", map[string]string{"Origin": "http://localhost:8080"}},
		{"どちらのヘッダも送らないクライアント", nil},
	}
	for _, route := range postRoutes {
		for _, sender := range senders {
			t.Run(route.path+" "+sender.name, func(t *testing.T) {
				changes := 0

				w := postFormWithHeaders(newChangeCountingHandler(&changes), route.path, route.form, sender.headers)

				if w.Code != http.StatusSeeOther {
					t.Errorf("expected status 303, got %d", w.Code)
				}
				if location := w.Header().Get("Location"); location != route.wantLocation {
					t.Errorf("Location = %q, want %q", location, route.wantLocation)
				}
				if changes != 1 {
					t.Errorf("data was changed %d times, want 1", changes)
				}
			})
		}
	}
}
