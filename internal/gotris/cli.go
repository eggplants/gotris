package gotris

import (
	"regexp"
	"strconv"
)

// Prog is the name of the command.
const Prog = "gotris"

// Usage returns the help text, which ends with version.
func Usage(version string) string {
	return `
Usage: ` + Prog + ` [options]

Options:
 -d, --debug          debug mode (appends to ./.log)
 -l, --level <LEVEL>  game level (default=1). range from 1 to ` + strconv.Itoa(LevelMax) + `
 --rotation <MODE>    use 'Super' or 'Classic' rotation system
                      MODE can be 'super'(default) or 'classic'
 --lockdown <RULE>    Three rulesets -Infinite Placement, Extended, and Classic-
                      dictate the conditions for Lock Down.
                      RULE can be 'extended'(default), 'infinite', 'classic'
 --seed <SEED>        random seed to determine the order of pieces.
                      range from 1 to 4294967295.
 --theme <THEME>      color theme 'standard'(default), 'system'
 --no-color           don't display colors
 --no-beep            disable beep
 --hide-help          don't show help on start

 -h, --help     display this help and exit
 -V, --version  output version information and exit

Version:
 ` + version + `

`
}

// UsageError is a command line that cannot be run.
type UsageError string

func (e UsageError) Error() string { return string(e) }

var integerArg = regexp.MustCompile(`\A-?[0-9]+\z`)

// intArg parses an integer argument in lo..hi, as rbtris's integer_arg? and
// to_i check it.
func intArg(s string, lo, hi int64) (int64, bool) {
	if !integerArg.MatchString(s) {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < lo || n > hi {
		return 0, false
	}
	return n, true
}

// ParseArgs parses the arguments after the command name. It stops at -h or
// -V and sets PrintUsage or PrintVersion; an argument before them that does
// not parse gives a UsageError.
func ParseArgs(args []string) (Options, error) {
	o := DefaultOptions()
	for i := 0; i < len(args); {
		arg := args[i]
		hasValue := i+1 < len(args)
		value := ""
		if hasValue {
			value = args[i+1]
		}
		needsValue := func() error {
			return UsageError("option '" + arg + "' requires an argument")
		}
		switch arg {
		case "-d", "--debug":
			o.Debug = true
			i++
		case "-l", "--level":
			if !hasValue {
				return Options{}, needsValue()
			}
			n, ok := intArg(value, 1, LevelMax)
			if !ok {
				return Options{}, UsageError("invalid level '" + value + "'")
			}
			o.StartingLevel = int(n)
			i += 2
		case "--rotation":
			if !hasValue {
				return Options{}, needsValue()
			}
			switch value {
			case "classic":
				o.ClassicRotation = true
			case "super":
				o.ClassicRotation = false
			default:
				return Options{}, UsageError("unrecognized rotation mode '" + value + "'")
			}
			i += 2
		case "--lockdown":
			if !hasValue {
				return Options{}, needsValue()
			}
			switch value {
			case "extended":
				o.LockdownRule = LockdownExtended
			case "infinite":
				o.LockdownRule = LockdownInfinite
			case "classic":
				o.LockdownRule = LockdownClassic
			default:
				return Options{}, UsageError("unrecognized lockdown rule '" + value + "'")
			}
			i += 2
		case "--seed":
			if !hasValue {
				return Options{}, needsValue()
			}
			n, ok := intArg(value, 1, 4294967295)
			if !ok {
				return Options{}, UsageError("invalid seed '" + value + "'")
			}
			o.Seed = uint32(n)
			i += 2
		case "--theme":
			if !hasValue {
				return Options{}, needsValue()
			}
			if value != "system" && value != "standard" {
				return Options{}, UsageError("unrecognized color theme '" + value + "'")
			}
			o.Theme = value
			i += 2
		case "--no-beep":
			o.Beep = false
			i++
		case "--no-color":
			o.Color = false
			i++
		case "--hide-help":
			o.ShowHelp = false
			i++
		case "-h", "--help":
			o.PrintUsage = true
			return o, nil
		case "-V", "--version":
			o.PrintVersion = true
			return o, nil
		default:
			return Options{}, UsageError("unrecognized option '" + arg + "'")
		}
	}
	return o, nil
}
