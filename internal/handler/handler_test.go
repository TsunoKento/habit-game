package handler_test

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"slices"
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
	habits       []model.Habit
	err          error
	addFn        func(ctx context.Context, name string) error
	deleteFn     func(ctx context.Context, id int64) error
	settingsFn   func(ctx context.Context, habits []model.Habit) error
	distributeFn func(ctx context.Context) error
}

func (m *mockHabitService) Distribute(ctx context.Context) error {
	if m.distributeFn != nil {
		return m.distributeFn(ctx)
	}
	return nil
}

func (m *mockHabitService) FindAll(_ context.Context) ([]model.Habit, error) {
	return m.habits, m.err
}

func (m *mockHabitService) Add(ctx context.Context, name string) error {
	if m.addFn != nil {
		return m.addFn(ctx, name)
	}
	return nil
}

func (m *mockHabitService) Delete(ctx context.Context, id int64) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

func (m *mockHabitService) UpdateSettings(ctx context.Context, habits []model.Habit) error {
	if m.settingsFn != nil {
		return m.settingsFn(ctx, habits)
	}
	return nil
}

// newTestHandler returns a handler that renders the real settings
// template with the given habit service.
func newTestHandler(svc *mockHabitService) http.Handler {
	return handler.New(handler.Deps{
		Tmpl:         template.Must(template.ParseFS(templates.FS, "index.html")),
		SettingsTmpl: template.Must(template.ParseFS(templates.FS, "settings.html")),
		Service:      svc,
		DoneService:  habitDoneServiceStub{},
		ExpService:   expServiceStub{},
	})
}

// postForm sends a form POST to h and returns the recorded response.
func postForm(h http.Handler, path, form string) *httptest.ResponseRecorder {
	return postFormWithHeaders(h, path, form, nil)
}

func TestPostHabits_AddsHabitAndRedirectsToSettings(t *testing.T) {
	var addedName string
	svc := &mockHabitService{
		addFn: func(_ context.Context, name string) error {
			addedName = name
			return nil
		},
	}

	w := postForm(newTestHandler(svc), "/habits", "name=読書")

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Code)
	}
	if location := w.Header().Get("Location"); location != "/settings?notice=added" {
		t.Fatalf("Location = %q, want /settings?notice=added", location)
	}
	if addedName != "読書" {
		t.Fatalf("Add called with %q, want %q", addedName, "読書")
	}
}

func TestPostHabits_ShowsValidationErrorOnSettings(t *testing.T) {
	tests := []struct {
		err     error
		wantMsg string
	}{
		{service.ErrHabitNameEmpty, "習慣名を入力してください"},
		{service.ErrHabitNameTooLong, "習慣名は30文字以内にしてください"},
		{service.ErrHabitNameDuplicate, "同じ名前の習慣がすでにあります"},
		{service.ErrHabitLimitReached, "習慣は100件までしか登録できません"},
	}
	for _, tt := range tests {
		t.Run(tt.wantMsg, func(t *testing.T) {
			svc := &mockHabitService{
				habits: []model.Habit{{ID: 1, Name: "早起き", ExpPerDone: 100}},
				addFn: func(context.Context, string) error {
					return fmt.Errorf("add habit: %w", tt.err)
				},
			}

			w := postForm(newTestHandler(svc), "/habits", "name=早起き")

			if w.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d", w.Code)
			}
			body := w.Body.String()
			if !strings.Contains(body, `name="exp_1"`) {
				t.Errorf("body does not contain the current habits")
			}
			assertInOrder(t, body, `aria-label="追加する習慣名"`, tt.wantMsg, ">追加</button>")
		})
	}
}

func TestPostHabits_KeepsSubmittedNameOnValidationError(t *testing.T) {
	svc := &mockHabitService{
		habits: []model.Habit{{ID: 1, Name: "早起き", ExpPerDone: 100}},
		addFn: func(context.Context, string) error {
			return service.ErrHabitNameTooLong
		},
	}

	w := postForm(newTestHandler(svc), "/habits", "name=とても長い習慣名")

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `name="name" value="とても長い習慣名"`) {
		t.Errorf("body does not keep the submitted name in the add form")
	}
}

func TestPostHabits_Returns500WhenServiceFails(t *testing.T) {
	svc := &mockHabitService{
		addFn: func(context.Context, string) error { return errors.New("db down") },
	}

	w := postForm(newTestHandler(svc), "/habits", "name=読書")

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", w.Code)
	}
}

func TestPostHabitDelete_DeletesHabitAndRedirectsToSettings(t *testing.T) {
	var deletedID int64
	svc := &mockHabitService{
		deleteFn: func(_ context.Context, id int64) error {
			deletedID = id
			return nil
		},
	}

	w := postForm(newTestHandler(svc), "/habits/2/delete", "")

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Code)
	}
	if location := w.Header().Get("Location"); location != "/settings?notice=deleted" {
		t.Fatalf("Location = %q, want /settings?notice=deleted", location)
	}
	if deletedID != 2 {
		t.Fatalf("Delete called with id %d, want 2", deletedID)
	}
}

func TestPostHabitDelete_RedirectsWithErrorWhenHabitIsAlreadyDeleted(t *testing.T) {
	svc := &mockHabitService{
		deleteFn: func(context.Context, int64) error {
			return fmt.Errorf("soft delete habit: %w", service.ErrHabitNotFound)
		},
	}

	w := postForm(newTestHandler(svc), "/habits/2/delete", "")

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Code)
	}
	if location := w.Header().Get("Location"); location != "/settings?error=habit-deleted" {
		t.Fatalf("Location = %q, want /settings?error=habit-deleted", location)
	}
}

func TestSettingsActions_RedirectWithErrorWhenOtherHabitsChangedMeanwhile(t *testing.T) {
	changed := fmt.Errorf("habit 3: %w", service.ErrHabitsChanged)
	tests := []struct {
		name string
		svc  *mockHabitService
		path string
		form string
	}{
		{"削除", &mockHabitService{deleteFn: func(context.Context, int64) error { return changed }}, "/habits/2/delete", ""},
		{"追加", &mockHabitService{addFn: func(context.Context, string) error { return changed }}, "/habits", "name=読書"},
		{"均等に分配", &mockHabitService{distributeFn: func(context.Context) error { return changed }}, "/settings/distribute", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := postForm(newTestHandler(tt.svc), tt.path, tt.form)

			if w.Code != http.StatusSeeOther {
				t.Fatalf("expected status 303, got %d", w.Code)
			}
			if location := w.Header().Get("Location"); location != "/settings?error=habits-changed" {
				t.Fatalf("Location = %q, want /settings?error=habits-changed", location)
			}
		})
	}
}

func TestPostHabitDelete_ErrorStatus(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		err        error
		wantStatus int
	}{
		{"数値でない id は400", "/habits/abc/delete", nil, http.StatusBadRequest},
		{"その他のエラーは500", "/habits/1/delete", errors.New("db down"), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mockHabitService{
				deleteFn: func(context.Context, int64) error { return tt.err },
			}

			w := postForm(newTestHandler(svc), tt.path, "")

			if w.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
		})
	}
}

func TestPostSettings_DoesNotSaveWhenHabitsChangedSinceThePageWasOpened(t *testing.T) {
	tests := []struct {
		name    string
		current []model.Habit
		form    string
	}{
		{
			name:    "ほかの画面で削除された",
			current: threeSettingsHabits()[:2],
			form:    "name_1=早起き&exp_1=33&name_2=英語学習&exp_2=33&name_3=運動&exp_3=34",
		},
		{
			name:    "ほかの画面で追加された",
			current: append(threeSettingsHabits(), model.Habit{ID: 4, Name: "読書", ExpPerDone: 25}),
			form:    "name_1=早起き&exp_1=33&name_2=英語学習&exp_2=33&name_3=運動&exp_3=34",
		},
		{
			name:    "ほかの画面で最後の1件が削除された",
			current: []model.Habit{},
			form:    "name_1=早起き&exp_1=100",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			svc := &mockHabitService{
				habits: tt.current,
				settingsFn: func(context.Context, []model.Habit) error {
					called = true
					return nil
				},
			}

			w := postForm(newTestHandler(svc), "/settings", tt.form)

			if w.Code != http.StatusSeeOther {
				t.Fatalf("expected status 303, got %d", w.Code)
			}
			if location := w.Header().Get("Location"); location != "/settings?error=habits-changed" {
				t.Fatalf("Location = %q, want /settings?error=habits-changed", location)
			}
			if called {
				t.Fatal("UpdateSettings should not be called for a stale form")
			}
		})
	}
}

func TestPostSettings_SavesWhenThereAreNoHabits(t *testing.T) {
	called := false
	svc := &mockHabitService{
		habits: []model.Habit{},
		settingsFn: func(context.Context, []model.Habit) error {
			called = true
			return nil
		},
	}

	w := postForm(newTestHandler(svc), "/settings", "")

	if location := w.Header().Get("Location"); w.Code != http.StatusSeeOther || location != "/settings?notice=saved" {
		t.Fatalf("got status %d and Location %q, want 303 to /settings?notice=saved", w.Code, location)
	}
	if !called {
		t.Fatal("expected UpdateSettings to be called")
	}
}

func TestPostSettings_UpdatesNamesAndExp(t *testing.T) {
	var got []model.Habit
	svc := &mockHabitService{
		habits: threeSettingsHabits(),
		settingsFn: func(_ context.Context, habits []model.Habit) error {
			got = habits
			return nil
		},
	}

	w := postForm(newTestHandler(svc), "/settings",
		"name_1=朝活&exp_1=50&name_2=英語学習&exp_2=25&name_3=筋トレ&exp_3=25")

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Code)
	}
	if location := w.Header().Get("Location"); location != "/settings?notice=saved" {
		t.Fatalf("Location = %q, want /settings?notice=saved", location)
	}
	want := []model.Habit{
		{ID: 1, Name: "朝活", ExpPerDone: 50},
		{ID: 2, Name: "英語学習", ExpPerDone: 25},
		{ID: 3, Name: "筋トレ", ExpPerDone: 25},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("UpdateSettings called with %+v, want %+v", got, want)
	}
}

func TestPostSettings_KeepsSubmittedValuesOnValidationError(t *testing.T) {
	svc := &mockHabitService{
		habits: threeSettingsHabits(),
		settingsFn: func(context.Context, []model.Habit) error {
			return &service.SettingsError{Names: map[int64]error{2: service.ErrHabitNameDuplicate}}
		},
	}

	w := postForm(newTestHandler(svc), "/settings",
		"name_1=英語学習&exp_1=40&name_2=英語学習&exp_2=30&name_3=運動&exp_3=30")

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "同じ名前の習慣がすでにあります") {
		t.Errorf("body does not contain the duplicate-name error message")
	}
	if !strings.Contains(body, `name="name_1" value="英語学習"`) {
		t.Errorf("name input of habit 1 does not keep the submitted name")
	}
	if !strings.Contains(body, `value="40"`) {
		t.Errorf("body does not keep the submitted exp value")
	}
}

func TestPostSettingsDistribute_DistributesAndRedirectsToSettings(t *testing.T) {
	called := false
	svc := &mockHabitService{
		distributeFn: func(context.Context) error {
			called = true
			return nil
		},
	}

	w := postForm(newTestHandler(svc), "/settings/distribute", "")

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Code)
	}
	if location := w.Header().Get("Location"); location != "/settings?notice=distributed" {
		t.Fatalf("Location = %q, want /settings?notice=distributed", location)
	}
	if !called {
		t.Fatal("expected Distribute to be called")
	}
}

func TestPostSettingsDistribute_Returns500WhenServiceFails(t *testing.T) {
	svc := &mockHabitService{
		distributeFn: func(context.Context) error { return errors.New("db down") },
	}

	w := postForm(newTestHandler(svc), "/settings/distribute", "")

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", w.Code)
	}
}

// getSettingsBody renders GET /settings with the given habits and returns the body.
// getBody sends a GET request for path to h, requires 200 and returns the body.
func getBody(t *testing.T, h http.Handler, path string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s: expected status 200, got %d", path, w.Code)
	}
	return w.Body.String()
}

// getSettingsBody returns the settings page rendered for habits.
func getSettingsBody(t *testing.T, habits []model.Habit) string {
	t.Helper()
	return getBody(t, newTestHandler(&mockHabitService{habits: habits}), "/settings")
}

func TestGetSettings_RowsHaveNameInputAndDeleteButton(t *testing.T) {
	body := getSettingsBody(t, []model.Habit{
		{ID: 1, Name: "早起き", ExpPerDone: 50},
		{ID: 4, Name: "読書", ExpPerDone: 50},
	})

	for _, want := range []string{
		`name="name_1" value="早起き"`,
		`name="name_4" value="読書"`,
		`action="/habits/1/delete"`,
		`action="/habits/4/delete"`,
		`form="delete-1"`,
		`form="delete-4"`,
		"を削除しますか",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %q", want)
		}
	}
}

func TestGetSettings_HasDistributeButtonAndAddForm(t *testing.T) {
	body := getSettingsBody(t, []model.Habit{{ID: 1, Name: "早起き", ExpPerDone: 100}})

	for _, want := range []string{
		`action="/settings/distribute"`,
		`form="distribute"`,
		"均等に分配",
		`action="/habits"`,
		`name="name"`,
		"追加",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %q", want)
		}
	}
}

func TestGetSettings_FormsLeaveValidationToTheServer(t *testing.T) {
	body := getSettingsBody(t, threeSettingsHabits())

	// Browser validation would show its own tooltip instead of the error
	// under the input, so both forms turn it off.
	for _, want := range []string{
		`<form method="post" action="/settings" novalidate>`,
		`<form class="add-form" method="post" action="/habits" novalidate>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %q", want)
		}
	}
}

func TestGetSettings_SaveAndAddButtonsUseAccentColor(t *testing.T) {
	body := getSettingsBody(t, threeSettingsHabits())

	for _, want := range []string{
		`<button class="primary-btn" type="submit">保存</button>`,
		`<button class="primary-btn" type="submit">追加</button>`,
		`<button class="plain-btn" type="submit" form="distribute">均等に分配</button>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %q", want)
		}
	}
}

func TestGetSettings_ShowsEmptyStateWhenThereAreNoHabits(t *testing.T) {
	body := getSettingsBody(t, []model.Habit{})

	if !strings.Contains(body, "習慣がありません") {
		t.Error("body does not contain the empty-state message")
	}
	for _, unwanted := range []string{"合計: ", ">保存</button>", ">均等に分配</button>"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("body contains %q, want it hidden when there are no habits", unwanted)
		}
	}
	if !strings.Contains(body, `aria-label="追加する習慣名"`) {
		t.Error("body does not contain the add form")
	}
}

func TestGetSettings_ShowsMessageAtTheTop(t *testing.T) {
	tests := []struct {
		query   string
		wantMsg string
	}{
		{"?notice=added", "追加しました"},
		{"?notice=deleted", "削除しました"},
		{"?notice=saved", "保存しました"},
		{"?notice=distributed", "均等に分配しました"},
		{"?error=habit-deleted", "この習慣はすでに削除されています"},
		{"?error=habits-changed", "ほかの画面で習慣が追加・削除されたため、操作できませんでした。最新の内容でやり直してください"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			h := newTestHandler(&mockHabitService{habits: threeSettingsHabits()})

			body := getBody(t, h, "/settings"+tt.query)

			assertInOrder(t, body, "<main>", tt.wantMsg, "習慣と基本経験値")
		})
	}
}

func TestGetSettings_IgnoresUnknownMessageKeys(t *testing.T) {
	h := newTestHandler(&mockHabitService{habits: threeSettingsHabits()})

	body := getBody(t, h, "/settings?notice=<script>&error=<script>")

	for _, unwanted := range []string{`class="notice"`, `class="error"`} {
		if strings.Contains(body, unwanted) {
			t.Errorf("body contains %q for an unknown key", unwanted)
		}
	}
}

func TestGetSettings_ShowsHabitExpPerDone(t *testing.T) {
	body := getSettingsBody(t, threeSettingsHabits())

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
	h := newTestHandler(&mockHabitService{err: errors.New("db down")})

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", w.Code)
	}
}

func TestPostSettings_RedirectsWithErrorWhenHabitsChangeDuringSave(t *testing.T) {
	svc := &mockHabitService{
		habits: threeSettingsHabits(),
		settingsFn: func(context.Context, []model.Habit) error {
			return fmt.Errorf("update settings: %w", service.ErrHabitsChanged)
		},
	}

	w := postForm(newTestHandler(svc), "/settings", "exp_1=50&exp_2=30&exp_3=20")

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Code)
	}
	if location := w.Header().Get("Location"); location != "/settings?error=habits-changed" {
		t.Fatalf("Location = %q, want /settings?error=habits-changed", location)
	}
}

func TestPostSettings_Returns500WhenServiceFails(t *testing.T) {
	svc := &mockHabitService{
		habits: threeSettingsHabits(),
		settingsFn: func(context.Context, []model.Habit) error {
			return errors.New("db down")
		},
	}

	w := postForm(newTestHandler(svc), "/settings", "exp_1=50&exp_2=30&exp_3=20")

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", w.Code)
	}
}

// threeSettingsHabits returns the three initial habits with evenly
// distributed exp_per_done.
func threeSettingsHabits() []model.Habit {
	return []model.Habit{
		{ID: 1, Name: "早起き", ExpPerDone: 33},
		{ID: 2, Name: "英語学習", ExpPerDone: 33},
		{ID: 3, Name: "運動", ExpPerDone: 34},
	}
}

// assertInOrder fails unless each of parts appears in body after the previous
// one, e.g. an error message between the input it belongs to and the next one.
func assertInOrder(t *testing.T, body string, parts ...string) {
	t.Helper()
	rest := body
	for _, part := range parts {
		i := strings.Index(rest, part)
		if i < 0 {
			t.Fatalf("%q not found after the previous parts of %q", part, parts)
		}
		rest = rest[i+len(part):]
	}
}

func TestPostSettings_ShowsErrorsUnderTheirInputs(t *testing.T) {
	svc := &mockHabitService{
		habits: threeSettingsHabits(),
		settingsFn: func(context.Context, []model.Habit) error {
			return fmt.Errorf("update settings: %w", &service.SettingsError{
				Names: map[int64]error{1: service.ErrHabitNameEmpty, 2: service.ErrHabitNameTooLong, 3: service.ErrHabitNameDuplicate},
				Exps:  map[int64]error{2: service.ErrExpValueInvalid},
				Total: service.ErrExpSumInvalid,
			})
		},
	}

	w := postForm(newTestHandler(svc), "/settings",
		"name_1=&exp_1=33&name_2=とても長い名前&exp_2=0&name_3=とても長い名前&exp_3=34")

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	assertInOrder(t, w.Body.String(),
		`name="name_1"`, "習慣名を入力してください", `name="exp_1"`,
		`name="name_2"`, "習慣名は30文字以内にしてください", `name="exp_2"`, "1以上の整数を入力してください", `form="delete-2"`,
		`name="name_3"`, "同じ名前の習慣がすでにあります", `name="exp_3"`,
		"合計: ", "基本経験値の合計は100にしてください", ">保存</button>",
	)
}

func TestPostSettings_DeleteConfirmationUsesSavedNameAfterValidationError(t *testing.T) {
	svc := &mockHabitService{
		habits: threeSettingsHabits(),
		settingsFn: func(context.Context, []model.Habit) error {
			return &service.SettingsError{Names: map[int64]error{1: service.ErrHabitNameDuplicate}}
		},
	}

	w := postForm(newTestHandler(svc), "/settings", "name_1=運動&exp_1=33&name_2=英語学習&exp_2=33&name_3=運動&exp_3=34")

	body := w.Body.String()
	// The name input keeps the draft, but the delete button of habit 1
	// still deletes 早起き, so its confirmation must say so.
	assertInOrder(t, body, `name="name_1" value="運動"`, `form="delete-1"`, "「早起き」を削除しますか？")
	if strings.Count(body, "「運動」を削除しますか？") != 1 {
		t.Errorf("count of 「運動」を削除しますか？ = %d, want 1 (habit 3 only)", strings.Count(body, "「運動」を削除しますか？"))
	}
}

func TestSettings_ErrorMessagesAreLinkedToTheirInputs(t *testing.T) {
	t.Run("保存のエラー", func(t *testing.T) {
		svc := &mockHabitService{
			habits: threeSettingsHabits(),
			settingsFn: func(context.Context, []model.Habit) error {
				return &service.SettingsError{
					Names: map[int64]error{1: service.ErrHabitNameEmpty},
					Exps:  map[int64]error{2: service.ErrExpValueInvalid},
				}
			},
		}

		w := postForm(newTestHandler(svc), "/settings", "name_1=&exp_1=33&name_2=英語学習&exp_2=0&name_3=運動&exp_3=34")

		body := w.Body.String()
		assertInOrder(t, body, `name="name_1"`, `aria-describedby="name-error-1"`, `id="name-error-1"`)
		assertInOrder(t, body, `name="exp_2"`, `aria-describedby="exp-error-2"`, `id="exp-error-2"`)
		if got := strings.Count(body, "aria-describedby"); got != 2 {
			t.Errorf("count of aria-describedby = %d, want 2 (only the inputs with errors)", got)
		}
	})

	t.Run("追加のエラー", func(t *testing.T) {
		svc := &mockHabitService{
			habits: threeSettingsHabits(),
			addFn:  func(context.Context, string) error { return service.ErrHabitNameEmpty },
		}

		w := postForm(newTestHandler(svc), "/habits", "name=")

		assertInOrder(t, w.Body.String(), `aria-label="追加する習慣名"`, `aria-describedby="add-error"`, `id="add-error"`)
	})

	t.Run("エラーがないとき", func(t *testing.T) {
		if body := getSettingsBody(t, threeSettingsHabits()); strings.Contains(body, "aria-describedby") {
			t.Error("body contains aria-describedby without any error")
		}
	})
}

func TestPostSettings_TreatsNonNumericExpAsInvalid(t *testing.T) {
	var got []model.Habit
	svc := &mockHabitService{
		habits: threeSettingsHabits(),
		settingsFn: func(_ context.Context, habits []model.Habit) error {
			got = habits
			return &service.SettingsError{Exps: map[int64]error{1: service.ErrExpValueInvalid, 2: service.ErrExpValueInvalid}}
		},
	}

	w := postForm(newTestHandler(svc), "/settings",
		"name_1=早起き&exp_1=&name_2=英語学習&exp_2=abc&name_3=運動&exp_3=34")

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if len(got) != 3 || got[0].ExpPerDone != 0 || got[1].ExpPerDone != 0 || got[2].ExpPerDone != 34 {
		t.Fatalf("UpdateSettings called with %+v, want exp 0 for the empty and non-numeric values", got)
	}
	body := w.Body.String()
	assertInOrder(t, body, `name="exp_1"`, "1以上の整数を入力してください", `name="exp_2"`, "1以上の整数を入力してください")
	// The submitted text is kept as typed, not replaced with 0.
	for _, want := range []string{`name="exp_1" value=""`, `name="exp_2" value="abc"`, `name="exp_3" value="34"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %q", want)
		}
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
	if !strings.Contains(body, `class="habit-name done">早起き`) {
		t.Errorf("done habit should be grayed out: %s", body)
	}
	if !strings.Contains(body, `class="done-label">達成済み`) {
		t.Errorf("done habit should be labeled 達成済み: %s", body)
	}
	if strings.Contains(body, "取り消す") || strings.Contains(body, "/habits/1/") {
		t.Errorf("done habit should not offer any action: %s", body)
	}
	if !strings.Contains(body, `action="/habits/2/done"`) {
		t.Errorf("body does not contain done form for undone habit 2: %s", body)
	}
	if got := strings.Count(body, "達成する"); got != 1 {
		t.Errorf("body should contain exactly one 達成する button, got %d", got)
	}
}

func TestPostHabitDoneAndUndone_RedirectWithErrorWhenHabitIsDeleted(t *testing.T) {
	notFound := func(context.Context, int64) error {
		return fmt.Errorf("create daily record: %w", service.ErrHabitNotFound)
	}
	h := handler.New(handler.Deps{
		DoneService: habitDoneServiceStub{markDoneFn: notFound, markUndoneFn: notFound},
	})

	for _, path := range []string{"/habits/2/done", "/habits/2/undone"} {
		t.Run(path, func(t *testing.T) {
			w := postForm(h, path, "")

			if w.Code != http.StatusSeeOther {
				t.Fatalf("expected status 303, got %d", w.Code)
			}
			if location := w.Header().Get("Location"); location != "/?error=habit-deleted" {
				t.Fatalf("Location = %q, want /?error=habit-deleted", location)
			}
		})
	}
}

func TestGetDashboard_ShowsErrorAboveHabitList(t *testing.T) {
	tests := []struct {
		query   string
		wantMsg string
	}{
		{"?error=habit-deleted", "この習慣は削除されたため、達成・取り消しできません"},
		{"?error=<script>", ""},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			h := newTestHandler(&mockHabitService{habits: []model.Habit{{ID: 1, Name: "早起き"}}})

			body := getBody(t, h, "/"+tt.query)

			if tt.wantMsg == "" {
				if strings.Contains(body, `class="error"`) {
					t.Error("body shows an error message, want none")
				}
				return
			}
			assertInOrder(t, body, "<main>", tt.wantMsg, `class="habit-list"`)
		})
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
	buildHistoryFn func(ctx context.Context, month string) (*model.HistoryData, error)
}

func (s historyServiceStub) BuildHistory(ctx context.Context, month string) (*model.HistoryData, error) {
	if s.buildHistoryFn != nil {
		return s.buildHistoryFn(ctx, month)
	}
	return &model.HistoryData{SelectedMonth: "2026-04"}, nil
}

func TestGetHistory_RendersHistoryPage(t *testing.T) {
	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	historyTmpl := template.Must(template.New("history").Parse(
		`<h1>履歴</h1>{{range .Rows}}<tr><td>{{.Date}}</td></tr>{{end}}`,
	))
	svc := &mockHabitService{}
	historySvc := historyServiceStub{
		buildHistoryFn: func(ctx context.Context, month string) (*model.HistoryData, error) {
			return &model.HistoryData{
				Habits: []model.Habit{{ID: 1, Name: "早起き"}},
				Rows: []model.HistoryRow{
					{Date: "2026-04-12", DoneByHabit: map[int64]bool{1: true}},
					{Date: "2026-04-11", DoneByHabit: map[int64]bool{}},
				},
				SelectedMonth: "2026-04",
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
		buildHistoryFn: func(ctx context.Context, month string) (*model.HistoryData, error) {
			return &model.HistoryData{
				Habits: []model.Habit{
					{ID: 1, Name: "早起き"},
					{ID: 2, Name: "英語学習"},
				},
				Rows: []model.HistoryRow{
					{Date: "2026-04-12", DoneByHabit: map[int64]bool{1: true}},
					{Date: "2026-04-11", DoneByHabit: map[int64]bool{1: true, 2: true}},
				},
				SelectedMonth: "2026-04",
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
	// ダッシュボードへの戻りリンク
	if !strings.Contains(body, "href=\"/\"") {
		t.Errorf("body does not contain link to dashboard")
	}
}

func TestGetHistory_ShowsEmptyStateWhenThereAreNoHabits(t *testing.T) {
	historySvc := historyServiceStub{
		buildHistoryFn: func(context.Context, string) (*model.HistoryData, error) {
			return &model.HistoryData{
				Habits:        []model.Habit{},
				Rows:          []model.HistoryRow{{Date: "2026-04-11"}},
				SelectedMonth: "2026-04",
			}, nil
		},
	}
	h := handler.New(handler.Deps{
		HistoryTmpl:    template.Must(template.ParseFS(templates.FS, "history.html")),
		HistoryService: historySvc,
	})

	req := httptest.NewRequest(http.MethodGet, "/history", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "習慣がありません") {
		t.Error("body does not contain the empty-state message")
	}
	if strings.Contains(body, "<table") {
		t.Error("body shows the history table, want the empty-state message instead")
	}
}

func TestGetDashboard_ShowsEmptyStateWhenThereAreNoHabits(t *testing.T) {
	body := getBody(t, newTestHandler(&mockHabitService{habits: []model.Habit{}}), "/")

	if !strings.Contains(body, "習慣がありません") {
		t.Error("body does not contain the empty-state message")
	}
}

func TestGetHistory_ShowsBlankCellBeforeHabitWasAdded(t *testing.T) {
	historySvc := historyServiceStub{
		buildHistoryFn: func(ctx context.Context, month string) (*model.HistoryData, error) {
			return &model.HistoryData{
				Habits: []model.Habit{
					{ID: 1, Name: "早起き"},
					{ID: 2, Name: "読書"},
				},
				Rows: []model.HistoryRow{
					{Date: "2026-04-11", BeforeAdded: map[int64]bool{2: true}},
				},
				SelectedMonth: "2026-04",
			}, nil
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:           template.Must(template.ParseFS(templates.FS, "index.html")),
		HistoryTmpl:    template.Must(template.ParseFS(templates.FS, "history.html")),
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
	// 早起きは未達成（-）、読書は追加前なので空欄。列の順に並ぶ
	assertInOrder(t, body, "2026-04-11</a></td>", "<td>-</td>", "<td></td>", "</tr>")
	if got := strings.Count(body, "<td>-</td>"); got != 1 {
		t.Errorf("count of <td>-</td> = %d, want 1", got)
	}
	if got := strings.Count(body, "<td></td>"); got != 1 {
		t.Errorf("count of <td></td> = %d, want 1", got)
	}
}

func TestGetHistory_DateLinksToDayPage(t *testing.T) {
	historyTmpl := template.Must(template.ParseFS(templates.FS, "history.html"))
	historySvc := historyServiceStub{
		buildHistoryFn: func(ctx context.Context, month string) (*model.HistoryData, error) {
			return &model.HistoryData{
				Habits: []model.Habit{{ID: 1, Name: "早起き"}},
				Rows: []model.HistoryRow{
					{Date: "2026-04-12", DoneByHabit: map[int64]bool{}},
					{Date: "2026-04-11", DoneByHabit: map[int64]bool{1: true}},
				},
				SelectedMonth: "2026-04",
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

func TestGetHistory_LinksToEachMonthInOrder(t *testing.T) {
	h := handler.New(handler.Deps{
		HistoryTmpl: template.Must(template.ParseFS(templates.FS, "history.html")),
		HistoryService: historyServiceStub{
			buildHistoryFn: func(context.Context, string) (*model.HistoryData, error) {
				return &model.HistoryData{
					Months:        []string{"2026-02", "2026-03", "2026-04"},
					SelectedMonth: "2026-03",
				}, nil
			},
		},
	})

	body := getBody(t, h, "/history?month=2026-03")
	assertInOrder(t, body,
		`<a href="/history?month=2026-02">2026-02</a>`,
		`<a href="/history?month=2026-03" class="active">2026-03</a>`,
		`<a href="/history?month=2026-04">2026-04</a>`,
	)
	if strings.Contains(body, "直近7日") {
		t.Error("body still offers 直近7日")
	}
}

func TestGetHistory_PassesMonthToService(t *testing.T) {
	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	historyTmpl := template.Must(template.New("history").Parse(
		`month={{.SelectedMonth}}`,
	))
	var gotMonth string
	historySvc := historyServiceStub{
		buildHistoryFn: func(ctx context.Context, month string) (*model.HistoryData, error) {
			gotMonth = month
			return &model.HistoryData{SelectedMonth: month}, nil
		},
	}
	h := handler.New(handler.Deps{
		Tmpl:           indexTmpl,
		HistoryTmpl:    historyTmpl,
		DoneService:    habitDoneServiceStub{},
		ExpService:     expServiceStub{},
		HistoryService: historySvc,
	})

	req := httptest.NewRequest(http.MethodGet, "/history?month=2026-02", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if gotMonth != "2026-02" {
		t.Errorf("service received month = %q, want %q", gotMonth, "2026-02")
	}
	if !strings.Contains(w.Body.String(), "month=2026-02") {
		t.Errorf("body does not contain 'month=2026-02': %s", w.Body.String())
	}
}

func TestGetHistory_Returns500WhenServiceFails(t *testing.T) {
	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	historyTmpl := template.Must(template.New("history").Parse(`ok`))
	historySvc := historyServiceStub{
		buildHistoryFn: func(ctx context.Context, month string) (*model.HistoryData, error) {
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
	return newDayHandlerWithHabits([]model.Habit{
		{ID: 1, Name: "早起き"},
		{ID: 2, Name: "英語学習"},
	}, doneSvc)
}

// newDayHandlerWithHabits は、FindAll が habits を返す過去日画面の handler を組み立てる。
func newDayHandlerWithHabits(habits []model.Habit, doneSvc habitDoneServiceStub) http.Handler {
	return handler.New(handler.Deps{
		DayTmpl:      template.Must(template.ParseFS(templates.FS, "day.html")),
		NotFoundTmpl: template.Must(template.ParseFS(templates.FS, "notfound.html")),
		Service:      &mockHabitService{habits: habits},
		DoneService:  doneSvc,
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
	for _, want := range []string{"過去の記録", "2026年03月20日(金)", `href="/history?month=2026-03"`, "早起き", "英語学習"} {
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

func TestPostDayHabitDone_RedirectsWithErrorWhenHabitIsDeleted(t *testing.T) {
	h := newDayHandler(habitDoneServiceStub{
		markDoneOnFn: func(context.Context, int64, time.Time) error {
			return fmt.Errorf("create daily record: %w", service.ErrHabitNotFound)
		},
	})

	w := postForm(h, "/days/2026-03-20/habits/1/done", "")

	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Code)
	}
	if location := w.Header().Get("Location"); location != "/days/2026-03-20?error=habit-deleted" {
		t.Fatalf("Location = %q, want /days/2026-03-20?error=habit-deleted", location)
	}
}

func TestGetDay_ShowsErrorAboveHabitList(t *testing.T) {
	h := newDayHandler(habitDoneServiceStub{})

	body := getBody(t, h, "/days/2026-03-20?error=habit-deleted")

	assertInOrder(t, body, "<main>", "この習慣は削除されたため、達成できません", "早起き")
}

func TestGetDay_ShowsEmptyStateWhenThereAreNoHabits(t *testing.T) {
	h := newDayHandlerWithHabits([]model.Habit{}, habitDoneServiceStub{})

	body := getBody(t, h, "/days/2026-03-20")

	if !strings.Contains(body, "習慣がありません") {
		t.Error("body does not contain the empty-state message")
	}
	if strings.Contains(body, `class="habit-list"`) {
		t.Error("body shows the habit list, want the empty-state message instead")
	}
}

func TestGetDay_HidesHabitsAddedAfterTheDay(t *testing.T) {
	h := newDayHandlerWithHabits([]model.Habit{
		{ID: 1, Name: "早起き", CreatedAt: time.Date(2026, 3, 1, 0, 0, 0, 0, service.JST)},
		{ID: 2, Name: "読書", CreatedAt: time.Date(2026, 3, 21, 0, 0, 0, 0, service.JST)},
	}, habitDoneServiceStub{})

	body := getBody(t, h, "/days/2026-03-20")

	if !strings.Contains(body, "早起き") {
		t.Error("body does not contain the habit added before the day")
	}
	if strings.Contains(body, "読書") {
		t.Error("body contains the habit added after the day")
	}
}

func TestGetDay_ShowsEmptyStateWhenAllHabitsWereAddedLater(t *testing.T) {
	h := newDayHandlerWithHabits([]model.Habit{
		{ID: 1, Name: "早起き", CreatedAt: time.Date(2026, 4, 1, 0, 0, 0, 0, service.JST)},
	}, habitDoneServiceStub{})

	body := getBody(t, h, "/days/2026-03-20")

	if !strings.Contains(body, "習慣がありません") {
		t.Error("body does not contain the empty-state message")
	}
}

func TestGetDay_IgnoresUnknownErrorKey(t *testing.T) {
	h := newDayHandler(habitDoneServiceStub{})

	body := getBody(t, h, "/days/2026-03-20?error=unknown")

	if strings.Contains(body, `role="alert"`) {
		t.Error("body shows an error message for an unknown error key")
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
