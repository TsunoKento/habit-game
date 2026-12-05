package service

import "habit-game/internal/model"

// totalExpPerDone is the sum of exp_per_done over all active habits.
const totalExpPerDone = 100

// DistributeEvenly splits totalExpPerDone among n habits ordered by ascending
// id. The remainder goes to the last habits, one each (e.g. 3 → 33, 33, 34).
// n must be between 1 and totalExpPerDone.
func DistributeEvenly(n int) []int {
	base := totalExpPerDone / n
	remainder := totalExpPerDone % n

	values := make([]int, n)
	for i := range values {
		values[i] = base
		if i >= n-remainder {
			values[i]++
		}
	}
	return values
}

// distributeAmong distributes exp_per_done evenly among habits ordered by
// ascending id and returns the values keyed by habit id.
func distributeAmong(habits []model.Habit) map[int64]int {
	if len(habits) == 0 {
		return map[int64]int{}
	}
	return expByID(habits, DistributeEvenly(len(habits)))
}

// expByID assigns values[i] to habits[i] and returns them keyed by habit id.
// values may be longer than habits; the extra values are ignored.
func expByID(habits []model.Habit, values []int) map[int64]int {
	exp := make(map[int64]int, len(habits))
	for i, h := range habits {
		exp[h.ID] = values[i]
	}
	return exp
}
