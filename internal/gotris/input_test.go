package gotris

import (
	"slices"
	"testing"
)

func keys(in *Input, s string, capture bool) []Command {
	var out []Command
	for i := 0; i < len(s); i++ {
		if cmd := in.Feed(s[i], capture); cmd != NoCommand {
			out = append(out, cmd)
		}
	}
	return out
}

// The steps share one decoder, as its window carries over.
func TestInput(t *testing.T) {
	in := NewInput()
	steps := []struct {
		name    string
		keys    string
		capture bool
		want    []Command
	}{
		{"arrow keys", "\x1b[A\x1b[B\x1b[C\x1b[D", true, []Command{RotateCW, SoftDrop, Right, Left}},
		{"letter keys", "xzc \t", true, []Command{RotateCW, RotateCCW, Hold, HardDrop, Pause}},
		{"modified arrows are ignored", "\x1b[1;5A\x1b[1;2D", true, nil},
		{"F1 pauses", "\x1bOP", true, []Command{Pause}},
		{"upper case toggles", "RCBH", true, []Command{RefreshScreen, ToggleColor, ToggleBeep, ToggleHelp}},
		{"numpad", "4615937028", true, []Command{Left, Right, RotateCW, RotateCW, RotateCW, RotateCCW, RotateCCW, Hold, SoftDrop, HardDrop}},
		{"released input drops keys", "xz", false, nil},
		{"Ctrl-C aborts even when released", "\x03", false, []Command{Abort}},
		{"ESC ESC quits, then the reader stops", "\x1b\x1bxz", true, []Command{Quit}},
		{"Ctrl-C aborts after the reader stops", "x\x03", true, []Command{Abort}},
	}
	for _, s := range steps {
		if got := keys(in, s.keys, s.capture); !slices.Equal(got, s.want) {
			t.Errorf("%s: got %v, want %v", s.name, got, s.want)
		}
	}
	if !in.Stopped() {
		t.Error("the decoder did not stop after ESC ESC")
	}
}

func TestInputQuitStops(t *testing.T) {
	in := NewInput()
	if got := keys(in, "Qx", true); !slices.Equal(got, []Command{Quit}) {
		t.Errorf("got %v, want [Quit]", got)
	}
}

// Bytes of a UTF-8 character move the window one at a time, as in rbtris,
// whose reads are binary strings.
func TestInputMultibyte(t *testing.T) {
	in := NewInput()
	if got := keys(in, "あ\x1b[D", true); !slices.Equal(got, []Command{Left}) {
		t.Errorf("got %v, want [Left]", got)
	}
}
