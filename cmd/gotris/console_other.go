//go:build !windows

package main

import "os"

// consoleMode is empty: only the Windows console needs its output mode set
// for escape sequences.
type consoleMode struct{}

func enableVirtualTerminal(*os.File) consoleMode { return consoleMode{} }

func (consoleMode) restore() {}
