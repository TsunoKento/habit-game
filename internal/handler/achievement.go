package handler

import (
	"context"
	"log"
	"net/http"
	"strconv"

	"habit-game/internal/model"
)

type AchievementService interface {
	List(ctx context.Context) (*model.AchievementList, error)
	Add(ctx context.Context, typ string, target int, reward string) error
}

func (h *Handler) handleAchievements(w http.ResponseWriter, r *http.Request) {
	h.renderAchievements(w, r, model.AchievementsData{})
}

func (h *Handler) handleAddAchievement(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form data", http.StatusBadRequest)
		return
	}

	target, _ := strconv.Atoi(r.FormValue("target"))
	if err := h.achievementService.Add(r.Context(), r.FormValue("type"), target, r.FormValue("reward")); err != nil {
		log.Printf("add achievement error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/achievements?notice=added", http.StatusSeeOther)
}

// renderAchievements renders the achievements page with the current
// achievements filled into data.
func (h *Handler) renderAchievements(w http.ResponseWriter, r *http.Request, data model.AchievementsData) {
	list, err := h.achievementService.List(r.Context())
	if err != nil {
		log.Printf("list achievements error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	data.AchievementList = *list
	render(w, h.achievementsTmpl, data)
}
