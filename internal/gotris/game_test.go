package gotris

import (
	"slices"
	"strings"
	"testing"
)

// fakeHost has a fake clock: sleeping only moves the clock.
type fakeHost struct {
	t      float64
	output strings.Builder
}

func (h *fakeHost) Now() float64          { return h.t }
func (h *fakeHost) Sleep(seconds float64) { h.t += seconds }
func (h *fakeHost) advance(seconds float64) {
	h.t += seconds
}
func (h *fakeHost) Write(s string) { h.output.WriteString(s) }
func (h *fakeHost) DiscardInput()  {}
func (h *fakeHost) Log(string)     {}

func newTestGame(t *testing.T, seed uint32, edit func(*Options)) (*Game, *fakeHost) {
	t.Helper()
	o := DefaultOptions()
	o.Seed = seed
	if edit != nil {
		edit(&o)
	}
	h := &fakeHost{}
	g := NewGame(o, h)
	g.setup()
	return g, h
}

func fillRow(g *Game, y int, except ...int) {
	for x := 0; x < playfieldW; x++ {
		if slices.Contains(except, x) {
			g.setCell(x, y, empty)
		} else {
			g.setCell(x, y, pieceZ)
		}
	}
}

func fieldEmpty(g *Game) bool {
	for y := 0; y <= bufferZoneY; y++ {
		for x := 0; x < playfieldW; x++ {
			if g.cell(x, y) != empty {
				return false
			}
		}
	}
	return true
}

func check[T comparable](t *testing.T, name string, want, got T) {
	t.Helper()
	if want != got {
		t.Errorf("%s: got %v, want %v", name, got, want)
	}
}

func TestSetup(t *testing.T) {
	g, _ := newTestGame(t, 1, nil)
	if want := []int{2, 4, 6, 5, 3, 7, 1}; !slices.Equal(g.nextQueue, want) {
		t.Errorf("next queue: got %v, want %v", g.nextQueue, want)
	}
	check(t, "level starts at 1", 1, g.level)
	check(t, "goal of level 1", 5, g.goal)
}

// A quad that leaves nothing: quad + perfect clear + hard drop.
func TestQuadPerfectClear(t *testing.T) {
	g, _ := newTestGame(t, 1, nil)
	for y := 0; y < 4; y++ {
		fillRow(g, y, 0)
	}
	g.placePiece(pieceI, -2, 10, east)
	g.Command(HardDrop)
	check(t, "quad score", 800+2000+2*7, g.score)
	check(t, "quad lines", 8, g.linesCompleted)
	check(t, "quad levels up", 2, g.level)
	check(t, "perfect clear", true, g.perfectClear)
	check(t, "field is empty", true, fieldEmpty(g))
	check(t, "quad label", "::Quad:", g.lastActions)
	check(t, "next piece spawned", pieceI, g.currentPiece)
}

// T-Spin Double into a T slot with an overhang at (3, 2).
func TestTSpinDouble(t *testing.T) {
	g, _ := newTestGame(t, 1, nil)
	fillRow(g, 0, 4)
	fillRow(g, 1, 3, 4, 5)
	g.setCell(3, 2, pieceZ)
	g.placePiece(pieceT, 3, 2, east)
	g.Command(RotateCW)
	check(t, "T rotated south", south, g.currentRotation)
	g.Command(HardDrop)
	check(t, "T-Spin Double score", 1200, g.score)
	check(t, "T-Spin Double label", "::T-Spin: Double", g.lastActions)
	check(t, "T-Spin Double lines", 12, g.linesCompleted)
	check(t, "overhang fell to the floor", pieceZ, g.cell(3, 0))
	check(t, "not a perfect clear", false, g.perfectClear)
	check(t, "Back-to-Back sequence started", true, g.b2bSequenceContinues)
}

func TestBackToBackAndCombo(t *testing.T) {
	g, _ := newTestGame(t, 1, nil)
	g.updateScoreOnCompletion(actionQuad)
	check(t, "first quad", 800, g.score)
	g.updateScoreOnCompletion(actionQuad)
	check(t, "Back-to-Back quad with 1 REN at level 2", 800+1600+800+100, g.score)
	check(t, "Back-to-Back label", "1 REN::Quad:::Back-to-Back", g.lastActions)
	g.updateScoreOnCompletion(actionSingle)
	check(t, "single breaks Back-to-Back", false, g.b2bSequenceContinues)
	check(t, "combo counter", 2, g.comboCounter)
	g.updateScoreOnCompletion(actionNone)
	check(t, "no clear ends the combo", -1, g.comboCounter)
	check(t, "REN line cleared", "::Single:", g.lastActions)
}

// The expected actions come from rbtris's what_action, for every piece kind
// that matters (T and not T), T-Spin kind and line count.
func TestWhatAction(t *testing.T) {
	g, _ := newTestGame(t, 1, nil)
	want := map[[2]int][5]int{
		{pieceT, actionNone}:      {actionNone, actionSingle, actionDouble, actionTriple, actionQuad},
		{pieceT, actionTSpin}:     {actionTSpin, actionTSpinSingle, actionTSpinDouble, actionTSpinTriple, actionQuad},
		{pieceT, actionMiniTSpin}: {actionMiniTSpin, actionMiniTSpinSingle, actionMiniTSpinDouble, actionTriple, actionQuad},
		{pieceI, actionNone}:      {actionNone, actionSingle, actionDouble, actionTriple, actionQuad},
		{pieceI, actionTSpin}:     {actionNone, actionSingle, actionDouble, actionTriple, actionQuad},
		{pieceI, actionMiniTSpin}: {actionNone, actionSingle, actionDouble, actionTriple, actionQuad},
	}
	for k, actions := range want {
		g.currentPiece, g.currentTSpin = k[0], k[1]
		for lines, w := range actions {
			if got := g.whatAction(lines); got != w {
				t.Errorf("piece %d, T-Spin %d, %d lines: got action %d, want %d", k[0], k[1], lines, got, w)
			}
		}
	}
}

// Super Rotation System: an I piece against the left wall kicks right.
func TestSuperRotationKicks(t *testing.T) {
	g, _ := newTestGame(t, 1, nil)
	g.placePiece(pieceI, -1, 10, west)
	g.Command(RotateCW)
	check(t, "I kicked off the wall", [3]int{north, 0, 10}, [3]int{g.currentRotation, g.currentX, g.currentY})
}

// Classic rotation does not kick.
func TestClassicRotation(t *testing.T) {
	g, _ := newTestGame(t, 1, func(o *Options) { o.ClassicRotation = true })
	g.placePiece(pieceI, -1, 10, west)
	g.Command(RotateCW)
	check(t, "classic rotation refuses", west, g.currentRotation)
}

// Extended Placement: the 15th move on the floor locks the piece down.
func TestExtendedPlacement(t *testing.T) {
	g, _ := newTestGame(t, 1, nil)
	g.placePiece(pieceO, 3, 1, north)
	g.Command(Left)
	check(t, "lock phase starts on landing", true, g.lockPhase)
	for i := 1; i < lockdownAllowedManipulations; i++ {
		if i%2 == 1 {
			g.Command(Right)
		} else {
			g.Command(Left)
		}
	}
	check(t, "locked after 15 moves", [2]int{pieceO, pieceO}, [2]int{g.cell(3, 0), g.cell(4, 0)})
	check(t, "next piece after lock", pieceI, g.currentPiece)
}

// Timers: a piece falls once per fallSpeed and locks 0.5 s after landing.
func TestTimers(t *testing.T) {
	o := DefaultOptions()
	o.Seed = 1
	h := &fakeHost{}
	g := NewGame(o, h)
	g.Start()
	check(t, "first piece is I", pieceI, g.currentPiece)
	check(t, "piece at spawn", startY, g.currentY)
	h.advance(1.0)
	g.RunTimers(h.Now())
	check(t, "fell one row after 1 s", startY-1, g.currentY)
	g.Command(SoftDrop)
	check(t, "soft drop scores 1", 1, g.score)
	for steps := 0; g.currentY > 1 && steps < 30; steps++ {
		g.Command(SoftDrop)
	}
	check(t, "on the floor", 1, g.currentY)
	h.advance(0.6)
	g.RunTimers(h.Now())
	check(t, "locked by the timer", pieceI, g.cell(3, 0))
	check(t, "next piece is L", pieceL, g.currentPiece)
}

// Block out: a new piece that does not fit ends the game.
func TestBlockOut(t *testing.T) {
	g, _ := newTestGame(t, 1, nil)
	for y := 0; y <= bufferZoneY; y++ {
		fillRow(g, y, 0)
	}
	g.getNext()
	check(t, "block out is game over", [2]bool{true, false}, [2]bool{g.GameOver(), g.Running()})
}

// A piece that kicks above the buffer zone and locks there is a Lock Out,
// not an index out of range.
func TestLockAboveBufferZone(t *testing.T) {
	g, _ := newTestGame(t, 1, nil)
	for y := 0; y <= bufferZoneY; y++ {
		fillRow(g, y, 0)
	}
	g.placePiece(pieceT, 3, bufferZoneY+2, north)
	g.lockPhase = true
	g.lockdown()
	check(t, "lock out is game over", [2]bool{true, false}, [2]bool{g.GameOver(), g.Running()})
}

// Pause hides the queues and stops the timers; Quit waits until resumed.
func TestPause(t *testing.T) {
	o := DefaultOptions()
	o.Seed = 1
	h := &fakeHost{}
	g := NewGame(o, h)
	g.Start()
	g.Command(Pause)
	y := g.currentY
	h.advance(5)
	g.RunTimers(h.Now())
	check(t, "no fall while paused", y, g.currentY)
	g.Command(Quit)
	check(t, "quit is ignored while paused", true, g.Running())
	g.Command(Pause)
	check(t, "resumed", false, g.pause)
	g.Command(Quit)
	check(t, "quit after resume", false, g.Running())
}

func TestNoColor(t *testing.T) {
	o := DefaultOptions()
	o.Seed = 1
	o.Color = false
	h := &fakeHost{}
	g := NewGame(o, h)
	g.Start()
	if strings.Contains(h.output.String(), "38;5;") {
		t.Error("colors drawn with --no-color")
	}
}
