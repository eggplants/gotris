package gotris

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Options are the game options, as parsed from the command line.
type Options struct {
	StartingLevel   int
	ClassicRotation bool
	LockdownRule    LockdownRule
	Seed            uint32 // 0 picks a random seed
	Theme           string
	Beep            bool
	Color           bool
	ShowHelp        bool // show the key help on start
	Debug           bool

	// Set by ParseArgs for -h and -V; the game itself does not read them.
	PrintUsage   bool
	PrintVersion bool
}

// DefaultOptions returns the options of a game started with no arguments.
func DefaultOptions() Options {
	return Options{
		StartingLevel: 1,
		LockdownRule:  LockdownExtended,
		Theme:         "standard",
		Beep:          true,
		Color:         true,
		ShowHelp:      true,
	}
}

// Host is what the game needs around it: the clock, sleeps, the screen,
// the input around line-clear animations and the debug log. Times are in
// seconds.
type Host interface {
	Now() float64
	Sleep(seconds float64)
	Write(s string)
	DiscardInput()
	Log(msg string)
}

// Game is the playfield, the pieces, scoring, timers and drawing. Drawing
// goes to a buffer that FlushScreen hands to the host.
//
// shtris runs a ticker, a lock down timer and a key reader as processes
// that signal a controller. Here the ticker and the lock down timer are
// deadlines the host waits on, and STOP/CONT become pause/resume.
type Game struct {
	options         Options
	host            Host
	theme           *theme
	noColor         bool
	beepOn          bool
	helpOn          bool
	lockdownRule    LockdownRule
	classicRotation bool
	startingLevel   int

	seed uint32
	rng  *rng

	buffer    strings.Builder
	field     [bufferZoneY + 1][playfieldW]int
	nextQueue []int
	holdQueue int
	bag       []int

	b2bSequenceContinues bool
	lockPhase            bool
	comboCounter         int
	lastActions          string
	perfectClear         bool
	completedLines       []int

	score               int
	level               int
	goal                int
	linesCompleted      int
	alreadyHold         bool
	running             bool
	manipulationCounter int
	lowestLine          int
	currentTSpin        int
	landsOn             bool
	pause               bool
	gameover            bool
	capture             bool

	currentPiece    int
	currentX        int
	currentY        int
	currentRotation int

	ghostPiece    int
	ghostX        int
	ghostY        int
	ghostRotation int

	// Ticker: drops the piece one row per fallSpeed[tickerLevel].
	tickerLevel     int
	tickerRunning   bool
	tickerRemaining float64
	tickerDeadline  float64

	// Lock down timer
	lockArmed     bool
	lockRunning   bool
	lockRemaining float64
	lockDeadline  float64
}

// NewGame returns a game that has not started yet.
func NewGame(options Options, host Host) *Game {
	g := &Game{
		options:         options,
		host:            host,
		theme:           newTheme(options.Theme),
		noColor:         !options.Color,
		beepOn:          options.Beep,
		helpOn:          options.ShowHelp,
		lockdownRule:    options.LockdownRule,
		classicRotation: options.ClassicRotation,
		startingLevel:   options.StartingLevel,

		seed: options.Seed,

		holdQueue:    empty,
		comboCounter: -1,
		running:      true,
		lowestLine:   startY,
		currentTSpin: actionNone,

		currentPiece:    empty,
		currentX:        startX,
		currentY:        startY,
		currentRotation: north,

		ghostPiece:    empty,
		ghostRotation: north,

		tickerRemaining: fallSpeed[1],
		lockRemaining:   lockdownDelay,
	}
	if g.seed == 0 {
		g.seed = randomSeed()
	}
	g.rng = newRNG(g.seed)
	return g
}

// ---- host interface -------------------------------------------------------

// Running reports whether the game goes on.
func (g *Game) Running() bool { return g.running }

// GameOver reports whether the game ended because the stack topped out.
func (g *Game) GameOver() bool { return g.gameover }

// Capture reports whether keys count: they do not during line-clear
// animations.
func (g *Game) Capture() bool { return g.capture }

// Seed is the seed that deals the pieces.
func (g *Game) Seed() uint32 { return g.seed }

// setup sets up the playfield and the queues without drawing or waiting.
func (g *Game) setup() {
	g.debug("seed: " + strconv.FormatUint(uint64(g.seed), 10))
	g.freePlayfield(0)
	for i := 0; i < nextMax; i++ {
		g.feedNextQueue()
	}
	g.resetLevel()
}

// Start is shtris's init: draw the screen, count down, then deal the first
// piece.
func (g *Game) Start() {
	g.setup()
	g.clearScreen()
	g.redrawScreen()
	g.ready()
	g.wakeupTicker()
	g.captureInput()
	g.redrawPlayfield()
	g.getNext()
	g.FlushScreen()
}

func (g *Game) takeOutput() string {
	out := g.buffer.String()
	g.buffer.Reset()
	return out
}

// Command runs one command, as shtris's controller does.
func (g *Game) Command(cmd Command) {
	if g.pause && cmd != Pause {
		return
	}

	switch cmd {
	case Quit:
		g.quit()
	case Right:
		g.moveRight()
	case Left:
		g.moveLeft()
	case RotateCW:
		g.rotateCW()
	case RotateCCW:
		g.rotateCCW()
	case Fall:
		g.fall()
	case SoftDrop:
		g.softDrop()
	case HardDrop:
		g.hardDrop()
	case Hold:
		g.holdPiece()
	case RefreshScreen:
		g.refreshScreen()
	case ToggleBeep:
		g.toggleBeep()
	case ToggleColor:
		g.toggleColor()
	case ToggleHelp:
		g.toggleHelp()
	case Lockdown:
		g.lockdown()
	case Pause:
		g.togglePause()
	}
}

// NextDeadline returns the time of the next timer event, and false if no
// timer is running.
func (g *Game) NextDeadline() (float64, bool) {
	t := -1.0
	if g.tickerRunning {
		t = g.tickerDeadline
	}
	if g.lockRunning && g.lockArmed && (t < 0 || g.lockDeadline < t) {
		t = g.lockDeadline
	}
	return t, t >= 0
}

// RunTimers fires the timers that are due at now, oldest first.
func (g *Game) RunTimers(now float64) {
	for g.running {
		tick := g.tickerRunning && now >= g.tickerDeadline
		lock := g.lockRunning && g.lockArmed && now >= g.lockDeadline
		if !tick && !lock {
			break
		}

		if lock && (!tick || g.lockDeadline <= g.tickerDeadline) {
			g.lockArmed = false
			g.Command(Lockdown)
		} else {
			g.tickerDeadline = now + fallSpeed[g.tickerSpeedLevel()]
			g.Command(Fall)
		}
	}
}

// cell returns the playfield cell at (x, y); (0, 0) is bottom left.
func (g *Game) cell(x, y int) int {
	return g.field[y][x]
}

func (g *Game) setCell(x, y, typ int) {
	g.field[y][x] = typ
}

// placePiece puts typ in play at (x, y) facing rotation, for tests.
func (g *Game) placePiece(typ, x, y, rotation int) {
	g.currentPiece = typ
	g.currentX = x
	g.currentY = y
	g.currentRotation = rotation
}

// ---- timers ---------------------------------------------------------------

func (g *Game) tickerSpeedLevel() int {
	lv := g.tickerLevel
	if lv < 1 {
		lv = 1
	}
	if lv > LevelMax {
		lv = LevelMax
	}
	return lv
}

func (g *Game) wakeupTicker() {
	if g.tickerRunning {
		return
	}
	g.tickerRunning = true
	g.tickerDeadline = g.host.Now() + g.tickerRemaining
}

func (g *Game) stopTicker() {
	if !g.tickerRunning {
		return
	}
	g.tickerRunning = false
	rem := g.tickerDeadline - g.host.Now()
	if rem < 0 {
		rem = 0.0
	}
	g.tickerRemaining = rem
}

func (g *Game) wakeupLockdownTimer() {
	if g.lockRunning {
		return
	}
	g.lockRunning = true
	g.lockDeadline = g.host.Now() + g.lockRemaining
}

func (g *Game) restartLockdownTimer() {
	g.lockArmed = true
	g.lockRemaining = lockdownDelay
	g.lockDeadline = g.host.Now() + lockdownDelay
}

func (g *Game) stopLockdownTimer() {
	if !g.lockRunning {
		return
	}
	g.lockRunning = false
	rem := g.lockDeadline - g.host.Now()
	if rem < 0 {
		rem = 0.0
	}
	g.lockRemaining = rem
}

func (g *Game) captureInput() {
	g.host.DiscardInput()
	g.capture = true
}

func (g *Game) releaseInput() {
	g.capture = false
}

// ---- drawing primitives ---------------------------------------------------

func (g *Game) putsScreen(s string) {
	g.buffer.WriteString(s)
}

// FlushScreen writes what the game has drawn to the host.
func (g *Game) FlushScreen() {
	if g.buffer.Len() == 0 {
		return
	}
	g.host.Write(g.takeOutput())
}

func (g *Game) xyprint(x, y int, s string) {
	g.buffer.WriteString(esc + "[" + strconv.Itoa(y) + ";" + strconv.Itoa(x) + "H" + s)
}

func (g *Game) clearScreen() {
	g.buffer.WriteString(esc + "[H" + esc + "[2J")
}

func (g *Game) setColor(color string) {
	if g.noColor {
		return
	}
	g.buffer.WriteString(color)
}

func (g *Game) setPieceColor(typ int) {
	g.setColor(g.theme.pieceColor(typ))
}

func (g *Game) setGhostColor(typ int) {
	g.setColor(g.theme.ghostColor(typ))
}

func (g *Game) resetColors() {
	g.buffer.WriteString(esc + "[m")
}

func (g *Game) setBold() {
	g.buffer.WriteString(esc + "[1m")
}

func (g *Game) setUnderline() {
	g.buffer.WriteString(esc + "[4m")
}

func (g *Game) setReverse() {
	g.buffer.WriteString(esc + "[7m")
}

func (g *Game) beep() {
	if !g.beepOn {
		return
	}
	g.buffer.WriteString(bel)
}

func (g *Game) debug(msg string) {
	if !g.options.Debug {
		return
	}
	g.host.Log(msg)
}

// ---- levels and queues ----------------------------------------------------

func (g *Game) resetLevel() {
	g.level = 0
	g.goal = 0
	g.linesCompleted = 0
	for g.level < g.startingLevel {
		g.incrementLevel()
	}
	g.tickerLevel = g.startingLevel
	if !g.tickerRunning {
		g.tickerRemaining = fallSpeed[g.tickerSpeedLevel()]
	}
}

func (g *Game) levelUp() {
	g.incrementLevel()
	if g.level < LevelMax {
		g.tickerLevel++
	}
}

// incrementLevel follows the Variable Goal System: 5 more lines for each
// level.
func (g *Game) incrementLevel() {
	g.level++
	g.goal += g.level * 5
}

func (g *Game) fillBag() {
	g.bag = g.rng.shuffle([]int{pieceO, pieceI, pieceT, pieceL, pieceJ, pieceS, pieceZ})
}

func (g *Game) feedNextQueue() {
	if len(g.bag) == 0 {
		g.fillBag()
	}
	g.nextQueue = append(g.nextQueue, g.bag[0])
	g.bag = g.bag[1:]
}

func (g *Game) getNext() {
	g.generatePiece(g.nextQueue[0])
	if !g.newPieceLocationOK(g.currentX, g.currentY) {
		g.gameoverNow()
	}
	g.showCurrent()

	g.clearNext()
	g.nextQueue = g.nextQueue[1:]
	g.feedNextQueue()
	g.showNext()
}

func (g *Game) holdPiece() {
	// A piece must lock down between holds.
	if g.alreadyHold {
		return
	}
	g.alreadyHold = true

	g.clearCurrent()
	g.clearGhost()

	if g.holdQueue == empty {
		g.holdQueue = g.currentPiece
		g.getNext()
		g.showHold()
		return
	}
	g.clearHold()

	held := g.holdQueue
	g.holdQueue = g.currentPiece
	g.generatePiece(held)
	g.showHold()
}

func (g *Game) generatePiece(typ int) {
	g.currentPiece = typ
	g.currentRotation = north
	g.currentX = startX
	g.currentY = startY + 1 // so that updateLocation sees a new lowest line
	g.lowestLine = g.currentY
	g.landsOn = false
	g.updateLocation(startX, startY, false)

	g.currentTSpin = actionNone
	g.showGhost()
}

// ---- rules ----------------------------------------------------------------

func (g *Game) whatTypeTSpin(posX, posY, rotation, rpoint int) int {
	// Rotation point 5 into the slot is always a full T-Spin.
	if rpoint >= 5 {
		return actionTSpin
	}

	sides := tSides[rotation]
	var touched [4]bool
	for i := 0; i < 4; i++ {
		sx := posX + sides[i*2]
		sy := posY - sides[i*2+1]
		switch {
		case sx < 0 || sx >= playfieldW || sy < 0:
			touched[i] = true
		case sy > bufferZoneY:
			// Above the buffer zone, which has no rows to read.
			touched[i] = false
		default:
			touched[i] = g.field[sy][sx] != empty
		}
	}
	a, b, c, d := touched[0], touched[1], touched[2], touched[3]

	if a && b && (c || d) {
		return actionTSpin
	}
	if c && d && (a || b) {
		return actionMiniTSpin
	}
	return actionNone
}

func (g *Game) newPieceLocationOK(xTest, yTest int) bool {
	m := &minos[g.currentPiece][g.currentRotation]
	for i := 0; i < 8; i += 2 {
		x := xTest + m[i]
		y := yTest - m[i+1]
		if y < 0 || x < 0 || x >= playfieldW {
			return false
		}
		if y <= bufferZoneY && g.field[y][x] != empty {
			return false
		}
	}
	return true
}

func (g *Game) flattenPlayfield() {
	m := &minos[g.currentPiece][g.currentRotation]
	for i := 0; i < 8; i += 2 {
		x := g.currentX + m[i]
		y := g.currentY - m[i+1]
		if y <= bufferZoneY {
			g.field[y][x] = g.currentPiece
		}
	}
}

func (g *Game) lineCompleted(y int) bool {
	for x := 0; x < playfieldW; x++ {
		if g.field[y][x] == empty {
			return false
		}
	}
	return true
}

// processCompleteLines clears the full rows in yMin..yMax and moves the rows
// above down.
func (g *Game) processCompleteLines(yMin, yMax int) {
	g.completedLines = nil
	g.perfectClear = false
	if yMax > bufferZoneY {
		yMax = bufferZoneY // kicks can lift a piece above the buffer zone
	}
	y := yMin
	if y < 0 {
		y = 0
	}
	for ; y <= yMax; y++ {
		if g.lineCompleted(y) {
			g.completedLines = append(g.completedLines, y)
		}
	}
	if len(g.completedLines) == 0 {
		return
	}

	if g.completedLines[0] == 0 {
		g.perfectClear = true
	}

	pending := g.completedLines[1:]
	y = g.completedLines[0]
	yi := y
	for y < bufferZoneY {
		y++
		if len(pending) > 0 && pending[0] == y {
			pending = pending[1:]
			continue
		}
		for x := 0; x < playfieldW; x++ {
			c := g.field[y][x]
			g.field[yi][x] = c
			if c != empty {
				g.perfectClear = false
			}
		}
		yi++
	}
	g.freePlayfield(yi)
}

func (g *Game) whatAction(lines int) int {
	action := actionNone
	switch lines {
	case 1:
		action = actionSingle
	case 2:
		action = actionDouble
	case 3:
		action = actionTriple
	case 4:
		action = actionQuad
	}

	if g.currentPiece == pieceT {
		if g.currentTSpin == actionTSpin {
			switch action {
			case actionSingle:
				action = actionTSpinSingle
			case actionDouble:
				action = actionTSpinDouble
			case actionTriple:
				action = actionTSpinTriple
			case actionNone:
				action = actionTSpin
			}
		} else if g.currentTSpin == actionMiniTSpin {
			switch action {
			case actionSingle:
				action = actionMiniTSpinSingle
			case actionDouble:
				action = actionMiniTSpinDouble
			case actionNone:
				action = actionMiniTSpin
			}
		}
	}
	return action
}

func (g *Game) processFallenPiece() {
	if g.perfectClear {
		g.clearPerfectClear()
	}
	g.flattenPlayfield()

	g.processCompleteLines(g.currentY-4, g.currentY)
	lines := g.completedLines
	action := g.whatAction(len(lines))

	if g.updateScoreOnCompletion(action) {
		g.drawAction(true)
	}

	g.flashCurrent()
	g.FlushScreen()
	g.host.Sleep(0.03)

	g.showCurrent()
	g.drawAction(false)
	g.FlushScreen()

	if action == actionNone || action == actionMiniTSpin || action == actionTSpin {
		return
	}

	g.releaseInput()
	g.beep()

	if g.perfectClear {
		g.flashPerfectClear()
	}
	g.flashLine(lines)
	g.FlushScreen()
	g.host.Sleep(0.045)

	if g.perfectClear {
		g.drawPerfectClear()
	}
	g.clearLine(lines)
	g.FlushScreen()
	g.host.Sleep(0.5)

	g.captureInput()
	g.redrawPlayfield()
	if g.perfectClear {
		g.drawPerfectClear()
	}
}

func (g *Game) updateScoreOnDrop(action, lines int) {
	factor := scoreFactor[action]
	if action == actionHardDrop {
		g.score += factor * lines
	} else {
		g.score += factor
	}

	g.setBold()
	g.setColor(g.theme.score)
	g.xyprint(scoreX+1, scoreY+1, strconv.Itoa(g.score))
	g.resetColors()
}

// updateScoreOnCompletion returns true if the actions shown on the left
// changed.
func (g *Game) updateScoreOnCompletion(action int) bool {
	factor := scoreFactor[action]
	scoreToAdd := 0
	linesToAdd := 0
	updated := false
	label := ""

	// Only a Single, Double or Triple breaks a Back-to-Back sequence.
	switch action {
	case actionSingle:
		label = "::Single:"
	case actionDouble:
		label = "::Double:"
	case actionTriple:
		label = "::Triple:"
	case actionQuad:
		label = "::Quad:"
	case actionMiniTSpin:
		label = "::Mini T-Spin:"
	case actionMiniTSpinSingle:
		label = "::Mini T-Spin: Single"
	case actionMiniTSpinDouble:
		label = "::Mini T-Spin: Double"
	case actionTSpin:
		label = "::T-Spin:"
	case actionTSpinSingle:
		label = "::T-Spin: Single"
	case actionTSpinDouble:
		label = "::T-Spin: Double"
	case actionTSpinTriple:
		label = "::T-Spin: Triple"
	}

	if action != actionNone {
		scoreToAdd = g.level * factor
		linesToAdd = factor / 100
		g.lastActions = label
		updated = true
	}

	if action == actionSingle || action == actionDouble || action == actionTriple {
		g.b2bSequenceContinues = false
	}

	newCombo := g.comboCounter + 1
	if action == actionNone || action == actionMiniTSpin || action == actionTSpin {
		newCombo = -1
	}

	// The first clear of a Back-to-Back sequence gets no bonus.
	if action == actionQuad || action == actionTSpinSingle || action == actionTSpinDouble ||
		action == actionTSpinTriple || action == actionMiniTSpinSingle {
		if g.b2bSequenceContinues {
			scoreToAdd += scoreToAdd / 2
			linesToAdd += linesToAdd / 2
			g.lastActions += "::Back-to-Back"
			updated = true
		}
		g.b2bSequenceContinues = true
	}

	if g.perfectClear {
		switch action {
		case actionSingle:
			scoreToAdd += scoreFactorSingleLinePerfectClear * g.level
		case actionDouble, actionMiniTSpinDouble, actionTSpinDouble:
			scoreToAdd += scoreFactorDoubleLinePerfectClear * g.level
		case actionTriple, actionTSpinTriple:
			scoreToAdd += scoreFactorTripleLinePerfectClear * g.level
		case actionQuad:
			scoreToAdd += scoreFactorQuadPerfectClear * g.level
		}
	}

	if newCombo != g.comboCounter {
		g.comboCounter = newCombo
		// drop the first field (the REN line)
		if i := strings.IndexByte(g.lastActions, ':'); i >= 0 {
			g.lastActions = g.lastActions[i+1:]
		} else {
			g.lastActions = ""
		}
		if g.comboCounter > 0 {
			scoreToAdd += scoreFactorCombo * g.comboCounter * g.level
			g.lastActions = strconv.Itoa(g.comboCounter) + " REN:" + g.lastActions
		} else {
			g.lastActions = ":" + g.lastActions
		}
	}

	g.score += scoreToAdd
	g.linesCompleted += linesToAdd
	if g.linesCompleted >= g.goal {
		g.levelUp()
	}

	g.drawScore()
	return updated
}

func (g *Game) updateLocation(newX, newY int, rotated bool) {
	row := newY - lowest[g.currentPiece][g.currentRotation]
	if row < g.lowestLine {
		// fell below the lowest row reached so far
		g.manipulationCounter = 0
		g.lockPhase = false
		g.lowestLine = row
	}

	if g.perfectClear && newY-4 < playfieldH/2 {
		g.perfectClear = false
		g.clearPerfectClear()
	}

	if !g.newPieceLocationOK(newX, newY-1) {
		if rotated || !g.landsOn {
			g.landsOn = true
			if !g.lockPhase {
				g.wakeupLockdownTimer()
				g.restartLockdownTimer()
				g.lockPhase = true
			} else {
				g.wakeupLockdownTimer()
			}
			// Out of moves: lock down on the first surface touched.
			if !g.canManipulate() {
				g.lockdown()
			}
		}
	} else {
		if g.landsOn {
			g.stopLockdownTimer() // lifted off the surface
		}
		g.landsOn = false
	}

	g.currentX = newX
	g.currentY = newY
}

func (g *Game) onManipulation() {
	switch g.lockdownRule {
	case LockdownInfinite:
		if g.lockPhase {
			g.restartLockdownTimer()
		}
	case LockdownExtended:
		if g.manipulationCounter < lockdownAllowedManipulations {
			g.manipulationCounter++
			if g.manipulationCounter == lockdownAllowedManipulations {
				g.lockdown()
			} else if g.lockPhase {
				g.restartLockdownTimer()
			}
		}
	}
}

func (g *Game) canManipulate() bool {
	return !(g.lockdownRule == LockdownExtended &&
		g.manipulationCounter >= lockdownAllowedManipulations)
}

func (g *Game) movePiece(newX, newY int) bool {
	if !g.newPieceLocationOK(newX, newY) {
		return false
	}
	g.clearCurrent()
	g.updateLocation(newX, newY, false)
	g.updateGhost()
	g.showCurrent()
	return true
}

// lockout reports a Lock Out: the whole piece locked above the visible
// playfield.
func (g *Game) lockout() bool {
	m := &minos[g.currentPiece][g.currentRotation]
	for i := 0; i < 8; i += 2 {
		if g.currentY-m[i+1] < playfieldH {
			return false
		}
	}
	return true
}

func (g *Game) lockdown() {
	if !g.lockPhase {
		return
	}
	if g.newPieceLocationOK(g.currentX, g.currentY-1) {
		return
	}

	g.lockPhase = false

	g.stopTicker()
	g.stopLockdownTimer()

	g.processFallenPiece()

	if g.lockout() {
		g.gameoverNow()
		return
	}

	g.getNext()
	if g.alreadyHold {
		g.alreadyHold = false
		g.showHold()
	}

	g.wakeupTicker()
}

func (g *Game) togglePause() {
	if g.pause {
		g.releaseInput()
		g.ready()
		g.captureInput()

		g.redrawPlayfield()
		g.showGhost()
		g.showCurrent()
		g.showNext()
		g.showHold()
		g.pause = false
		g.wakeupTicker()
		if g.lockPhase {
			g.wakeupLockdownTimer()
		}
		return
	}

	g.stopTicker()
	if g.lockPhase {
		g.stopLockdownTimer()
	}
	g.drawPause()
	g.clearNext()
	g.clearHold()
	g.pause = true
}

func (g *Game) rotateClassic(direction int) bool {
	oldRotation := g.currentRotation
	newRotation := (oldRotation + direction + 4) % 4
	g.currentRotation = newRotation
	if g.newPieceLocationOK(g.currentX, g.currentY) {
		if g.currentPiece == pieceT {
			g.currentTSpin = g.whatTypeTSpin(g.currentX, g.currentY, newRotation, 0)
		}
		g.currentRotation = oldRotation
		g.clearCurrent()
		g.currentRotation = newRotation
		g.updateGhost()
		g.showCurrent()
		return true
	}
	g.currentRotation = oldRotation
	return false
}

func (g *Game) rotateSuper(direction int) bool {
	oldRotation := g.currentRotation
	newRotation := (oldRotation + direction + 4) % 4
	g.currentRotation = newRotation

	shifts := &rshifts[g.currentPiece][oldRotation]
	offset := 0
	if direction == 1 {
		offset = 2
	}
	for point := 0; point < 5; point++ {
		sx := shifts[point*4+offset]
		sy := shifts[point*4+offset+1]
		if sx == skip {
			continue
		}
		newX := g.currentX + sx
		newY := g.currentY + sy
		if g.newPieceLocationOK(newX, newY) {
			if g.currentPiece == pieceT {
				g.currentTSpin = g.whatTypeTSpin(newX, newY, newRotation, point+1)
			}
			g.currentRotation = oldRotation
			g.clearCurrent()
			g.currentRotation = newRotation
			g.updateLocation(newX, newY, true)
			g.updateGhost()
			g.showCurrent()
			return true
		}
	}

	g.currentRotation = oldRotation
	return false
}

func (g *Game) rotate(direction int) bool {
	if g.classicRotation {
		return g.rotateClassic(direction)
	}
	return g.rotateSuper(direction)
}

func (g *Game) moveRight() {
	if !g.canManipulate() {
		return
	}
	if g.movePiece(g.currentX+1, g.currentY) {
		g.onManipulation()
	}
}

func (g *Game) moveLeft() {
	if !g.canManipulate() {
		return
	}
	if g.movePiece(g.currentX-1, g.currentY) {
		g.onManipulation()
	}
}

func (g *Game) rotateCW() {
	if !g.canManipulate() {
		return
	}
	if g.rotate(1) {
		g.onManipulation()
	}
}

func (g *Game) rotateCCW() {
	if !g.canManipulate() {
		return
	}
	if g.rotate(-1) {
		g.onManipulation()
	}
}

func (g *Game) fall() {
	g.movePiece(g.currentX, g.currentY-1)
}

func (g *Game) softDrop() {
	if g.movePiece(g.currentX, g.currentY-1) {
		g.updateScoreOnDrop(actionSoftDrop, 0)
	}
}

// dropDistance returns the rows the piece at (x, y) can fall.
func (g *Game) dropDistance(x, y int) int {
	steps := 1
	for g.newPieceLocationOK(x, y-steps) {
		steps++
	}
	return steps - 1
}

func (g *Game) hardDrop() {
	steps := g.dropDistance(g.currentX, g.currentY)
	g.updateScoreOnDrop(actionHardDrop, steps)
	g.movePiece(g.currentX, g.currentY-steps)
	g.lockdown() // a hard drop locks down at once
}

// ---- drawing --------------------------------------------------------------

func (g *Game) redrawPlayfield() {
	last := -1
	for y := 0; y < playfieldH; y++ {
		g.xyprint(playfieldX, playfieldY+playfieldH-y-1, "")
		for x := 0; x < playfieldW; x++ {
			c := g.field[y][x]
			if c != last {
				last = c
				g.setPieceColor(c)
			}
			if c == empty {
				g.putsScreen(emptyCell)
			} else {
				g.putsScreen(filledCell)
			}
		}
	}
	g.resetColors()
}

// drawPiece draws a piece at screen position (posX, posY).
func (g *Game) drawPiece(posX, posY, typ, rotation int, content string) {
	m := &minos[typ][rotation]
	for i := 0; i < 8; i += 2 {
		g.xyprint(posX+m[i]*2, posY+m[i+1], content)
	}
}

// drawPlayfieldPiece draws a piece at playfield position (posX, posY),
// clipped to the field.
func (g *Game) drawPlayfieldPiece(posX, posY, typ, rotation int, content string) {
	m := &minos[typ][rotation]
	for i := 0; i < 8; i += 2 {
		x := posX + m[i]
		y := playfieldH - 1 - posY + m[i+1]
		if y >= 0 && y < playfieldH && x >= 0 && x < playfieldW {
			g.xyprint(playfieldX+x*2, playfieldY+y, content)
		}
	}
}

func (g *Game) showCurrent() {
	g.setPieceColor(g.currentPiece)
	g.drawPlayfieldPiece(g.currentX, g.currentY, g.currentPiece, g.currentRotation, filledCell)
	g.resetColors()
}

func (g *Game) flashCurrent() {
	g.setReverse()
	g.setColor(g.theme.flash)
	g.drawPlayfieldPiece(g.currentX, g.currentY, g.currentPiece, g.currentRotation, dryCell)
	g.resetColors()
}

func (g *Game) clearCurrent() {
	g.drawPlayfieldPiece(g.currentX, g.currentY, g.currentPiece, g.currentRotation, emptyCell)
}

// showGhost draws the ghost under the current piece.
func (g *Game) showGhost() {
	g.showGhostAt(g.currentY - g.dropDistance(g.currentX, g.currentY))
}

// showGhostAt draws the ghost at row y, which skips the drop search.
func (g *Game) showGhostAt(y int) {
	g.ghostY = y
	g.ghostPiece = g.currentPiece
	g.ghostX = g.currentX
	g.ghostRotation = g.currentRotation

	g.setGhostColor(g.currentPiece)
	g.drawPlayfieldPiece(g.ghostX, g.ghostY, g.ghostPiece, g.ghostRotation, ghostCell)
	g.resetColors()
}

func (g *Game) clearGhost() {
	if g.ghostPiece == empty {
		return
	}
	g.drawPlayfieldPiece(g.ghostX, g.ghostY, g.ghostPiece, g.ghostRotation, emptyCell)
}

func (g *Game) updateGhost() {
	newY := g.currentY - g.dropDistance(g.currentX, g.currentY)
	if g.ghostX == g.currentX && g.ghostY == newY &&
		g.ghostPiece == g.currentPiece && g.ghostRotation == g.currentRotation {
		return
	}

	g.clearGhost()
	g.showGhostAt(newY)
}

func (g *Game) flashLine(lines []int) {
	g.setReverse()
	g.setUnderline()
	g.setColor(g.theme.flash)
	line := strings.Repeat(dryCell, playfieldW)
	for _, l := range lines {
		g.xyprint(playfieldX, playfieldY+playfieldH-1-l, line)
	}
	g.resetColors()
}

func (g *Game) clearLine(lines []int) {
	g.setPieceColor(empty)
	line := strings.Repeat(emptyCell, playfieldW)
	for _, l := range lines {
		g.xyprint(playfieldX, playfieldY+playfieldH-1-l, line)
	}
	g.resetColors()
}

func (g *Game) showNext() {
	y := nextY
	for _, typ := range g.nextQueue {
		g.setPieceColor(typ)
		g.drawPiece(nextX, y, typ, north, filledCell)
		y += 3
	}
	g.resetColors()
}

func (g *Game) clearNext() {
	y := nextY
	for _, typ := range g.nextQueue {
		g.drawPiece(nextX, y, typ, north, "  ")
		y += 3
	}
}

func (g *Game) showHold() {
	if g.holdQueue == empty {
		return
	}
	if g.alreadyHold {
		g.setColor(g.theme.hold)
		g.drawPiece(holdX, holdY, g.holdQueue, north, inactiveCell)
	} else {
		g.setPieceColor(g.holdQueue)
		g.drawPiece(holdX, holdY, g.holdQueue, north, filledCell)
	}
	g.resetColors()
}

func (g *Game) clearHold() {
	if g.holdQueue == empty {
		return
	}
	g.drawPiece(holdX, holdY, g.holdQueue, north, "  ")
}

func (g *Game) drawScoreboard() {
	g.setBold()
	g.setColor(g.theme.score)
	g.xyprint(scoreX, scoreY, "│SCORE:")
	g.xyprint(scoreX, scoreY+1, "│")
	g.xyprint(scoreX, scoreY+2, "│")
	g.xyprint(scoreX, scoreY+3, "│LINES")
	g.xyprint(scoreX, scoreY+4, "│LEVEL")
	g.xyprint(scoreX, scoreY+5, "│GOAL")
	g.resetColors()
}

func (g *Game) drawScore() {
	g.setBold()
	g.setColor(g.theme.score)
	g.xyprint(scoreX+1, scoreY+1, strconv.Itoa(g.score))
	g.xyprint(scoreX+8, scoreY+3, fmt.Sprintf("%4d", g.linesCompleted))
	g.xyprint(scoreX+8, scoreY+4, fmt.Sprintf("%4d", g.level))
	g.xyprint(scoreX+8, scoreY+5, fmt.Sprintf("%4d", g.goal))
	g.resetColors()
}

// drawAction shows lastActions: REN, blank, action, sub action, blank,
// Back-to-Back.
func (g *Game) drawAction(flash bool) {
	g.setBold()
	g.setColor(g.theme.score)
	fields := strings.Split(g.lastActions, ":")
	for i := 0; i < 6; i++ {
		text := ""
		if i < len(fields) {
			text = fields[i]
		}
		if flash {
			text = strings.Repeat("█", utf8.RuneCountInString(text))
		}
		// %-13s pads to 13 characters, not bytes, as Ruby's ljust does.
		g.xyprint(scoreX, scoreY+7+i, fmt.Sprintf("%-13s", " "+text))
	}
	g.resetColors()
}

func (g *Game) drawBorder() {
	g.setBold()
	g.setColor(g.theme.border)
	x1 := playfieldX - 1
	x2 := playfieldX + playfieldW*2
	y1 := playfieldY - 1
	y2 := playfieldY + playfieldH

	for i := 0; i < playfieldH; i++ {
		g.xyprint(x1, playfieldY+i, "│")
		g.xyprint(x2, playfieldY+i, "│")
	}
	for i := 0; i < playfieldW; i++ {
		x := playfieldX + i*2
		g.xyprint(x, y1, "──")
		g.xyprint(x, y2, "──")
	}
	g.xyprint(x1, y1, "┌")
	g.xyprint(x2, y1, "┐")
	g.xyprint(x1, y2, "└")
	g.xyprint(x2, y2, "┘")
	g.resetColors()
}

func (g *Game) drawHelp() {
	g.setBold()
	g.setColor(g.theme.help)
	y := helpY
	for _, line := range helpLines {
		if g.helpOn {
			g.xyprint(helpX, y, line)
		} else {
			g.xyprint(helpX, y, strings.Repeat(" ", utf8.RuneCountInString(line)))
		}
		y++
	}
	g.resetColors()
}

func (g *Game) drawPause() {
	line := strings.Repeat("  ", playfieldW)
	for y := 0; y < playfieldH; y++ {
		g.xyprint(playfieldX, playfieldY+y, line)
	}
	g.setBold()
	g.xyprint(centerX-3, centerY, "PAUSE")
	g.resetColors()
}

func (g *Game) flashPerfectClear() {
	g.setReverse()
	g.drawPerfectClear()
}

func (g *Game) drawPerfectClear() {
	g.setBold()
	g.xyprint(centerX-3, centerY, "PERFECT")
	g.xyprint(centerX-2, centerY+1, "CLEAR")
	g.resetColors()
}

func (g *Game) clearPerfectClear() {
	line := strings.Repeat(emptyCell, playfieldW)
	g.xyprint(playfieldX, centerY, line)
	g.xyprint(playfieldX, centerY+1, line)
}

func (g *Game) refreshScreen() {
	g.clearScreen()
	g.redrawScreen()
}

func (g *Game) redrawScreen() {
	g.drawHelp() // first: help is the lowest layer
	g.showNext()
	g.showHold()
	g.drawScoreboard()
	g.drawScore()
	g.drawAction(false)
	g.drawBorder()
	g.redrawPlayfield()
	if g.currentPiece == empty {
		return
	}
	g.showGhost()
	g.showCurrent()
}

func (g *Game) toggleHelp() {
	g.helpOn = !g.helpOn
	g.drawHelp()
}

func (g *Game) toggleBeep() {
	g.beepOn = !g.beepOn
	g.beep()
}

func (g *Game) toggleColor() {
	g.noColor = !g.noColor
	g.redrawScreen()
}

func (g *Game) gameoverNow() {
	g.gameover = true
	g.quit()
}

func (g *Game) quit() {
	g.running = false
	g.xyprint(centerX-5, centerY, "Game Over!")
	g.FlushScreen()
}

func (g *Game) freePlayfield(from int) {
	for y := from; y <= bufferZoneY; y++ {
		for x := 0; x < playfieldW; x++ {
			g.field[y][x] = empty
		}
	}
}

// ready shows "READY" for a second, then counts down from 3.
func (g *Game) ready() {
	g.xyprint(centerX-3, centerY, "READY")
	g.FlushScreen()
	g.host.Sleep(1.0)
	for i := 3; i > 0; i-- {
		g.xyprint(centerX-1, centerY+1, strconv.Itoa(i))
		g.FlushScreen()
		g.host.Sleep(1.0)
	}
}
