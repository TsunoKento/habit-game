package handler

import (
	"bytes"
	"context"
	"errors"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"time"

	"habit-game/internal/model"
	"habit-game/internal/service"
)

type Handler struct {
	tmpl             *template.Template
	historyTmpl      *template.Template
	settingsTmpl     *template.Template
	dayTmpl          *template.Template
	notFoundTmpl     *template.Template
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
	MarkDoneOn(ctx context.Context, habitID int64, date time.Time) error
	MarkUndone(ctx context.Context, habitID int64) error
	DoneHabitIDs(ctx context.Context) (map[int64]bool, error)
	DoneHabitIDsOn(ctx context.Context, date time.Time) (map[int64]bool, error)
	IsToday(date time.Time) bool
	Streak(ctx context.Context, habitID int64) (int, error)
}

type Deps struct {
	Tmpl           *template.Template
	HistoryTmpl    *template.Template
	SettingsTmpl   *template.Template
	DayTmpl        *template.Template
	NotFoundTmpl   *template.Template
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
		dayTmpl:          d.DayTmpl,
		notFoundTmpl:     d.NotFoundTmpl,
		service:          d.Service,
		habitDoneService: d.DoneService,
		expService:       d.ExpService,
		historyService:   d.HistoryService,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.handleDashboard)
	mux.HandleFunc("GET /", h.notFound)
	mux.HandleFunc("GET /history", h.handleHistory)
	mux.HandleFunc("GET /days/{date}", h.handleDay)
	mux.HandleFunc("POST /days/{date}/habits/{id}/done", h.handleDayHabitDone)
	mux.HandleFunc("GET /settings", h.handleSettings)
	mux.HandleFunc("POST /settings", h.handleUpdateSettings)
	mux.HandleFunc("POST /habits/{id}/done", h.handleHabitDone)
	mux.HandleFunc("POST /habits/{id}/undone", h.handleHabitUndone)
	return mux
}

func (h *Handler) handleSettings(w http.ResponseWriter, r *http.Request) {
	habits, err := h.service.FindAll(r.Context())
	if err != nil {
		log.Printf("find habits error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	data := model.NewSettingsData(habits, nil, "")

	render(w, h.settingsTmpl, data)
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

	updates := make(map[int64]int, len(habits))
	for _, hab := range habits {
		key := "exp_" + strconv.FormatInt(hab.ID, 10)
		val, err := strconv.Atoi(r.FormValue(key))
		if err != nil {
			http.Error(w, "invalid exp value", http.StatusBadRequest)
			return
		}
		updates[hab.ID] = val
	}

	if err := h.service.UpdateExpPerDone(r.Context(), updates); err != nil {
		var errMsg string
		if errors.Is(err, service.ErrExpSumInvalid) {
			errMsg = "基本経験値の合計は100にしてください"
		} else if errors.Is(err, service.ErrExpValueInvalid) {
			errMsg = "各基本経験値は1以上にしてください"
		}
		if errMsg != "" {
			data := model.NewSettingsData(habits, updates, errMsg)
			render(w, h.settingsTmpl, data)
			return
		}
		log.Printf("update settings error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/settings", http.StatusSeeOther)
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
	}
	render(w, h.tmpl, data)
}

func (h *Handler) handleHistory(w http.ResponseWriter, r *http.Request) {
	rangeType := r.URL.Query().Get("range")

	data, err := h.historyService.BuildHistory(r.Context(), rangeType)
	if err != nil {
		log.Printf("build history error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	render(w, h.historyTmpl, data)
}

func (h *Handler) handleHabitDone(w http.ResponseWriter, r *http.Request) {
	habitID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid habit id", http.StatusBadRequest)
		return
	}

	if err := h.habitDoneService.MarkDone(r.Context(), habitID); err != nil {
		log.Printf("mark done error: %v", err)
		http.Error(w, "failed to record habit completion", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) handleHabitUndone(w http.ResponseWriter, r *http.Request) {
	habitID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid habit id", http.StatusBadRequest)
		return
	}

	if err := h.habitDoneService.MarkUndone(r.Context(), habitID); err != nil {
		log.Printf("mark undone error: %v", err)
		http.Error(w, "failed to cancel habit completion", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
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

	cards := make([]model.HabitCard, len(habits))
	for i, hab := range habits {
		cards[i] = model.HabitCard{
			ID:   hab.ID,
			Name: hab.Name,
			Done: doneIDs[hab.ID],
		}
	}

	data := model.DayData{
		Date:    formatDate(date),
		DateKey: date.Format(time.DateOnly),
		Habits:  cards,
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
		http.Error(w, "invalid habit id", http.StatusBadRequest)
		return
	}

	err = h.habitDoneService.MarkDoneOn(r.Context(), habitID, date)
	if errors.Is(err, service.ErrFutureDate) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		log.Printf("mark done on date error: %v", err)
		http.Error(w, "failed to record habit completion", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/days/"+date.Format(time.DateOnly), http.StatusSeeOther)
}
