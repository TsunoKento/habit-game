package handler_test

import (
	"context"
	"errors"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"habit-game/internal/handler"
	"habit-game/internal/model"
	"habit-game/internal/service"
	"habit-game/templates"
)

type habitDoneServiceStub struct {
	markDoneFn       func(ctx context.Context, habitID int64) error
	markDoneOnFn     func(ctx context.Context, habitID int64, date time.Time) error
	markUndoneFn     func(ctx context.Context, habitID int64) error
	doneHabitIDsFn   func(ctx context.Context) (map[int64]bool, error)
	doneHabitIDsOnFn func(ctx context.Context, date time.Time) (map[int64]bool, error)
	isTodayFn        func(date time.Time) bool
	streakFn         func(ctx context.Context, habitID int64) (int, error)
}

func (s habitDoneServiceStub) IsToday(date time.Time) bool {
	if s.isTodayFn != nil {
		return s.isTodayFn(date)
	}
	return false
}

func (s habitDoneServiceStub) MarkDoneOn(ctx context.Context, habitID int64, date time.Time) error {
	if s.markDoneOnFn != nil {
		return s.markDoneOnFn(ctx, habitID, date)
	}
	return nil
}

func (s habitDoneServiceStub) DoneHabitIDsOn(ctx context.Context, date time.Time) (map[int64]bool, error) {
	if s.doneHabitIDsOnFn != nil {
		return s.doneHabitIDsOnFn(ctx, date)
	}
	return map[int64]bool{}, nil
}

func (s habitDoneServiceStub) MarkDone(ctx context.Context, habitID int64) error {
	if s.markDoneFn != nil {
		return s.markDoneFn(ctx, habitID)
	}
	return nil
}

func (s habitDoneServiceStub) MarkUndone(ctx context.Context, habitID int64) error {
	if s.markUndoneFn != nil {
		return s.markUndoneFn(ctx, habitID)
	}
	return nil
}

func (s habitDoneServiceStub) Streak(ctx context.Context, habitID int64) (int, error) {
	if s.streakFn != nil {
		return s.streakFn(ctx, habitID)
	}
	return 0, nil
}

func (s habitDoneServiceStub) DoneHabitIDs(ctx context.Context) (map[int64]bool, error) {
	if s.doneHabitIDsFn != nil {
		return s.doneHabitIDsFn(ctx)
	}
	return map[int64]bool{}, nil
}

type expServiceStub struct {
	calculateFn func(ctx context.Context) (*service.ExpResult, error)
}

func (s expServiceStub) Calculate(ctx context.Context) (*service.ExpResult, error) {
	if s.calculateFn != nil {
		return s.calculateFn(ctx)
	}
	return &service.ExpResult{Level: 1}, nil
}

type mockHabitService struct {
	habits      []model.Habit
	err         error
	updateExpFn func(ctx context.Context, updates map[int64]int) error
}

func (m *mockHabitService) FindAll(_ context.Context) ([]model.Habit, error) {
	return m.habits, m.err
}

func (m *mockHabitService) UpdateExpPerDone(ctx context.Context, updates map[int64]int) error {
	if m.updateExpFn != nil {
		return m.updateExpFn(ctx, updates)
	}
	return nil
}

func TestGetSettings_ShowsHabitExpPerDone(t *testing.T) {
	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	settingsTmpl := template.Must(template.ParseFS(templates.FS, "settings.html"))
	svc := &mockHabitService{
		habits: []model.Habit{
			{ID: 1, Name: "早起き", ExpPerDone: 33},
			{ID: 2, Name: "英語学習", ExpPerDone: 33},
			{ID: 3, Name: "運動", ExpPerDone: 34},
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:         indexTmpl,
		SettingsTmpl: settingsTmpl,
		Service:      svc,
		DoneService:  habitDoneServiceStub{},
		ExpService:   expServiceStub{},
	})

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Result().StatusCode)
	}
	body := w.Body.String()
	for _, want := range []string{"早起き", "英語学習", "運動", "33", "34"} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %q", want)
		}
	}
	if !strings.Contains(body, "合計: 100") {
		t.Errorf("body does not contain '合計: 100'")
	}
}

func TestGetSettings_Returns500WhenServiceFails(t *testing.T) {
	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	settingsTmpl := template.Must(template.ParseFS(templates.FS, "settings.html"))
	svc := &mockHabitService{err: errors.New("db down")}
	h := handler.New(handler.Deps{
		Tmpl:         indexTmpl,
		SettingsTmpl: settingsTmpl,
		Service:      svc,
		DoneService:  habitDoneServiceStub{},
		ExpService:   expServiceStub{},
	})

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", w.Code)
	}
}

func TestPostSettings_Returns500WhenServiceFails(t *testing.T) {
	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	settingsTmpl := template.Must(template.ParseFS(templates.FS, "settings.html"))
	svc := &mockHabitService{
		habits: []model.Habit{
			{ID: 1, Name: "早起き", ExpPerDone: 33},
			{ID: 2, Name: "英語学習", ExpPerDone: 33},
			{ID: 3, Name: "運動", ExpPerDone: 34},
		},
		updateExpFn: func(ctx context.Context, updates map[int64]int) error {
			return errors.New("db down")
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:         indexTmpl,
		SettingsTmpl: settingsTmpl,
		Service:      svc,
		DoneService:  habitDoneServiceStub{},
		ExpService:   expServiceStub{},
	})

	form := strings.NewReader("exp_1=50&exp_2=30&exp_3=20")
	req := httptest.NewRequest(http.MethodPost, "/settings", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", w.Code)
	}
}

func TestPostSettings_ValidationError(t *testing.T) {
	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	settingsTmpl := template.Must(template.ParseFS(templates.FS, "settings.html"))
	svc := &mockHabitService{
		habits: []model.Habit{
			{ID: 1, Name: "早起き", ExpPerDone: 33},
			{ID: 2, Name: "英語学習", ExpPerDone: 33},
			{ID: 3, Name: "運動", ExpPerDone: 34},
		},
		updateExpFn: func(ctx context.Context, updates map[int64]int) error {
			return service.ErrExpSumInvalid
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:         indexTmpl,
		SettingsTmpl: settingsTmpl,
		Service:      svc,
		DoneService:  habitDoneServiceStub{},
		ExpService:   expServiceStub{},
	})

	form := strings.NewReader("exp_1=50&exp_2=30&exp_3=10")
	req := httptest.NewRequest(http.MethodPost, "/settings", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Result().StatusCode)
	}
	body := w.Body.String()
	if !strings.Contains(body, "基本経験値の合計は100にしてください") {
		t.Errorf("body does not contain validation error message: %s", body)
	}
}

func TestPostSettings_ValueValidationError(t *testing.T) {
	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	settingsTmpl := template.Must(template.ParseFS(templates.FS, "settings.html"))
	svc := &mockHabitService{
		habits: []model.Habit{
			{ID: 1, Name: "早起き", ExpPerDone: 33},
			{ID: 2, Name: "英語学習", ExpPerDone: 33},
			{ID: 3, Name: "運動", ExpPerDone: 34},
		},
		updateExpFn: func(ctx context.Context, updates map[int64]int) error {
			return service.ErrExpValueInvalid
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:         indexTmpl,
		SettingsTmpl: settingsTmpl,
		Service:      svc,
		DoneService:  habitDoneServiceStub{},
		ExpService:   expServiceStub{},
	})

	form := strings.NewReader("exp_1=0&exp_2=50&exp_3=50")
	req := httptest.NewRequest(http.MethodPost, "/settings", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Result().StatusCode)
	}
	body := w.Body.String()
	if !strings.Contains(body, "各基本経験値は1以上にしてください") {
		t.Errorf("body does not contain validation error message: %s", body)
	}
}

func TestPostSettings_UpdatesExpPerDone(t *testing.T) {
	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	settingsTmpl := template.Must(template.ParseFS(templates.FS, "settings.html"))
	var updatedExp map[int64]int
	svc := &mockHabitService{
		habits: []model.Habit{
			{ID: 1, Name: "早起き", ExpPerDone: 33},
			{ID: 2, Name: "英語学習", ExpPerDone: 33},
			{ID: 3, Name: "運動", ExpPerDone: 34},
		},
		updateExpFn: func(ctx context.Context, updates map[int64]int) error {
			updatedExp = updates
			return nil
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:         indexTmpl,
		SettingsTmpl: settingsTmpl,
		Service:      svc,
		DoneService:  habitDoneServiceStub{},
		ExpService:   expServiceStub{},
	})

	form := strings.NewReader("exp_1=50&exp_2=30&exp_3=20")
	req := httptest.NewRequest(http.MethodPost, "/settings", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Result().StatusCode)
	}
	if location := w.Result().Header.Get("Location"); location != "/settings" {
		t.Fatalf("Location = %q, want /settings", location)
	}
	if updatedExp == nil {
		t.Fatal("expected UpdateExpPerDone to be called")
	}
	if updatedExp[1] != 50 || updatedExp[2] != 30 || updatedExp[3] != 20 {
		t.Fatalf("unexpected updates: %v", updatedExp)
	}
}

func TestGetDashboard_HasSettingsLink(t *testing.T) {
	tmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	svc := &mockHabitService{}
	h := handler.New(handler.Deps{
		Tmpl:        tmpl,
		Service:     svc,
		DoneService: habitDoneServiceStub{},
		ExpService:  expServiceStub{},
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Result().StatusCode)
	}
	body := w.Body.String()
	if !strings.Contains(body, "/settings") {
		t.Errorf("body does not contain link to /settings")
	}
}

func TestGetDashboard(t *testing.T) {
	tmpl := template.Must(template.New("index").Parse(`<h1>Habit Growth Tracker</h1>`))
	svc := &mockHabitService{}
	h := handler.New(handler.Deps{
		Tmpl:        tmpl,
		Service:     svc,
		DoneService: habitDoneServiceStub{},
		ExpService:  expServiceStub{},
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Result().StatusCode)
	}
	if !strings.Contains(w.Body.String(), "Habit Growth Tracker") {
		t.Errorf("body does not contain 'Habit Growth Tracker': %s", w.Body.String())
	}
}

func TestGetDashboard_RendersHabitCards(t *testing.T) {
	tmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	svc := &mockHabitService{
		habits: []model.Habit{
			{ID: 1, Name: "早起き"},
			{ID: 2, Name: "英語学習"},
			{ID: 3, Name: "運動"},
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:        tmpl,
		Service:     svc,
		DoneService: habitDoneServiceStub{},
		ExpService:  expServiceStub{},
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Result().StatusCode)
	}
	body := w.Body.String()
	for _, want := range []string{"早起き", "英語学習", "運動", "達成する"} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %q", want)
		}
	}
}

func TestGetDashboard_Returns500WhenServiceFails(t *testing.T) {
	tmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	svc := &mockHabitService{err: errors.New("db down")}
	h := handler.New(handler.Deps{
		Tmpl:        tmpl,
		Service:     svc,
		DoneService: habitDoneServiceStub{},
		ExpService:  expServiceStub{},
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "internal server error") {
		t.Fatalf("unexpected body: %q", w.Body.String())
	}
}

func TestGetDashboard_ShowsDoneStateFromService(t *testing.T) {
	tmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	svc := &mockHabitService{
		habits: []model.Habit{
			{ID: 1, Name: "早起き"},
			{ID: 2, Name: "英語学習"},
		},
	}
	doneSvc := habitDoneServiceStub{
		doneHabitIDsFn: func(ctx context.Context) (map[int64]bool, error) {
			return map[int64]bool{1: true}, nil
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:        tmpl,
		Service:     svc,
		DoneService: doneSvc,
		ExpService:  expServiceStub{},
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Result().StatusCode)
	}
	body := w.Body.String()
	if !strings.Contains(body, "取り消す") {
		t.Errorf("body does not contain '取り消す': %s", body)
	}
	if !strings.Contains(body, "達成する") {
		t.Errorf("body does not contain '達成する': %s", body)
	}
}

func TestPostHabitDone_RedirectsToDashboard(t *testing.T) {
	var gotHabitID int64
	h := handler.New(handler.Deps{
		DoneService: habitDoneServiceStub{
			markDoneFn: func(ctx context.Context, habitID int64) error {
				gotHabitID = habitID
				return nil
			},
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/habits/2/done", nil)
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Result().StatusCode)
	}
	if gotHabitID != 2 {
		t.Fatalf("MarkDone habitID = %d, want 2", gotHabitID)
	}
	if location := w.Result().Header.Get("Location"); location != "/" {
		t.Fatalf("Location = %q, want /", location)
	}
}

func TestPostHabitUndone_RedirectsToDashboard(t *testing.T) {
	var gotHabitID int64
	h := handler.New(handler.Deps{
		DoneService: habitDoneServiceStub{
			markUndoneFn: func(ctx context.Context, habitID int64) error {
				gotHabitID = habitID
				return nil
			},
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/habits/3/undone", nil)
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Result().StatusCode)
	}
	if gotHabitID != 3 {
		t.Fatalf("MarkUndone habitID = %d, want 3", gotHabitID)
	}
	if location := w.Result().Header.Get("Location"); location != "/" {
		t.Fatalf("Location = %q, want /", location)
	}
}

func TestPostHabitUndone_ReturnsBadRequestForInvalidID(t *testing.T) {
	h := handler.New(handler.Deps{
		DoneService: habitDoneServiceStub{
			markUndoneFn: func(ctx context.Context, habitID int64) error {
				t.Fatal("MarkUndone should not be called for invalid ID")
				return nil
			},
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/habits/not-a-number/undone", nil)
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", w.Result().StatusCode)
	}
}

type historyServiceStub struct {
	buildHistoryFn func(ctx context.Context, rangeType string) (*model.HistoryData, error)
}

func (s historyServiceStub) BuildHistory(ctx context.Context, rangeType string) (*model.HistoryData, error) {
	if s.buildHistoryFn != nil {
		return s.buildHistoryFn(ctx, rangeType)
	}
	return &model.HistoryData{CurrentRange: "month"}, nil
}

func TestGetHistory_RendersHistoryPage(t *testing.T) {
	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	historyTmpl := template.Must(template.New("history").Parse(
		`<h1>履歴</h1>{{range .Rows}}<tr><td>{{.Date}}</td></tr>{{end}}`,
	))
	svc := &mockHabitService{}
	historySvc := historyServiceStub{
		buildHistoryFn: func(ctx context.Context, rangeType string) (*model.HistoryData, error) {
			return &model.HistoryData{
				Habits: []model.Habit{{ID: 1, Name: "早起き"}},
				Rows: []model.HistoryRow{
					{Date: "2026-04-12", DoneByHabit: map[int64]bool{1: true}},
					{Date: "2026-04-11", DoneByHabit: map[int64]bool{}},
				},
				CurrentRange: "month",
			}, nil
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:           indexTmpl,
		HistoryTmpl:    historyTmpl,
		Service:        svc,
		DoneService:    habitDoneServiceStub{},
		ExpService:     expServiceStub{},
		HistoryService: historySvc,
	})

	req := httptest.NewRequest(http.MethodGet, "/history", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "履歴") {
		t.Errorf("body does not contain '履歴': %s", body)
	}
	if !strings.Contains(body, "2026-04-12") {
		t.Errorf("body does not contain '2026-04-12': %s", body)
	}
}

func TestGetDashboard_HasHistoryLink(t *testing.T) {
	tmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	svc := &mockHabitService{}
	h := handler.New(handler.Deps{
		Tmpl:        tmpl,
		Service:     svc,
		DoneService: habitDoneServiceStub{},
		ExpService:  expServiceStub{},
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "/history") {
		t.Errorf("dashboard does not contain link to /history")
	}
}

func TestGetHistory_RendersActualTemplate(t *testing.T) {
	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	historyTmpl := template.Must(template.ParseFS(templates.FS, "history.html"))
	historySvc := historyServiceStub{
		buildHistoryFn: func(ctx context.Context, rangeType string) (*model.HistoryData, error) {
			return &model.HistoryData{
				Habits: []model.Habit{
					{ID: 1, Name: "早起き"},
					{ID: 2, Name: "英語学習"},
				},
				Rows: []model.HistoryRow{
					{Date: "2026-04-12", DoneByHabit: map[int64]bool{1: true}},
					{Date: "2026-04-11", DoneByHabit: map[int64]bool{1: true, 2: true}},
				},
				CurrentRange: "month",
			}, nil
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:           indexTmpl,
		HistoryTmpl:    historyTmpl,
		DoneService:    habitDoneServiceStub{},
		ExpService:     expServiceStub{},
		HistoryService: historySvc,
	})

	req := httptest.NewRequest(http.MethodGet, "/history", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	body := w.Body.String()

	// テーブルヘッダに習慣名
	for _, name := range []string{"早起き", "英語学習"} {
		if !strings.Contains(body, name) {
			t.Errorf("body does not contain %q", name)
		}
	}
	// 達成: ○、未達成: -
	if !strings.Contains(body, "○") {
		t.Errorf("body does not contain '○'")
	}
	if !strings.Contains(body, "-") {
		t.Errorf("body does not contain '-'")
	}
	// 切り替えリンク
	if !strings.Contains(body, "range=week") {
		t.Errorf("body does not contain link to week range")
	}
	if !strings.Contains(body, "range=month") {
		t.Errorf("body does not contain link to month range")
	}
	// ダッシュボードへの戻りリンク
	if !strings.Contains(body, "href=\"/\"") {
		t.Errorf("body does not contain link to dashboard")
	}
}

func TestGetHistory_DateLinksToDayPage(t *testing.T) {
	historyTmpl := template.Must(template.ParseFS(templates.FS, "history.html"))
	historySvc := historyServiceStub{
		buildHistoryFn: func(ctx context.Context, rangeType string) (*model.HistoryData, error) {
			return &model.HistoryData{
				Habits: []model.Habit{{ID: 1, Name: "早起き"}},
				Rows: []model.HistoryRow{
					{Date: "2026-04-12", DoneByHabit: map[int64]bool{}},
					{Date: "2026-04-11", DoneByHabit: map[int64]bool{1: true}},
				},
				CurrentRange: "month",
			}, nil
		},
	}
	h := handler.New(handler.Deps{
		HistoryTmpl:    historyTmpl,
		HistoryService: historySvc,
	})

	req := httptest.NewRequest(http.MethodGet, "/history", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	body := w.Body.String()
	for _, want := range []string{`href="/days/2026-04-12">2026-04-12</a>`, `href="/days/2026-04-11">2026-04-11</a>`} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %q", want)
		}
	}
}

func TestGetHistory_WeekRange(t *testing.T) {
	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	historyTmpl := template.Must(template.New("history").Parse(
		`range={{.CurrentRange}}`,
	))
	var gotRange string
	historySvc := historyServiceStub{
		buildHistoryFn: func(ctx context.Context, rangeType string) (*model.HistoryData, error) {
			gotRange = rangeType
			return &model.HistoryData{CurrentRange: rangeType}, nil
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:           indexTmpl,
		HistoryTmpl:    historyTmpl,
		DoneService:    habitDoneServiceStub{},
		ExpService:     expServiceStub{},
		HistoryService: historySvc,
	})

	req := httptest.NewRequest(http.MethodGet, "/history?range=week", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if gotRange != "week" {
		t.Errorf("service received range = %q, want %q", gotRange, "week")
	}
	if !strings.Contains(w.Body.String(), "range=week") {
		t.Errorf("body does not contain 'range=week': %s", w.Body.String())
	}
}

func TestGetHistory_Returns500WhenServiceFails(t *testing.T) {
	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	historyTmpl := template.Must(template.New("history").Parse(`ok`))
	historySvc := historyServiceStub{
		buildHistoryFn: func(ctx context.Context, rangeType string) (*model.HistoryData, error) {
			return nil, errors.New("db down")
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:           indexTmpl,
		HistoryTmpl:    historyTmpl,
		DoneService:    habitDoneServiceStub{},
		ExpService:     expServiceStub{},
		HistoryService: historySvc,
	})

	req := httptest.NewRequest(http.MethodGet, "/history", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", w.Code)
	}
}

func TestGetHistory_Returns500WhenTemplateFails(t *testing.T) {
	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	historyTmpl := template.Must(template.New("history").Parse(`{{.NotExisting.Field}}`))
	h := handler.New(handler.Deps{
		Tmpl:           indexTmpl,
		HistoryTmpl:    historyTmpl,
		DoneService:    habitDoneServiceStub{},
		ExpService:     expServiceStub{},
		HistoryService: historyServiceStub{},
	})

	req := httptest.NewRequest(http.MethodGet, "/history", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", w.Code)
	}
}

func TestPostHabitDone_ReturnsBadRequestForInvalidID(t *testing.T) {
	h := handler.New(handler.Deps{
		DoneService: habitDoneServiceStub{
			markDoneFn: func(ctx context.Context, habitID int64) error {
				t.Fatal("MarkDone should not be called for invalid ID")
				return nil
			},
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/habits/not-a-number/done", nil)
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", w.Result().StatusCode)
	}
}

func TestGetDashboard_ShowsStreak(t *testing.T) {
	tmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	svc := &mockHabitService{
		habits: []model.Habit{
			{ID: 1, Name: "早起き"},
			{ID: 2, Name: "英語学習"},
		},
	}
	doneSvc := habitDoneServiceStub{
		doneHabitIDsFn: func(ctx context.Context) (map[int64]bool, error) {
			return map[int64]bool{1: true}, nil
		},
		streakFn: func(ctx context.Context, habitID int64) (int, error) {
			if habitID == 1 {
				return 5, nil
			}
			return 0, nil
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:        tmpl,
		Service:     svc,
		DoneService: doneSvc,
		ExpService:  expServiceStub{},
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Result().StatusCode)
	}
	body := w.Body.String()
	if !strings.Contains(body, "5日連続") {
		t.Errorf("body does not contain '5日連続': %s", body)
	}
	if !strings.Contains(body, "0日連続") {
		t.Errorf("body does not contain '0日連続': %s", body)
	}
}

func TestGetDashboard_ShowsExpAndLevel(t *testing.T) {
	tmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	svc := &mockHabitService{
		habits: []model.Habit{
			{ID: 1, Name: "早起き", ExpPerDone: 33},
			{ID: 2, Name: "英語学習", ExpPerDone: 33},
			{ID: 3, Name: "運動", ExpPerDone: 34},
		},
	}
	expSvc := expServiceStub{
		calculateFn: func(ctx context.Context) (*service.ExpResult, error) {
			return &service.ExpResult{
				TotalExp: 200,
				Level:    3,
			}, nil
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:        tmpl,
		Service:     svc,
		DoneService: habitDoneServiceStub{},
		ExpService:  expSvc,
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Result().StatusCode)
	}
	body := w.Body.String()
	if !strings.Contains(body, "Lv.3") {
		t.Errorf("body does not contain 'Lv.3'")
	}
	if !strings.Contains(body, "200 EXP") {
		t.Errorf("body does not contain '200 EXP'")
	}
	if got := strings.Count(body, " EXP"); got != 1 {
		t.Errorf("body should contain exactly 1 EXP display (header only), got %d", got)
	}
}

// newDayHandler は過去日画面のテスト用に、習慣2件と実テンプレートで handler を組み立てる。
func newDayHandler(doneSvc habitDoneServiceStub) http.Handler {
	return handler.New(handler.Deps{
		DayTmpl:      template.Must(template.ParseFS(templates.FS, "day.html")),
		NotFoundTmpl: template.Must(template.ParseFS(templates.FS, "notfound.html")),
		Service: &mockHabitService{
			habits: []model.Habit{
				{ID: 1, Name: "早起き"},
				{ID: 2, Name: "英語学習"},
			},
		},
		DoneService: doneSvc,
	})
}

func TestGetDay_RendersPastDayPage(t *testing.T) {
	h := newDayHandler(habitDoneServiceStub{})

	req := httptest.NewRequest(http.MethodGet, "/days/2026-03-20", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	body := w.Body.String()
	for _, want := range []string{"過去の記録", "2026年03月20日(金)", `href="/history"`, "早起き", "英語学習"} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %q", want)
		}
	}
	for _, unwanted := range []string{"Lv.", "EXP", "日連続"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("body should not contain %q", unwanted)
		}
	}
}

func TestGetDay_ShowsDoneButtonOnlyForUndoneHabits(t *testing.T) {
	var gotDate string
	h := newDayHandler(habitDoneServiceStub{
		doneHabitIDsOnFn: func(ctx context.Context, date time.Time) (map[int64]bool, error) {
			gotDate = date.Format(time.DateOnly)
			return map[int64]bool{2: true}, nil
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/days/2026-03-20", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if gotDate != "2026-03-20" {
		t.Fatalf("DoneHabitIDsOn date = %q, want 2026-03-20", gotDate)
	}
	body := w.Body.String()
	if !strings.Contains(body, `action="/days/2026-03-20/habits/1/done"`) {
		t.Errorf("body does not contain done form for undone habit 1: %s", body)
	}
	if strings.Contains(body, "/days/2026-03-20/habits/2/done") {
		t.Errorf("body should not contain done form for done habit 2")
	}
	if strings.Count(body, "達成する") != 1 {
		t.Errorf("body should contain exactly one 達成する button, got %d", strings.Count(body, "達成する"))
	}
	if !strings.Contains(body, `class="habit-name done">英語学習`) {
		t.Errorf("done habit should be grayed out: %s", body)
	}
	if strings.Contains(body, "取り消す") {
		t.Errorf("past day page should not offer 取り消す")
	}
}

// assertNotFoundPage は 404 ステータスで 404 ページが描画されたことを確認する。
func assertNotFoundPage(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	body := w.Body.String()
	for _, want := range []string{"404", "ページが見つかりません", `href="/"`, `href="/history"`} {
		if !strings.Contains(body, want) {
			t.Errorf("404 page does not contain %q: %s", want, body)
		}
	}
}

func TestGetDay_ShowsNotFoundPageForFutureDate(t *testing.T) {
	h := newDayHandler(habitDoneServiceStub{
		doneHabitIDsOnFn: func(ctx context.Context, date time.Time) (map[int64]bool, error) {
			return nil, service.ErrFutureDate
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/days/2026-03-27", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	assertNotFoundPage(t, w)
}

func TestGetDay_ShowsNotFoundPageForInvalidDate(t *testing.T) {
	for _, date := range []string{"2026-13-01", "2026-02-30", "not-a-date"} {
		t.Run(date, func(t *testing.T) {
			h := newDayHandler(habitDoneServiceStub{
				doneHabitIDsOnFn: func(ctx context.Context, _ time.Time) (map[int64]bool, error) {
					t.Error("DoneHabitIDsOn should not be called for an invalid date")
					return map[int64]bool{}, nil
				},
			})

			req := httptest.NewRequest(http.MethodGet, "/days/"+date, nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)

			assertNotFoundPage(t, w)
		})
	}
}

func TestGetDay_RedirectsTodayToDashboard(t *testing.T) {
	var gotDate string
	h := newDayHandler(habitDoneServiceStub{
		isTodayFn: func(date time.Time) bool {
			gotDate = date.Format(time.DateOnly)
			return true
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/days/2026-03-26", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Code)
	}
	if gotDate != "2026-03-26" {
		t.Fatalf("IsToday date = %q, want 2026-03-26", gotDate)
	}
	if location := w.Header().Get("Location"); location != "/" {
		t.Fatalf("Location = %q, want /", location)
	}
}

func TestPostDayHabitDone_RecordsAndRedirectsToDay(t *testing.T) {
	var gotHabitID int64
	var gotDate string
	h := newDayHandler(habitDoneServiceStub{
		markDoneOnFn: func(ctx context.Context, habitID int64, date time.Time) error {
			gotHabitID = habitID
			gotDate = date.Format(time.DateOnly)
			return nil
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/days/2026-03-20/habits/2/done", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Code)
	}
	if gotHabitID != 2 {
		t.Fatalf("MarkDoneOn habitID = %d, want 2", gotHabitID)
	}
	if gotDate != "2026-03-20" {
		t.Fatalf("MarkDoneOn date = %q, want 2026-03-20", gotDate)
	}
	if location := w.Header().Get("Location"); location != "/days/2026-03-20" {
		t.Fatalf("Location = %q, want /days/2026-03-20", location)
	}
}

func TestPostDayHabitDone_ReturnsBadRequestForFutureDate(t *testing.T) {
	h := newDayHandler(habitDoneServiceStub{
		markDoneOnFn: func(ctx context.Context, habitID int64, date time.Time) error {
			return service.ErrFutureDate
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/days/2026-03-27/habits/1/done", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", w.Code)
	}
}

func TestPostDayHabitDone_ReturnsBadRequestForInvalidPath(t *testing.T) {
	for name, path := range map[string]string{
		"invalid date": "/days/2026-13-01/habits/1/done",
		"invalid id":   "/days/2026-03-20/habits/not-a-number/done",
	} {
		t.Run(name, func(t *testing.T) {
			h := newDayHandler(habitDoneServiceStub{
				markDoneOnFn: func(ctx context.Context, habitID int64, date time.Time) error {
					t.Error("MarkDoneOn should not be called for an invalid path")
					return nil
				},
			})

			req := httptest.NewRequest(http.MethodPost, path, nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected status 400, got %d", w.Code)
			}
		})
	}
}

func TestGetUnknownPath_ShowsNotFoundPage(t *testing.T) {
	h := handler.New(handler.Deps{
		Tmpl:         template.Must(template.ParseFS(templates.FS, "index.html")),
		NotFoundTmpl: template.Must(template.ParseFS(templates.FS, "notfound.html")),
		Service:      &mockHabitService{},
		DoneService:  habitDoneServiceStub{},
		ExpService:   expServiceStub{},
	})

	for _, path := range []string{"/no-such-page", "/days/2026-03-20/extra"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)

			assertNotFoundPage(t, w)
		})
	}
}
