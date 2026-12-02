package engine

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Replays recorded CLI games (SIM_GAMES glob of .jsonl files) and checks that
// our simulator reproduces every snake's body, health and elimination.
func TestSimAgainstRecordedGames(t *testing.T) {
	files, _ := filepath.Glob(os.Getenv("SIM_GAMES"))
	if len(files) == 0 {
		t.Skip("set SIM_GAMES")
	}
	checked := 0
	for _, f := range files {
		fh, _ := os.Open(f)
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		var states []GameRequest
		var game APIGame
		first := true
		for sc.Scan() {
			if first {
				json.Unmarshal(sc.Bytes(), &game)
				first = false
				continue
			}
			var g GameRequest
			if json.Unmarshal(sc.Bytes(), &g) == nil && g.Board.Width > 0 {
				states = append(states, g)
			}
		}
		fh.Close()
		for k := 0; k+1 < len(states); k++ {
			a, b := states[k], states[k+1]
			w, h := a.Board.Width, a.Board.Height
			name := game.Ruleset.Name
			dmg := game.Ruleset.Settings.HazardDamagePerTurn
			r := NewRules(w, h, name == "wrapped", name == "constrictor", dmg)
			for _, c := range a.Board.Hazards {
				r.Hazard[c.Y*w+c.X]++
				r.AnyHazard = true
			}
			st := NewStateBuf(r, len(a.Board.Snakes))
			ids := map[string]int{}
			for i, sn := range a.Board.Snakes {
				ids[sn.ID] = i
				st.Snakes[i].Alive = true
				st.Snakes[i].Health = sn.Health
				for _, c := range sn.Body {
					st.Snakes[i].Body = append(st.Snakes[i].Body, int16(c.Y*w+c.X))
				}
			}
			for _, c := range a.Board.Food {
				st.Food[c.Y*w+c.X] = true
			}
			moves := make([]int8, len(a.Board.Snakes))
			after := map[int]APISnake{}
			for _, sn := range b.Board.Snakes {
				i, ok := ids[sn.ID]
				if !ok {
					continue
				}
				after[i] = sn
				hd := int16(sn.Head.Y*w + sn.Head.X)
				for d := int8(0); d < 4; d++ {
					if r.Nbr[st.Snakes[i].Body[0]][d] == hd {
						moves[i] = d
					}
				}
			}
			// snakes that died: we can't know their move; try all 4^k combos for dead ones
			dead := []int{}
			for i := range a.Board.Snakes {
				if _, ok := after[i]; !ok {
					dead = append(dead, i)
				}
			}
			sim := NewSim(r)
			out := NewStateBuf(r, len(a.Board.Snakes))
			okAny := false
			combos := 1 << (2 * len(dead))
			for cmb := 0; cmb < combos && !okAny; cmb++ {
				for j, i := range dead {
					moves[i] = int8((cmb >> (2 * j)) & 3)
				}
				sim.Step(out, st, moves)
				good := true
				for i := range a.Board.Snakes {
					sn, alive := after[i]
					o := out.Snakes[i]
					if alive != o.Alive {
						good = false
						break
					}
					if !alive {
						continue
					}
					if o.Health != sn.Health || len(o.Body) != len(sn.Body) {
						good = false
						break
					}
					for q, c := range sn.Body {
						if o.Body[q] != int16(c.Y*w+c.X) {
							good = false
						}
					}
				}
				okAny = good
			}
			if !okAny {
				t.Fatalf("%s turn %d: mismatch", f, a.Turn)
			}
			checked++
		}
	}
	t.Logf("checked %d transitions", checked)
}
