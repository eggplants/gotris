package gotris

// theme holds the escape sequences of one color theme. Border and flash keep
// the terminal's default colors so the game suits dark and light terminals
// alike.
type theme struct {
	score, help, border, flash, hold, empty string

	// Indexed by themeOrder
	piece, ghost [7]string
}

func newTheme(name string) *theme {
	t := &theme{
		border: sgr("39;49"),
		flash:  sgr("39;49"),
		empty:  sgr("39;49"),
	}
	var pieces [7][2]string
	if name == "system" {
		t.score = sgr("32;49")
		t.help = sgr("33;49")
		t.hold = sgr("90;100")
		pieces = [7][2]string{
			{"36;46", "36;49"},  // I: cyan
			{"34;44", "34;49"},  // J: blue
			{"91;101", "91;49"}, // L: bright red
			{"33;43", "33;49"},  // O: yellow
			{"32;42", "32;49"},  // S: green
			{"35;45", "35;49"},  // T: magenta
			{"31;41", "31;49"},  // Z: red
		}
	} else {
		t.score = sgr("38;5;70;49")
		t.help = sgr("38;5;220;49")
		t.hold = sgr("38;5;245;48;5;245")
		pieces = [7][2]string{
			{"38;5;39;48;5;39", "38;5;39;49"},    // I: light blue
			{"38;5;25;48;5;25", "38;5;25;49"},    // J: dark blue
			{"38;5;208;48;5;208", "38;5;208;49"}, // L: orange
			{"38;5;220;48;5;220", "38;5;220;49"}, // O: yellow
			{"38;5;70;48;5;70", "38;5;70;49"},    // S: green
			{"38;5;90;48;5;90", "38;5;90;49"},    // T: purple
			{"38;5;160;48;5;160", "38;5;160;49"}, // Z: red
		}
	}
	for i, p := range pieces {
		t.piece[i] = sgr(p[0])
		t.ghost[i] = sgr(p[1])
	}
	return t
}

// pieceColor is the color of a cell of piece type typ; empty gives the
// default colors.
func (t *theme) pieceColor(typ int) string {
	if typ == empty {
		return t.empty
	}
	return t.piece[themeOrder(typ)]
}

func (t *theme) ghostColor(typ int) string {
	if typ == empty {
		return t.empty
	}
	return t.ghost[themeOrder(typ)]
}

func sgr(codes string) string {
	return esc + "[" + codes + "m"
}

// themeOrder maps a piece type to its place in a theme, which lists the
// pieces as I J L O S T Z.
func themeOrder(typ int) int {
	switch typ {
	case pieceI:
		return 0
	case pieceJ:
		return 1
	case pieceL:
		return 2
	case pieceO:
		return 3
	case pieceS:
		return 4
	case pieceT:
		return 5
	default:
		return 6
	}
}
