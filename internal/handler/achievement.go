package handler

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"habit-game/internal/model"
	"habit-game/internal/service"
)

type AchievementService interface {
	List(ctx context.Context) (*model.AchievementList, error)
	Add(ctx context.Context, a model.Achievement) error
	UpdateReward(ctx context.Context, id int64, reward string) error
	Delete(ctx context.Context, id int64) error
	CountUnachievedByHabit(ctx context.Context) (map[int64]int, error)
	AchieveReached(ctx context.Context) ([]int64, error)
	FindAchieved(ctx context.Context, ids []int64) ([]model.Achievement, error)
}

// achievementsErrors maps the error query parameter of /achievements to the
// message shown at the top, for errors that belong to no input.
var achievementsErrors = map[string]string{
	"achievement-deleted":  "この実績はすでに削除されています",
	"achievement-achieved": "この実績はすでに達成したため、報酬を変更できません",
}

func (h *Handler) handleAchievements(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	h.renderAchievements(w, r, model.AchievementsData{
		Notice: notices[query.Get("notice")],
		Error:  achievementsErrors[query.Get("error")],
	})
}

func (h *Handler) handleAddAchievement(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form data", http.StatusBadRequest)
		return
	}

	typeInput, targetInput, reward := r.FormValue("type"), r.FormValue("target"), r.FormValue("reward")
	typ, habitID := parseAchievementType(typeInput)
	// A non-numeric value becomes 0 and a too large one the largest int, which
	// the service both rejects as out of range.
	target, _ := strconv.Atoi(targetInput)
	if err := h.achievementService.Add(r.Context(), model.Achievement{
		Type: typ, HabitID: habitID, Target: target, Reward: reward,
	}); err != nil {
		var invalid *service.AchievementInputError
		if errors.As(err, &invalid) {
			h.renderAchievements(w, r, model.AchievementsData{
				TypeError:   achievementErrorMessage(invalid.Type),
				TargetError: achievementErrorMessage(invalid.Target),
				RewardError: achievementErrorMessage(invalid.Reward),
				NewType:     typeInput,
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

// parseAchievementType splits a value of the type input, "level" or
// "streak:{habit id}", into the achievement type and the habit id.
func parseAchievementType(value string) (typ string, habitID int64) {
	id, ok := strings.CutPrefix(value, model.AchievementTypeStreak+":")
	if !ok {
		return value, 0
	}
	// An id that is not a number becomes 0, which is no habit.
	habitID, _ = strconv.ParseInt(id, 10, 64)
	return model.AchievementTypeStreak, habitID
}

func (h *Handler) handleUpdateReward(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form data", http.StatusBadRequest)
		return
	}

	reward := r.FormValue("reward")
	err := h.achievementService.UpdateReward(r.Context(), id, reward)
	switch {
	case err == nil:
		http.Redirect(w, r, "/achievements?notice=saved", http.StatusSeeOther)
	case errors.Is(err, service.ErrRewardTooLong):
		h.renderAchievements(w, r, model.AchievementsData{
			EditedID:     id,
			EditedReward: reward,
			EditError:    achievementErrorMessage(err),
		})
	case errors.Is(err, service.ErrAlreadyAchieved):
		http.Redirect(w, r, "/achievements?error=achievement-achieved", http.StatusSeeOther)
	case errors.Is(err, service.ErrAchievementNotFound):
		http.Redirect(w, r, "/achievements?error=achievement-deleted", http.StatusSeeOther)
	default:
		log.Printf("update reward error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}
}

func (h *Handler) handleDeleteAchievement(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	err := h.achievementService.Delete(r.Context(), id)
	switch {
	case err == nil:
		http.Redirect(w, r, "/achievements?notice=deleted", http.StatusSeeOther)
	case errors.Is(err, service.ErrAchievementNotFound):
		http.Redirect(w, r, "/achievements?error=achievement-deleted", http.StatusSeeOther)
	default:
		log.Printf("delete achievement error: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}
}

// achievementErrorMessage returns the message shown on the achievements page
// for a validation error from the achievement service, or "" for nil or any
// other error.
func achievementErrorMessage(err error) string {
	switch {
	case errors.Is(err, service.ErrAchievementTypeInvalid):
		return "条件を選んでください"
	case errors.Is(err, service.ErrHabitNotFound):
		return "この習慣はすでに削除されています"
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

// achievedQuery returns the query string that makes the page after done show
// the achievements it achieved, or "" if there are none.
func achievedQuery(ids []int64) string {
	if len(ids) == 0 {
		return ""
	}
	values := make([]string, len(ids))
	for i, id := range ids {
		values[i] = strconv.FormatInt(id, 10)
	}
	return "?achieved=" + strings.Join(values, ",")
}

// justAchieved returns the achievements named by the query string that
// achievedQuery made. Values that are not achieved achievements are ignored.
func (h *Handler) justAchieved(r *http.Request) ([]model.Achievement, error) {
	var ids []int64
	for value := range strings.SplitSeq(r.URL.Query().Get("achieved"), ",") {
		if id, err := strconv.ParseInt(value, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return h.achievementService.FindAchieved(r.Context(), ids)
}
