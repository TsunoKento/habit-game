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
	tmpl               *template.Template
	historyTmpl        *template.Template
	settingsTmpl       *template.Template
	dayTmpl            *template.Template
	achievementsTmpl   *template.Template
	notFoundTmpl       *template.Template
	service            service.HabitService
	habitDoneService   HabitDoneService
	expService         ExpService
	historyService     HistoryService
	achievementService AchievementService
}

type ExpService interface {
	Calculate(ctx context.Context) (*service.ExpResult, error)
}

type HistoryService interface {
	BuildHistory(ctx context.Context, month string) (*model.HistoryData, error)
}

type HabitDoneService interface {
	MarkDone(ctx context.Context, habitID int64) error
	MarkDoneOn(ctx context.Context, habitID int64, date time.Time) error
	DoneHabitIDs(ctx context.Context) (map[int64]bool, error)
	DoneHabitIDsOn(ctx context.Context, date time.Time) (map[int64]bool, error)
	IsToday(date time.Time) bool
	Streak(ctx context.Context, habitID int64) (int, error)
}

type Deps struct {
	Tmpl               *template.Template
	HistoryTmpl        *template.Template
	SettingsTmpl       *template.Template
	DayTmpl            *template.Template
	AchievementsTmpl   *template.Template
	NotFoundTmpl       *template.Template
	Service            service.HabitService
	DoneService        HabitDoneService
	ExpService         ExpService
	HistoryService     HistoryService
	AchievementService AchievementService
}

var weekdays = [7]string{"日", "月", "火", "水", "木", "金", "土"}

func formatDate(t time.Time) string {
	t = t.In(service.JST)
	return t.Format("2006年01月02日") + "(" + weekdays[t.Weekday()] + ")"
}

func New(d Deps) http.Handler {
	h := &Handler{
		tmpl:               d.Tmpl,
		historyTmpl:        d.HistoryTmpl,
		settingsTmpl:       d.SettingsTmpl,
		dayTmpl:            d.DayTmpl,
		achievementsTmpl:   d.AchievementsTmpl,
		notFoundTmpl:       d.NotFoundTmpl,
		service:            d.Service,
		habitDoneService:   d.DoneService,
		expService:         d.ExpService,
		historyService:     d.HistoryService,
		achievementService: d.AchievementService,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.handleDashboard)
	mux.HandleFunc("GET /", h.notFound)
	mux.HandleFunc("GET /history", h.handleHistory)
	mux.HandleFunc("GET /days/{date}", h.handleDay)
	mux.HandleFunc("POST /days/{date}/habits/{id}/done", h.handleDayHabitDone)
	mux.HandleFunc("GET /settings", h.handleSettings)
	mux.HandleFunc("POST /settings", h.handleUpdateSettings)
	mux.HandleFunc("POST /settings/distribute", h.handleDistribute)
	mux.HandleFunc("GET /achievements", h.handleAchievements)
	mux.HandleFunc("POST /achievements", h.handleAddAchievement)
	mux.HandleFunc("POST /achievements/{id}/reward", h.handleUpdateReward)
	mux.HandleFunc("POST /achievements/{id}/delete", h.handleDeleteAchievement)
	mux.HandleFunc("POST /habits", h.handleAddHabit)
	mux.HandleFunc("POST /habits/{id}/delete", h.handleDeleteHabit)
	mux.HandleFunc("POST /habits/{id}/done", h.handleHabitDone)
	return http.NewCrossOriginProtection().Handler(mux)
}

// notices maps the notice query parameter that a successful action on the
// settings or achievements page redirects with to the message shown at the
// top of that page.
var notices = map[string]string{
	"added":       "追加しました",
	"deleted":     "削除しました",
	"saved":       "保存しました",
	"distributed": "均等に分配しました",
}

// settingsErrors maps the error query parameter of /settings to the message
// shown at the top, for errors that belong to no input.
var settingsErrors = map[string]string{
	"habit-deleted":  "この習慣はすでに削除されています",
	"habits-changed": "ほかの画面で習慣が追加・削除されたため、操作できませんでした。最新の内容でやり直してください",
}

// redirectIfHabitsChanged redirects to the settings page with the
// habits-changed message when err is ErrHabitsChanged, and reports whether
// it did.
func redirectIfHabitsChanged(w http.ResponseWriter, r *http.Request, err error) bool {
	if !errors.Is(err, service.ErrHabitsChanged) {
		return false
	}
	http.Redirect(w, r, "/settings?error=habits-changed", http.StatusSeeOther)
	return true
}

func (h *Handler) handleSettings(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	h.renderCurrentSettings(w, r, model.SettingsData{
		Notice: notices[query.Get("notice")],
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
	savedNames := make(map[int64]string, len(habits))
	for i, hab := range habits {
		id := strconv.FormatInt(hab.ID, 10)
		expInputs[hab.ID] = r.FormValue("exp_" + id)
		savedNames[hab.ID] = hab.Name
		// An empty or non-numeric value becomes 0, which the service rejects
		// as an invalid exp_per_done for that habit.
		exp, _ := strconv.Atoi(expInputs[hab.ID])
		submitted[i] = model.Habit{ID: hab.ID, Name: r.FormValue("name_" + id), ExpPerDone: exp}
	}

	if err := h.service.UpdateSettings(r.Context(), submitted); err != nil {
		var invalid *service.SettingsError
		if errors.As(err, &invalid) {
			h.renderSettings(w, r, model.SettingsData{
				Habits:     submitted,
				ExpInputs:  expInputs,
				SavedNames: savedNames,
				NameErrors: errorMessages(invalid.Names),
				ExpErrors:  errorMessages(invalid.Exps),
				TotalError: settingsErrorMessage(invalid.Total),
			})
			return
		}
		if redirectIfHabitsChanged(w, r, err) {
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
		if redirectIfHabitsChanged(w, r, err) {
			return
		}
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
		if redirectIfHabitsChanged(w, r, err) {
			return
		}
		log.Printf("add habit error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/settings?notice=added", http.StatusSeeOther)
}

func (h *Handler) handleDeleteHabit(w http.ResponseWriter, r *http.Request) {
	habitID, ok := parseID(w, r)
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), habitID); err != nil {
		if errors.Is(err, service.ErrHabitNotFound) {
			http.Redirect(w, r, "/settings?error=habit-deleted", http.StatusSeeOther)
			return
		}
		if redirectIfHabitsChanged(w, r, err) {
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
	h.renderSettings(w, r, data)
}

// renderSettings renders the settings page with the numbers of unachieved
// achievements filled into data.
func (h *Handler) renderSettings(w http.ResponseWriter, r *http.Request, data model.SettingsData) {
	counts, err := h.achievementService.CountUnachievedByHabit(r.Context())
	if err != nil {
		log.Printf("count unachieved achievements error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	data.UnachievedCounts = counts
	render(w, h.settingsTmpl, data)
}

// parseID parses the {id} path value. On failure it writes a 400
// response and returns false.
func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return 0, false
	}
	return id, true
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

	achieved, err := h.justAchieved(r)
	if err != nil {
		log.Printf("find just achieved error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	data := model.DashboardData{
		Achieved:   achieved,
		Today:      formatDate(time.Now()),
		TotalLevel: expResult.Level,
		TotalExp:   expResult.TotalExp,
		Habits:     cards,
		Error:      doneErrors[r.URL.Query().Get("error")],
	}
	render(w, h.tmpl, data)
}

// doneErrors maps the error query parameter that recording a completion
// redirects with to the message shown above the habit list, on both the
// dashboard and the past day page.
var doneErrors = map[string]string{
	"habit-deleted": "この習慣は削除されたため、達成できません",
}

// redirectAfterDoneChange judges the achievements after done and redirects
// back to page. A habit deleted since the page was opened is reported on that
// page instead of as an error page.
func (h *Handler) redirectAfterDoneChange(w http.ResponseWriter, r *http.Request, err error, action, page string) {
	switch {
	case err == nil:
		// The record stays even if this fails: the next done judges again.
		ids, err := h.achievementService.AchieveReached(r.Context())
		if err != nil {
			log.Printf("achieve reached achievements error: %v", err)
			http.Error(w, "failed to update achievements", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, page+achievedQuery(ids), http.StatusSeeOther)
	case errors.Is(err, service.ErrHabitNotFound):
		http.Redirect(w, r, page+"?error=habit-deleted", http.StatusSeeOther)
	default:
		log.Printf("%s error: %v", action, err)
		http.Error(w, "failed to "+action, http.StatusInternalServerError)
	}
}

func (h *Handler) handleHistory(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")

	data, err := h.historyService.BuildHistory(r.Context(), month)
	if err != nil {
		log.Printf("build history error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	render(w, h.historyTmpl, data)
}

func (h *Handler) handleHabitDone(w http.ResponseWriter, r *http.Request) {
	habitID, ok := parseID(w, r)
	if !ok {
		return
	}

	err := h.habitDoneService.MarkDone(r.Context(), habitID)
	h.redirectAfterDoneChange(w, r, err, "record habit completion", "/")
}

// render はテンプレートを 200 で書き出す。
func render(w http.ResponseWriter, tmpl *template.Template, data any) {
	renderStatus(w, http.StatusOK, tmpl, data)
}

// renderStatus はテンプレートをバッファに描画してから、status を付けてレスポンスに書き出す。
// 描画に失敗した場合は途中まで書き出さずに 500 を返す。
func renderStatus(w http.ResponseWriter, status int, tmpl *template.Template, data any) {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		log.Printf("template render error: %v", err)
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if _, err := buf.WriteTo(w); err != nil {
		log.Printf("write response error: %v", err)
	}
}

// notFound は 404 ページを表示する。URL はそのままでリダイレクトはしない。
// 定義されていない GET パスのハンドラとしても使う。
func (h *Handler) notFound(w http.ResponseWriter, _ *http.Request) {
	renderStatus(w, http.StatusNotFound, h.notFoundTmpl, nil)
}

// parseDatePath はパスの {date}（YYYY-MM-DD）を JST の日付として読む。
func parseDatePath(r *http.Request) (time.Time, error) {
	return time.ParseInLocation(time.DateOnly, r.PathValue("date"), service.JST)
}

func (h *Handler) handleDay(w http.ResponseWriter, r *http.Request) {
	date, err := parseDatePath(r)
	if err != nil {
		h.notFound(w, r)
		return
	}
	if h.habitDoneService.IsToday(date) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	doneIDs, err := h.habitDoneService.DoneHabitIDsOn(r.Context(), date)
	if errors.Is(err, service.ErrFutureDate) {
		h.notFound(w, r)
		return
	}
	if err != nil {
		log.Printf("fetch done habits error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	habits, err := h.service.FindAll(r.Context())
	if err != nil {
		log.Printf("find habits error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	habits = service.HabitsAddedBy(habits, date)

	cards := make([]model.HabitCard, len(habits))
	for i, hab := range habits {
		cards[i] = model.HabitCard{
			ID:   hab.ID,
			Name: hab.Name,
			Done: doneIDs[hab.ID],
		}
	}

	achieved, err := h.justAchieved(r)
	if err != nil {
		log.Printf("find just achieved error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	data := model.DayData{
		Achieved: achieved,
		Date:     formatDate(date),
		DateKey:  date.Format(time.DateOnly),
		MonthKey: date.Format(service.MonthLayout),
		Habits:   cards,
		Error:    doneErrors[r.URL.Query().Get("error")],
	}
	render(w, h.dayTmpl, data)
}

func (h *Handler) handleDayHabitDone(w http.ResponseWriter, r *http.Request) {
	date, err := parseDatePath(r)
	if err != nil {
		http.Error(w, "invalid date", http.StatusBadRequest)
		return
	}
	habitID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}

	err = h.habitDoneService.MarkDoneOn(r.Context(), habitID, date)
	if errors.Is(err, service.ErrFutureDate) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.redirectAfterDoneChange(w, r, err, "record habit completion on date", "/days/"+date.Format(time.DateOnly))
}
