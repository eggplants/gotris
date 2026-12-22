package gotris

import (
	"slices"
	"testing"
)

func deal(seed uint32, count int) []int {
	r := newRNG(seed)
	var out []int
	for len(out) < count {
		out = append(out, r.shuffle([]int{1, 2, 3, 4, 5, 6, 7})...)
	}
	return out[:count]
}

// The expected values come from shtris's own shuffle.
func TestDealsAsShtris(t *testing.T) {
	tests := []struct {
		seed uint32
		want []int
	}{
		{1, []int{2, 4, 6, 5, 3, 7, 1, 1, 2, 7, 3, 4, 6, 5, 7, 3, 2, 5, 1, 4, 6}},
		{12345, []int{4, 1, 7, 5, 3, 6, 2, 2, 5, 1, 3, 4, 7, 6, 7, 4, 6, 1, 2, 3, 5}},
		{4294967295, []int{3, 2, 6, 4, 1, 5, 7, 3, 2, 5, 4, 1, 6, 7, 3, 1, 2, 5, 7, 4, 6}},
	}
	for _, tt := range tests {
		if got := deal(tt.seed, 21); !slices.Equal(got, tt.want) {
			t.Errorf("seed %d deals %v, want %v", tt.seed, got, tt.want)
		}
	}
}

func TestRandomSeedIsNotZero(t *testing.T) {
	for range 100 {
		if randomSeed() == 0 {
			t.Fatal("randomSeed returned 0")
		}
	}
}
