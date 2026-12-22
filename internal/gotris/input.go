package gotris

import (
	"bytes"
	"regexp"
)

var modifiedArrow = regexp.MustCompile(`\x1b\[1(;[0-9]{1,2}[A-D]?)?\z`)

// Input turns key bytes into commands. Like shtris it keeps the last 7 bytes
// and matches on how they end, so escape sequences need no read timeout.
type Input struct {
	window  [7]byte
	stopped bool
}

// NewInput returns a decoder that has seen no keys.
func NewInput() *Input {
	return &Input{window: [7]byte{'-', '-', '-', '-', '-', '-', '-'}}
}

// Stopped reports whether the decoder has stopped after Q or ESC ESC, as
// shtris's reader does.
func (in *Input) Stopped() bool {
	return in.stopped
}

// Feed feeds one byte. It returns a command, or NoCommand. Ctrl-C (raw mode
// turns off ISIG) always gives Abort; other keys count only while capture.
func (in *Input) Feed(c byte, capture bool) Command {
	if c == 0x03 {
		return Abort
	}
	if in.stopped {
		return NoCommand
	}

	copy(in.window[:], in.window[1:])
	in.window[len(in.window)-1] = c
	if !capture {
		return NoCommand
	}

	w := in.window[:]
	if modifiedArrow.Match(w) {
		return NoCommand
	}
	ends := func(s string) bool { return bytes.HasSuffix(w, []byte(s)) }
	is := func(set string) bool { return bytes.IndexByte([]byte(set), c) >= 0 }

	switch {
	case c == '4' || ends("\x1b[D"):
		return Left
	case c == '6' || ends("\x1b[C"):
		return Right
	case is("x159") || ends("\x1b[A"):
		return RotateCW
	case is("z37"):
		return RotateCCW
	case is("c0"):
		return Hold
	case c == '2' || ends("\x1b[B"):
		return SoftDrop
	case is("8 "):
		return HardDrop
	case c == '\t' || ends("\x1bOP"):
		return Pause
	case c == 'R':
		return RefreshScreen
	case c == 'C':
		return ToggleColor
	case c == 'B':
		return ToggleBeep
	case c == 'H':
		return ToggleHelp
	case c == 'Q' || ends("\x1b\x1b"):
		in.stopped = true
		return Quit
	}
	return NoCommand
}
