package gotris

// Command is what the input decoder and the timers hand to the game.
type Command int

// Commands
const (
	Quit Command = iota
	Right
	Left
	Fall
	SoftDrop
	HardDrop
	RotateCW
	RotateCCW
	Hold
	ToggleBeep
	ToggleColor
	ToggleHelp
	RefreshScreen
	Lockdown
	Pause
	Abort
	NoCommand Command = -1
)

// Time in seconds for a piece to fall one row at each level:
// (0.8 - ((level - 1) * 0.007))^(level - 1). Index 0 is unused.
var fallSpeed = [...]float64{
	1.0,
	1.0, 0.793, 0.618, 0.473, 0.355, 0.262, 0.190, 0.135,
	0.094, 0.064, 0.043, 0.028, 0.018, 0.011, 0.007,
}

// LevelMax is the highest starting level and the highest falling speed.
const LevelMax = 15

// Piece types. 0 is an empty cell.
const (
	empty = iota
	pieceO
	pieceI
	pieceT
	pieceL
	pieceJ
	pieceS
	pieceZ
)

// Facings
const (
	north = iota
	east
	south
	west
)

const (
	actionNone = iota
	actionSingle
	actionDouble
	actionTriple
	actionQuad
	actionSoftDrop
	actionHardDrop
	actionTSpin
	actionTSpinSingle
	actionTSpinDouble
	actionTSpinTriple
	actionMiniTSpin
	actionMiniTSpinSingle
	actionMiniTSpinDouble
)

// Indexed by action*
var scoreFactor = [...]int{0, 100, 300, 500, 800, 1, 2, 400, 800, 1200, 1600, 100, 200, 300}

const (
	scoreFactorCombo                          = 50
	scoreFactorSingleLinePerfectClear         = 800
	scoreFactorDoubleLinePerfectClear         = 1200
	scoreFactorTripleLinePerfectClear         = 1800
	scoreFactorQuadPerfectClear               = 2000
	lockdownAllowedManipulations              = 15
	lockdownDelay                     float64 = 0.5
)

// LockdownRule picks one of the rules for when a piece locks down.
type LockdownRule int

// Lock down rules: Extended Placement (default), Infinite Placement, Classic.
const (
	LockdownExtended LockdownRule = iota
	LockdownInfinite
	LockdownClassic
)

// Location and size of the playfield and its border
const (
	playfieldW = 10
	playfieldH = 20
	playfieldX = 18
	playfieldY = 2

	errlogY = playfieldY + playfieldH + 2

	scoreX = 3
	scoreY = 6

	helpX = 52
	helpY = 8

	nextX   = 41
	nextY   = 2
	nextMax = 7

	holdX = 7
	holdY = 2

	centerX = playfieldX + playfieldW // a cell is 2 characters wide
	centerY = playfieldY + playfieldH/2 - 1

	// Pieces spawn North facing on the 21st and 22nd rows, just above the
	// top of the visible playfield.
	startX = 3
	startY = 21

	// At least 3 rows above startY
	bufferZoneY = 24

	// A rotation point marked skip is not tried.
	skip = 99
)

// minos[type][facing] = [x0, y0, x1, y1, x2, y2, x3, y3]; (0, 0) is top left.
var minos = [8][4][8]int{
	{},
	// O
	//    .[][]   .[][]   .[][]   .[][]
	//    .[][]   .[][]   .[][]   .[][]
	{{1, 0, 2, 0, 1, 1, 2, 1}, {1, 0, 2, 0, 1, 1, 2, 1}, {1, 0, 2, 0, 1, 1, 2, 1}, {1, 0, 2, 0, 1, 1, 2, 1}},
	// I
	//    . . . .   . .[] .   . . . .   .[] . .
	//   [][][][]   . .[] .   . . . .   .[] . .
	//    . . . .   . .[] .  [][][][]   .[] . .
	//    . . . .   . .[] .   . . . .   .[] . .
	{{0, 1, 1, 1, 2, 1, 3, 1}, {2, 0, 2, 1, 2, 2, 2, 3}, {0, 2, 1, 2, 2, 2, 3, 2}, {1, 0, 1, 1, 1, 2, 1, 3}},
	// T
	//    .[] .   .[] .   . . .   .[] .
	//   [][][]   .[][]  [][][]  [][] .
	//    . . .   .[] .   .[] .   .[] .
	{{1, 0, 0, 1, 1, 1, 2, 1}, {1, 0, 1, 1, 2, 1, 1, 2}, {0, 1, 1, 1, 2, 1, 1, 2}, {1, 0, 0, 1, 1, 1, 1, 2}},
	// L
	//    . .[]   .[] .   . . .  [][] .
	//   [][][]   .[] .  [][][]   .[] .
	//    . . .   .[][]  [] . .   .[] .
	{{2, 0, 0, 1, 1, 1, 2, 1}, {1, 0, 1, 1, 1, 2, 2, 2}, {0, 1, 1, 1, 2, 1, 0, 2}, {0, 0, 1, 0, 1, 1, 1, 2}},
	// J
	//   [] . .   .[][]   . . .   .[] .
	//   [][][]   .[] .  [][][]   .[] .
	//    . . .   .[] .   . .[]  [][] .
	{{0, 0, 0, 1, 1, 1, 2, 1}, {1, 0, 2, 0, 1, 1, 1, 2}, {0, 1, 1, 1, 2, 1, 2, 2}, {1, 0, 1, 1, 0, 2, 1, 2}},
	// S
	//    .[][]   .[] .   . . .  [] . .
	//   [][] .   .[][]   .[][]  [][] .
	//    . . .   . .[]  [][] .   .[] .
	{{1, 0, 2, 0, 0, 1, 1, 1}, {1, 0, 1, 1, 2, 1, 2, 2}, {1, 1, 2, 1, 0, 2, 1, 2}, {0, 0, 0, 1, 1, 1, 1, 2}},
	// Z
	//   [][] .   . .[]   . . .   .[] .
	//    .[][]   .[][]  [][] .  [][] .
	//    . . .   .[] .   .[][]  [] . .
	{{0, 0, 1, 0, 1, 1, 2, 1}, {2, 0, 1, 1, 2, 1, 1, 2}, {0, 1, 1, 1, 1, 2, 2, 2}, {1, 0, 0, 1, 1, 1, 0, 2}},
}

// lowest[type][facing]: the lowest mino row of the piece's box.
var lowest = [8][4]int{
	{0, 0, 0, 0},
	{1, 1, 1, 1},
	{1, 3, 2, 3},
	{1, 2, 2, 2},
	{1, 2, 2, 2},
	{1, 2, 2, 2},
	{1, 2, 2, 2},
	{1, 2, 2, 2},
}

// Super Rotation System: rshifts[type][facing] holds five rotation points,
// each as [ccwX, ccwY, cwX, cwY]. y grows upwards.
var jlszRShifts = [4][20]int{
	{0, 0, 0, 0, 1, 0, -1, 0, 1, 1, -1, 1, 0, -2, 0, -2, 1, -2, -1, -2},
	{0, 0, 0, 0, 1, 0, 1, 0, 1, -1, 1, -1, 0, 2, 0, 2, 1, 2, 1, 2},
	{0, 0, 0, 0, -1, 0, 1, 0, -1, 1, 1, 1, 0, -2, 0, -2, -1, -2, 1, -2},
	{0, 0, 0, 0, -1, 0, -1, 0, -1, -1, -1, -1, 0, 2, 0, 2, -1, 2, -1, 2},
}

var rshifts = [8][4][20]int{
	{},
	{},
	{
		{0, 0, 0, 0, -1, 0, -2, 0, 2, 0, 1, 0, -1, 2, -2, -1, 2, -1, 1, 2},
		{0, 0, 0, 0, 2, 0, -1, 0, -1, 0, 2, 0, 2, 1, -1, 2, -1, -2, 2, -1},
		{0, 0, 0, 0, 1, 0, 2, 0, -2, 0, -1, 0, 1, -2, 2, 1, -2, 1, -1, -2},
		{0, 0, 0, 0, -2, 0, 1, 0, 1, 0, -2, 0, -2, -1, 1, -2, 1, 2, -2, 1},
	},
	{
		{0, 0, 0, 0, 1, 0, -1, 0, 1, 1, -1, 1, skip, skip, skip, skip, 1, -2, -1, -2},
		{0, 0, 0, 0, 1, 0, 1, 0, 1, -1, 1, -1, 0, 2, 0, 2, 1, 2, 1, 2},
		{0, 0, 0, 0, -1, 0, 1, 0, skip, skip, skip, skip, 0, -2, 0, -2, -1, -2, 1, -2},
		{0, 0, 0, 0, -1, 0, -1, 0, -1, -1, -1, -1, 0, 2, 0, 2, -1, 2, -1, 2},
	},
	jlszRShifts,
	jlszRShifts,
	jlszRShifts,
	jlszRShifts,
}

// The four corner cells of the T piece's box, as sides A, B, C, D:
// tSides[facing] = [ax, ay, bx, by, cx, cy, dx, dy].
//
// T-Spin: sides A and B + (C or D) touch a surface when it locks down, or
// rotation point 5 put it in place. Mini T-Spin: sides C and D + (A or B).
var tSides = [4][8]int{
	{0, 0, 2, 0, 0, 2, 2, 2},
	{2, 0, 2, 2, 0, 0, 0, 2},
	{2, 2, 0, 2, 2, 0, 0, 0},
	{0, 2, 0, 0, 2, 2, 2, 0},
}

const (
	emptyCell    = " ."
	filledCell   = "[]"
	inactiveCell = "_]"
	ghostCell    = "░░"
	dryCell      = "  "
)

var helpLines = [...]string{
	"Move Left       ←",
	"Move Right      →",
	"Rotate Left     z",
	"Rotate Right    x, ↑",
	"Hold            c",
	"Soft Drop       ↓",
	"Hard Drop       Space",
	" ",
	"Pause / Resume  TAB, F1",
	"Refresh Screen  R",
	"Toggle Color    C",
	"Toggle Beep     B",
	"Toggle Help     H",
	"Quit            Q, ESCx2",
}

const (
	esc = "\x1b"
	bel = "\a"

	// ErrlogY is the row below the game where the host saves the cursor.
	ErrlogY = errlogY
	// ExitRow is the row of the line the host writes when the game ends.
	ExitRow = playfieldY + playfieldH + 1
)
