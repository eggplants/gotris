package gotris

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/replay/*.golden from this implementation")

// replay runs a script on a game with a fake clock and returns what the game
// wrote to the screen, then its final state. The scripts are line based:
//
//	opts seed=N level=N rotation=classic lockdown=RULE theme=T color=0 beep=0 help=0
//	start           start the game (READY and the countdown pass on the fake clock)
//	c N             run command N, as the controller does while the game runs
//	a SECONDS       move the clock
//	r Y MASK        set row Y from ten 0s and 1s
//	p TYPE X Y ROT  put a piece in play
//	fit             fill the rows the current piece lands in, but for its cells
//	z               empty the playfield
//	s ACTION PC     score ACTION, with a perfect clear if PC is 1
//
// After each line the timers that are due fire and the screen is flushed.
func replay(t *testing.T, script []byte) []byte {
	t.Helper()
	h := &fakeHost{}
	o := DefaultOptions()
	var g *Game
	sc := bufio.NewScanner(bytes.NewReader(script))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 0 {
			continue
		}
		num := func(i int) int {
			n, err := strconv.Atoi(f[i])
			if err != nil {
				t.Fatalf("bad line %q: %v", sc.Text(), err)
			}
			return n
		}
		switch f[0] {
		case "opts":
			for _, kv := range f[1:] {
				k, v, _ := strings.Cut(kv, "=")
				switch k {
				case "seed":
					n, _ := strconv.ParseUint(v, 10, 32)
					o.Seed = uint32(n)
				case "level":
					o.StartingLevel, _ = strconv.Atoi(v)
				case "rotation":
					o.ClassicRotation = v == "classic"
				case "lockdown":
					o.LockdownRule = map[string]LockdownRule{"extended": LockdownExtended, "infinite": LockdownInfinite, "classic": LockdownClassic}[v]
				case "theme":
					o.Theme = v
				case "color":
					o.Color = v == "1"
				case "beep":
					o.Beep = v == "1"
				case "help":
					o.ShowHelp = v == "1"
				}
			}
			continue
		case "start":
			g = NewGame(o, h)
			g.Start()
		case "c":
			if g.Running() {
				g.Command(Command(num(1)))
			}
		case "a":
			s, err := strconv.ParseFloat(f[1], 64)
			if err != nil {
				t.Fatalf("bad line %q: %v", sc.Text(), err)
			}
			h.advance(s)
		case "r":
			y := num(1)
			for x, c := range f[2] {
				if c == '1' {
					g.setCell(x, y, pieceZ)
				} else {
					g.setCell(x, y, empty)
				}
			}
		case "p":
			g.placePiece(num(1), num(2), num(3), num(4))
		case "fit":
			ly := g.currentY - g.dropDistance(g.currentX, g.currentY)
			m := minos[g.currentPiece][g.currentRotation]
			var cells [][2]int
			var rows []int
			for i := 0; i < 8; i += 2 {
				c := [2]int{g.currentX + m[i], ly - m[i+1]}
				cells = append(cells, c)
				if !slices.Contains(rows, c[1]) {
					rows = append(rows, c[1])
				}
			}
			for _, row := range rows {
				if row > bufferZoneY {
					continue
				}
				for x := 0; x < playfieldW; x++ {
					if !slices.Contains(cells, [2]int{x, row}) {
						g.setCell(x, row, pieceZ)
					}
				}
			}
		case "z":
			g.freePlayfield(0)
		case "s":
			g.perfectClear = f[2] == "1"
			g.updateScoreOnCompletion(num(1))
		default:
			t.Fatalf("unknown line %q", sc.Text())
		}
		g.RunTimers(h.Now())
		g.FlushScreen()
	}

	var out bytes.Buffer
	out.WriteString(h.output.String())
	out.WriteString("\n---STATE---\n")
	now := strconv.FormatFloat(h.Now(), 'f', -1, 64)
	if !strings.Contains(now, ".") {
		now += ".0" // as Ruby prints a Float
	}
	next := make([]string, len(g.nextQueue))
	for i, p := range g.nextQueue {
		next[i] = strconv.Itoa(p)
	}
	fmt.Fprintf(&out, "score=%d\nlevel=%d\ngoal=%d\nlines=%d\ncombo=%d\nactions=%s\nb2b=%t\nperfect=%t\n",
		g.score, g.level, g.goal, g.linesCompleted, g.comboCounter, g.lastActions, g.b2bSequenceContinues, g.perfectClear)
	fmt.Fprintf(&out, "piece=%d\nx=%d\ny=%d\nrot=%d\nhold=%d\nnext=%s\ngameover=%t\nrunning=%t\nlock=%t\nnow=%s\n",
		g.currentPiece, g.currentX, g.currentY, g.currentRotation, g.holdQueue, strings.Join(next, ","),
		g.gameover, g.running, g.lockPhase, now)
	for y := bufferZoneY; y >= 0; y-- {
		for x := 0; x < playfieldW; x++ {
			out.WriteString(strconv.Itoa(g.cell(x, y)))
		}
		out.WriteString("\n")
	}
	return out.Bytes()
}

// The golden files hold what rbtris drew for the same scripts, byte for
// byte: the escape sequences, the clock and the final state. Run with
// -update to rewrite them from this implementation after a deliberate
// change.
func TestReplay(t *testing.T) {
	scripts, err := filepath.Glob(filepath.Join("testdata", "replay", "*.txt"))
	if err != nil || len(scripts) == 0 {
		t.Fatalf("no scripts: %v", err)
	}
	for _, path := range scripts {
		t.Run(filepath.Base(path), func(t *testing.T) {
			script, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			got := replay(t, script)
			golden := strings.TrimSuffix(path, ".txt") + ".golden"
			if *update {
				if err := os.WriteFile(golden, got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				i := 0
				for i < len(got) && i < len(want) && got[i] == want[i] {
					i++
				}
				t.Errorf("output differs at byte %d of %d:\n got %q\nwant %q",
					i, len(want), excerpt(got, i), excerpt(want, i))
			}
		})
	}
}

func excerpt(b []byte, i int) []byte {
	lo, hi := max(i-40, 0), min(i+40, len(b))
	return b[lo:hi]
}
