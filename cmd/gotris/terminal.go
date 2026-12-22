package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/eggplants/gotris/internal/gotris"
)

const logFile = ".log"

// terminal is the real host for the game: the terminal, the clock and the
// debug log. A goroutine reads the keys, so that waiting for a key and for
// a timer is one select.
//
// rbtris sets the mode with stty (-echo -icanon -ixon -isig, min 1, time 0).
// term.MakeRaw also turns off output processing, so the one newline written
// in raw mode, after "Press enter", carries its own carriage return.
type terminal struct {
	in    *os.File
	out   *os.File
	input *gotris.Input
	start time.Time

	keys    chan []byte // closed when stdin is
	signals chan os.Signal
	pending []byte
	state   *term.State
	console consoleMode

	interrupted bool
	signal      os.Signal // the signal that ended the game, if any
}

func newTerminal(in, out *os.File, input *gotris.Input) *terminal {
	return &terminal{
		in:      in,
		out:     out,
		input:   input,
		start:   time.Now(),
		keys:    make(chan []byte, 16),
		signals: make(chan os.Signal, 1),
	}
}

// Now returns the seconds since the terminal was made, on the monotonic
// clock.
func (t *terminal) Now() float64 {
	return time.Since(t.start).Seconds()
}

// Sleep sleeps, but returns early on Ctrl-C. Other keys typed meanwhile are
// kept for the next waitInput.
func (t *terminal) Sleep(seconds float64) {
	timer := time.NewTimer(time.Duration(seconds * float64(time.Second)))
	defer timer.Stop()
	for !t.interrupted {
		select {
		case b, ok := <-t.keys:
			if !ok {
				return
			}
			t.pending = append(t.pending, b...)
			if bytes.IndexByte(b, 0x03) >= 0 {
				t.interrupted = true
			}
		case sig := <-t.signals:
			t.signaled(sig)
		case <-timer.C:
			return
		}
	}
}

func (t *terminal) signaled(sig os.Signal) {
	t.signal = sig
	t.interrupted = true
}

func (t *terminal) Write(s string) {
	io.WriteString(t.out, s)
}

func (t *terminal) Log(msg string) {
	f, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, msg)
}

// DiscardInput drops the keys typed while input was released, as shtris's
// reader does. Ctrl-C still counts.
func (t *terminal) DiscardInput() {
	b := t.drain(t.pending)
	t.pending = nil
	for _, c := range b {
		if t.input.Feed(c, false) == gotris.Abort {
			t.interrupted = true
		}
	}
}

// drain appends to b the keys read so far, without waiting.
func (t *terminal) drain(b []byte) []byte {
	for {
		select {
		case more, ok := <-t.keys:
			if !ok {
				return b // the next waitInput sees the closed channel
			}
			b = append(b, more...)
		default:
			return b
		}
	}
}

// waitInput waits up to timeout for key bytes. It returns none on a timeout
// or a signal, and io.EOF once stdin is closed.
func (t *terminal) waitInput(timeout time.Duration) ([]byte, error) {
	if len(t.pending) > 0 {
		b := t.pending
		t.pending = nil
		return b, nil
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case b, ok := <-t.keys:
		if !ok {
			return nil, io.EOF
		}
		return t.drain(b), nil
	case sig := <-t.signals:
		t.signaled(sig)
		return nil, nil
	case <-timer.C:
		return nil, nil
	}
}

func (t *terminal) readKeys() {
	buf := make([]byte, 256)
	for {
		n, err := t.in.Read(buf)
		if n > 0 {
			t.keys <- append([]byte(nil), buf[:n]...)
		}
		if err != nil {
			close(t.keys)
			return
		}
	}
}

func (t *terminal) enter() error {
	// First, as the Windows console shows escape sequences only once it is
	// set.
	t.console = enableVirtualTerminal(t.out)
	t.Write(esc + "[?25l")                                      // hide cursor
	t.Write(esc + "[2J")                                        // clear screen
	t.Write(fmt.Sprintf("%s[%dH%s7", esc, gotris.ErrlogY, esc)) // save a cursor position below the game
	// No echo, no line buffering, no flow control; Ctrl-C arrives as a byte.
	state, err := term.MakeRaw(int(t.in.Fd()))
	if err != nil {
		return err
	}
	t.state = state
	// Ctrl-C is a byte now, but a signal from elsewhere must still restore
	// the terminal, as Ruby's ensure does in rbtris.
	signal.Notify(t.signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go t.readKeys()
	return nil
}

func (t *terminal) leave(message string) {
	if t.state != nil {
		term.Restore(int(t.in.Fd()), t.state)
		t.state = nil
	}
	signal.Stop(t.signals)
	t.Write(exitLine(message) + "\n")
	t.Write(esc + "8")     // restore cursor position
	t.Write(esc + "[?25h") // show cursor
	t.console.restore()    // last, as the writes above are escape sequences
}

func exitLine(message string) string {
	return fmt.Sprintf("%s[%d;1H%s[K> %s", esc, gotris.ExitRow, esc, message)
}

// waitEnter waits for Enter after a game over, so that keys typed in a
// hurry do not spill into the shell.
func (t *terminal) waitEnter() {
	t.Write(exitLine("Press enter to continue ...") + "\r\n")
	for !t.interrupted {
		b, err := t.waitInput(time.Second)
		if err != nil {
			return
		}
		for _, c := range b {
			if c == '\n' || c == '\r' {
				return
			}
			if c == 0x03 {
				t.interrupted = true
				return
			}
		}
	}
}

const esc = "\x1b"
