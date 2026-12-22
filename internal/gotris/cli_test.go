package gotris

import (
	"errors"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	def := DefaultOptions()
	with := func(edit func(*Options)) Options {
		o := DefaultOptions()
		edit(&o)
		return o
	}
	tests := []struct {
		args []string
		want Options
	}{
		{nil, def},
		{[]string{"-d"}, with(func(o *Options) { o.Debug = true })},
		{[]string{"--level", "15"}, with(func(o *Options) { o.StartingLevel = 15 })},
		{[]string{"-l", "007"}, with(func(o *Options) { o.StartingLevel = 7 })},
		{[]string{"--rotation", "classic"}, with(func(o *Options) { o.ClassicRotation = true })},
		{[]string{"--rotation", "classic", "--rotation", "super"}, def},
		{[]string{"--lockdown", "infinite"}, with(func(o *Options) { o.LockdownRule = LockdownInfinite })},
		{[]string{"--lockdown", "classic"}, with(func(o *Options) { o.LockdownRule = LockdownClassic })},
		{[]string{"--seed", "4294967295"}, with(func(o *Options) { o.Seed = 4294967295 })},
		{[]string{"--theme", "system"}, with(func(o *Options) { o.Theme = "system" })},
		{[]string{"--no-beep", "--no-color", "--hide-help"}, with(func(o *Options) {
			o.Beep = false
			o.Color = false
			o.ShowHelp = false
		})},
		{[]string{"-h", "--bogus"}, with(func(o *Options) { o.PrintUsage = true })},
		{[]string{"--level", "3", "-V"}, with(func(o *Options) {
			o.StartingLevel = 3
			o.PrintVersion = true
		})},
	}
	for _, tt := range tests {
		got, err := ParseArgs(tt.args)
		if err != nil {
			t.Errorf("ParseArgs(%q) returned error: %v", tt.args, err)
		} else if got != tt.want {
			t.Errorf("ParseArgs(%q) = %+v, want %+v", tt.args, got, tt.want)
		}
	}
}

func TestParseArgsErrors(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"--bogus"}, "unrecognized option '--bogus'"},
		{[]string{"--bogus", "-h"}, "unrecognized option '--bogus'"},
		{[]string{"-l"}, "option '-l' requires an argument"},
		{[]string{"--level", "0"}, "invalid level '0'"},
		{[]string{"--level", "16"}, "invalid level '16'"},
		{[]string{"--level", "+5"}, "invalid level '+5'"},
		{[]string{"--level", "99999999999999999999999"}, "invalid level '99999999999999999999999'"},
		{[]string{"--seed", "0"}, "invalid seed '0'"},
		{[]string{"--seed", "4294967296"}, "invalid seed '4294967296'"},
		{[]string{"--rotation", "x"}, "unrecognized rotation mode 'x'"},
		{[]string{"--lockdown", "x"}, "unrecognized lockdown rule 'x'"},
		{[]string{"--theme", "x"}, "unrecognized color theme 'x'"},
		{[]string{"--theme"}, "option '--theme' requires an argument"},
	}
	for _, tt := range tests {
		_, err := ParseArgs(tt.args)
		var ue UsageError
		if !errors.As(err, &ue) || err.Error() != tt.want {
			t.Errorf("ParseArgs(%q) error = %v, want %q", tt.args, err, tt.want)
		}
	}
}

func TestUsage(t *testing.T) {
	u := Usage("1.2.3")
	if !strings.HasPrefix(u, "\nUsage: gotris [options]\n") {
		t.Errorf("usage starts with %q", u[:30])
	}
	if !strings.HasSuffix(u, "\nVersion:\n 1.2.3\n\n") {
		t.Errorf("usage does not end with the version: %q", u[len(u)-30:])
	}
	if !strings.Contains(u, "range from 1 to 15\n") {
		t.Error("usage does not give the level range")
	}
}
