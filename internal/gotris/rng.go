package gotris

import (
	"crypto/rand"
	"encoding/binary"
	"time"
)

// rng is xorshift32 with the "rotate, then pick the head" shuffle of shtris,
// so that `--seed N` deals the same pieces as `shtris --seed N`.
type rng struct {
	state uint32
}

func newRNG(seed uint32) *rng {
	return &rng{state: seed}
}

func (r *rng) next() uint32 {
	v := r.state
	v ^= v << 13
	v ^= v >> 17
	v ^= v << 5
	r.state = v
	return v
}

// shuffle is Fisher-Yates as shtris writes it: rotate the list left by a
// random amount, then take its head.
func (r *rng) shuffle(items []int) []int {
	rest := append([]int(nil), items...)
	shuffled := make([]int, 0, len(items))
	for len(rest) > 1 {
		shift := int(r.next() % uint32(len(rest)))
		shuffled = append(shuffled, rest[shift])
		rest = append(append([]int(nil), rest[shift+1:]...), rest[:shift]...)
	}
	return append(shuffled, rest[0])
}

// randomSeed returns a seed in 1..4294967295 from the system's random
// source, or from the clock without it.
func randomSeed() uint32 {
	var b [4]byte
	var seed uint32
	if _, err := rand.Read(b[:]); err == nil {
		seed = binary.LittleEndian.Uint32(b[:])
	}
	if seed == 0 {
		seed = uint32(time.Now().Unix())
	}
	if seed == 0 {
		seed = 1
	}
	return seed
}
