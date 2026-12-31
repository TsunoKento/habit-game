package handler

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"

	"habit-game/internal/model"
	"habit-game/internal/service"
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

	targetInput, reward := r.FormValue("target"), r.FormValue("reward")
	// A non-numeric value becomes 0 and a too large one the largest int, which
	// the service both rejects as out of range.
	target, _ := strconv.Atoi(targetInput)
	if err := h.achievementService.Add(r.Context(), r.FormValue("type"), target, reward); err != nil {
		var invalid *service.AchievementInputError
		if errors.As(err, &invalid) {
			h.renderAchievements(w, r, model.AchievementsData{
				TypeError:   achievementErrorMessage(invalid.Type),
				TargetError: achievementErrorMessage(invalid.Target),
				RewardError: achievementErrorMessage(invalid.Reward),
				NewTarget:   targetInput,
				NewReward:   reward,
			})
			return
		}
		log.Printf("add achievement error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/achievements?notice=added", http.StatusSeeOther)
}

// achievementErrorMessage returns the message shown on the achievements page
// for a validation error from the achievement service, or "" for nil or any
// other error.
func achievementErrorMessage(err error) string {
	switch {
	case errors.Is(err, service.ErrAchievementTypeInvalid):
		return "条件を選んでください"
	case errors.Is(err, service.ErrTargetOutOfRange):
		return "1〜9999の整数を入力してください"
	case errors.Is(err, service.ErrTargetAlreadyReached):
		return "すでに達成しています"
	case errors.Is(err, service.ErrRewardTooLong):
		return "報酬は50文字以内にしてください"
	}
	return ""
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
