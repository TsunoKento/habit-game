package handler

import (
	"context"
	"log"
	"net/http"

	"habit-game/internal/model"
)

type AchievementService interface {
	List(ctx context.Context) (*model.AchievementList, error)
}

func (h *Handler) handleAchievements(w http.ResponseWriter, r *http.Request) {
	h.renderAchievements(w, r, model.AchievementsData{})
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
