package handler

import (
	"bytes"
	"context"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"habit-game/internal/model"
	"habit-game/internal/service"
)

type Handler struct {
	tmpl             *template.Template
	historyTmpl      *template.Template
	settingsTmpl     *template.Template
	service          service.HabitService
	habitDoneService HabitDoneService
	expService       ExpService
	historyService   HistoryService
}

type ExpService interface {
	Calculate(ctx context.Context) (*service.ExpResult, error)
}

type HistoryService interface {
	BuildHistory(ctx context.Context, rangeType string) (*model.HistoryData, error)
}

type HabitDoneService interface {
	MarkDone(ctx context.Context, habitID int64) error
	MarkUndone(ctx context.Context, habitID int64) error
	DoneHabitIDs(ctx context.Context) (map[int64]bool, error)
	Streak(ctx context.Context, habitID int64) (int, error)
}

type Deps struct {
	Tmpl           *template.Template
	HistoryTmpl    *template.Template
	SettingsTmpl   *template.Template
	Service        service.HabitService
	DoneService    HabitDoneService
	ExpService     ExpService
	HistoryService HistoryService
}

var weekdays = [7]string{"日", "月", "火", "水", "木", "金", "土"}

func formatDate(t time.Time) string {
	t = t.In(service.JST)
	return t.Format("2006年01月02日") + "(" + weekdays[t.Weekday()] + ")"
}

func New(d Deps) http.Handler {
	h := &Handler{
		tmpl:             d.Tmpl,
		historyTmpl:      d.HistoryTmpl,
		settingsTmpl:     d.SettingsTmpl,
		service:          d.Service,
		habitDoneService: d.DoneService,
		expService:       d.ExpService,
		historyService:   d.HistoryService,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", h.handleDashboard)
	mux.HandleFunc("GET /history", h.handleHistory)
	mux.HandleFunc("GET /settings", h.handleSettings)
	mux.HandleFunc("POST /settings", h.handleUpdateSettings)
	mux.HandleFunc("POST /settings/distribute", h.handleDistribute)
	mux.HandleFunc("POST /habits", h.handleAddHabit)
	mux.HandleFunc("POST /habits/{id}/delete", h.handleDeleteHabit)
	mux.HandleFunc("POST /habits/{id}/done", h.handleHabitDone)
	mux.HandleFunc("POST /habits/{id}/undone", h.handleHabitUndone)
	return mux
}

// settingsNotices maps the notice query parameter that a successful settings
// action redirects with to the message shown at the top of the settings page.
var settingsNotices = map[string]string{
	"added":       "追加しました",
	"deleted":     "削除しました",
	"saved":       "保存しました",
	"distributed": "均等に分配しました",
}

// settingsErrors maps the error query parameter of /settings to the message
// shown at the top, for errors that belong to no input.
var settingsErrors = map[string]string{
	"habit-deleted":  "この習慣はすでに削除されています",
	"habits-changed": "ほかの画面で習慣が追加・削除されたため、保存できませんでした。最新の内容で入力し直してください",
}

func (h *Handler) handleSettings(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	h.renderCurrentSettings(w, r, model.SettingsData{
		Notice: settingsNotices[query.Get("notice")],
		Error:  settingsErrors[query.Get("error")],
	})
}

func (h *Handler) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form data", http.StatusBadRequest)
		return
	}

	habits, err := h.service.FindAll(r.Context())
	if err != nil {
		log.Printf("find habits error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	// A form opened before a habit was added or deleted elsewhere has rows for
	// a different set of habits; saving it would drop or blank some of them.
	if !formMatchesHabits(r.PostForm, habits) {
		http.Redirect(w, r, "/settings?error=habits-changed", http.StatusSeeOther)
		return
	}

	submitted := make([]model.Habit, len(habits))
	expInputs := make(map[int64]string, len(habits))
	for i, hab := range habits {
		id := strconv.FormatInt(hab.ID, 10)
		expInputs[hab.ID] = r.FormValue("exp_" + id)
		// An empty or non-numeric value becomes 0, which the service rejects
		// as an invalid exp_per_done for that habit.
		exp, _ := strconv.Atoi(expInputs[hab.ID])
		submitted[i] = model.Habit{ID: hab.ID, Name: r.FormValue("name_" + id), ExpPerDone: exp}
	}

	if err := h.service.UpdateSettings(r.Context(), submitted); err != nil {
		var invalid *service.SettingsError
		if errors.As(err, &invalid) {
			h.render(w, h.settingsTmpl, model.SettingsData{
				Habits:     submitted,
				ExpInputs:  expInputs,
				NameErrors: errorMessages(invalid.Names),
				ExpErrors:  errorMessages(invalid.Exps),
				TotalError: settingsErrorMessage(invalid.Total),
			})
			return
		}
		log.Printf("update settings error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/settings?notice=saved", http.StatusSeeOther)
}

func (h *Handler) handleDistribute(w http.ResponseWriter, r *http.Request) {
	if err := h.service.Distribute(r.Context()); err != nil {
		log.Printf("distribute exp error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/settings?notice=distributed", http.StatusSeeOther)
}

func (h *Handler) handleAddHabit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form data", http.StatusBadRequest)
		return
	}

	name := r.FormValue("name")
	if err := h.service.Add(r.Context(), name); err != nil {
		if errMsg := settingsErrorMessage(err); errMsg != "" {
			h.renderCurrentSettings(w, r, model.SettingsData{AddError: errMsg, NewHabitName: name})
			return
		}
		log.Printf("add habit error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/settings?notice=added", http.StatusSeeOther)
}

func (h *Handler) handleDeleteHabit(w http.ResponseWriter, r *http.Request) {
	habitID, ok := parseHabitID(w, r)
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), habitID); err != nil {
		if errors.Is(err, service.ErrHabitNotFound) {
			http.Redirect(w, r, "/settings?error=habit-deleted", http.StatusSeeOther)
			return
		}
		log.Printf("delete habit error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/settings?notice=deleted", http.StatusSeeOther)
}

// settingsErrorMessage returns the message shown on the settings page for a
// validation error from the habit service, or "" for nil or any other error.
func settingsErrorMessage(err error) string {
	switch {
	case errors.Is(err, service.ErrExpSumInvalid):
		return "基本経験値の合計は100にしてください"
	case errors.Is(err, service.ErrExpValueInvalid):
		return "1以上の整数を入力してください"
	case errors.Is(err, service.ErrHabitNameEmpty):
		return "習慣名を入力してください"
	case errors.Is(err, service.ErrHabitNameTooLong):
		return "習慣名は30文字以内にしてください"
	case errors.Is(err, service.ErrHabitNameDuplicate):
		return "同じ名前の習慣がすでにあります"
	case errors.Is(err, service.ErrHabitLimitReached):
		return "習慣は100件までしか登録できません"
	}
	return ""
}

// formMatchesHabits reports whether the settings form has an exp_{id} field
// for exactly the given habits.
func formMatchesHabits(form url.Values, habits []model.Habit) bool {
	formIDs := make(map[string]bool)
	for key := range form {
		if id, ok := strings.CutPrefix(key, "exp_"); ok {
			formIDs[id] = true
		}
	}
	if len(formIDs) != len(habits) {
		return false
	}
	for _, h := range habits {
		if !formIDs[strconv.FormatInt(h.ID, 10)] {
			return false
		}
	}
	return true
}

// errorMessages converts validation errors keyed by habit id into the
// messages shown under each habit's input.
func errorMessages(errs map[int64]error) map[int64]string {
	msgs := make(map[int64]string, len(errs))
	for id, err := range errs {
		msgs[id] = settingsErrorMessage(err)
	}
	return msgs
}

// renderCurrentSettings renders the settings page with the current habits
// filled into data.
func (h *Handler) renderCurrentSettings(w http.ResponseWriter, r *http.Request, data model.SettingsData) {
	habits, err := h.service.FindAll(r.Context())
	if err != nil {
		log.Printf("find habits error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	data.Habits = habits
	h.render(w, h.settingsTmpl, data)
}

// render executes tmpl into a buffer first so that a template error results
// in a clean 500 response instead of a partially written page.
func (h *Handler) render(w http.ResponseWriter, tmpl *template.Template, data any) {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		log.Printf("template render error: %v", err)
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}
	buf.WriteTo(w)
}

// parseHabitID parses the {id} path value. On failure it writes a 400
// response and returns false.
func parseHabitID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	habitID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid habit id", http.StatusBadRequest)
		return 0, false
	}
	return habitID, true
}

func (h *Handler) handleDashboard(w http.ResponseWriter, r *http.Request) {
	habits, err := h.service.FindAll(r.Context())
	if err != nil {
		log.Printf("find habits error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	doneIDs, err := h.habitDoneService.DoneHabitIDs(r.Context())
	if err != nil {
		log.Printf("fetch done habits error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	expResult, err := h.expService.Calculate(r.Context())
	if err != nil {
		log.Printf("calculate exp error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	cards := make([]model.HabitCard, len(habits))
	for i, hab := range habits {
		streak, err := h.habitDoneService.Streak(r.Context(), hab.ID)
		if err != nil {
			log.Printf("calculate streak error: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		cards[i] = model.HabitCard{
			ID:     hab.ID,
			Name:   hab.Name,
			Done:   doneIDs[hab.ID],
			Streak: streak,
		}
	}

	data := model.DashboardData{
		Today:      formatDate(time.Now()),
		TotalLevel: expResult.Level,
		TotalExp:   expResult.TotalExp,
		Habits:     cards,
		Error:      dashboardErrors[r.URL.Query().Get("error")],
	}
	h.render(w, h.tmpl, data)
}

// dashboardErrors maps the error query parameter that done/undone redirect
// with to the message shown above the habit list.
var dashboardErrors = map[string]string{
	"habit-deleted": "この習慣は削除されたため、達成・取り消しできません",
}

// redirectAfterDoneChange redirects to the dashboard after done/undone. A
// habit deleted since the page was opened is reported on the dashboard
// instead of as an error page.
func redirectAfterDoneChange(w http.ResponseWriter, r *http.Request, err error, action string) {
	switch {
	case err == nil:
		http.Redirect(w, r, "/", http.StatusSeeOther)
	case errors.Is(err, service.ErrHabitNotFound):
		http.Redirect(w, r, "/?error=habit-deleted", http.StatusSeeOther)
	default:
		log.Printf("%s error: %v", action, err)
		http.Error(w, "failed to "+action, http.StatusInternalServerError)
	}
}

func (h *Handler) handleHistory(w http.ResponseWriter, r *http.Request) {
	rangeType := r.URL.Query().Get("range")

	data, err := h.historyService.BuildHistory(r.Context(), rangeType)
	if err != nil {
		log.Printf("build history error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	h.render(w, h.historyTmpl, data)
}

func (h *Handler) handleHabitDone(w http.ResponseWriter, r *http.Request) {
	habitID, ok := parseHabitID(w, r)
	if !ok {
		return
	}

	err := h.habitDoneService.MarkDone(r.Context(), habitID)
	redirectAfterDoneChange(w, r, err, "record habit completion")
}

func (h *Handler) handleHabitUndone(w http.ResponseWriter, r *http.Request) {
	habitID, ok := parseHabitID(w, r)
	if !ok {
		return
	}

	err := h.habitDoneService.MarkUndone(r.Context(), habitID)
	redirectAfterDoneChange(w, r, err, "cancel habit completion")
}
