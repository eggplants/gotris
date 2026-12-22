//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// consoleMode is the output mode of the Windows console from before
// enableVirtualTerminal. term.MakeRaw sets the input side: off
// ENABLE_PROCESSED_INPUT (Ctrl-C arrives as a byte), ENABLE_LINE_INPUT and
// ENABLE_ECHO_INPUT; on ENABLE_VIRTUAL_TERMINAL_INPUT, so arrows and F1
// arrive as the escape sequences a terminal sends.
type consoleMode struct {
	handle windows.Handle
	mode   uint32
	saved  bool
}

// enableVirtualTerminal turns on ENABLE_PROCESSED_OUTPUT and
// ENABLE_VIRTUAL_TERMINAL_PROCESSING, for the escape sequences.
func enableVirtualTerminal(out *os.File) consoleMode {
	h := windows.Handle(out.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return consoleMode{}
	}
	windows.SetConsoleMode(h, mode|windows.ENABLE_PROCESSED_OUTPUT|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
	return consoleMode{handle: h, mode: mode, saved: true}
}

// restore puts back the mode enableVirtualTerminal changed, if it changed
// any.
func (c consoleMode) restore() {
	if c.saved {
		windows.SetConsoleMode(c.handle, c.mode)
	}
}
