package service_test

import (
	"slices"
	"testing"

	"habit-game/internal/service"
)

func TestDistributeEvenly(t *testing.T) {
	allOnes := make([]int, 100)
	for i := range allOnes {
		allOnes[i] = 1
	}

	tests := []struct {
		n    int
		want []int
	}{
		{1, []int{100}},
		{2, []int{50, 50}},
		{3, []int{33, 33, 34}},
		{6, []int{16, 16, 17, 17, 17, 17}},
		{100, allOnes},
	}
	for _, tt := range tests {
		got := service.DistributeEvenly(tt.n)
		if !slices.Equal(got, tt.want) {
			t.Errorf("DistributeEvenly(%d) = %v, want %v", tt.n, got, tt.want)
		}
	}
}
