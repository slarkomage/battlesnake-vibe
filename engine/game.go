package engine

// Core game model and a fast, allocation-free simulator of the official
// Battlesnake rules (standard / royale / constrictor / wrapped).

const (
	DirUp = iota
	DirDown
	DirLeft
	DirRight
)

var dirNames = [4]string{"up", "down", "left", "right"}

type Rules struct {
	W, H         int
	N            int
	Wrapped      bool
	Constrictor  bool
	HazardDamage int
	Hazard       []uint8    // hazard stack count per cell
	Nbr          [][4]int16 // neighbour cell per direction, -1 if off board
	AnyHazard    bool
}

func NewRules(w, h int, wrapped, constrictor bool, hazardDamage int) *Rules {
	r := &Rules{W: w, H: h, N: w * h, Wrapped: wrapped, Constrictor: constrictor, HazardDamage: hazardDamage}
	r.Hazard = make([]uint8, r.N)
	r.Nbr = make([][4]int16, r.N)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := y*w + x
			d := [4][2]int{{x, y + 1}, {x, y - 1}, {x - 1, y}, {x + 1, y}}
			for k := 0; k < 4; k++ {
				nx, ny := d[k][0], d[k][1]
				if wrapped {
					nx = (nx + w) % w
					ny = (ny + h) % h
				}
				if nx < 0 || ny < 0 || nx >= w || ny >= h {
					r.Nbr[c][k] = -1
				} else {
					r.Nbr[c][k] = int16(ny*w + nx)
				}
			}
		}
	}
	return r
}

type Snake struct {
	Body   []int16 // head first
	Health int
	Alive  bool
}

func (s *Snake) Len() int { return len(s.Body) }

type State struct {
	Snakes []Snake
	Food   []bool
	Turn   int
}

// NewStatePool allocates a state with buffers big enough for any position.
func NewStateBuf(r *Rules, nsnakes int) *State {
	s := &State{Snakes: make([]Snake, nsnakes), Food: make([]bool, r.N)}
	for i := range s.Snakes {
		s.Snakes[i].Body = make([]int16, 0, r.N+8)
	}
	return s
}

func (dst *State) CopyFrom(src *State) {
	dst.Snakes = dst.Snakes[:len(src.Snakes)]
	for i := range src.Snakes {
		d, s := &dst.Snakes[i], &src.Snakes[i]
		d.Body = append(d.Body[:0], s.Body...)
		d.Health = s.Health
		d.Alive = s.Alive
	}
	copy(dst.Food, src.Food)
	dst.Turn = src.Turn
}

// Sim holds scratch space for stepping.
type Sim struct {
	r     *Rules
	stamp []uint32
	occ   []uint8
	gen   uint32
	dead  []bool
	ate   []int16
}

func NewSim(r *Rules) *Sim {
	return &Sim{r: r, stamp: make([]uint32, r.N), occ: make([]uint8, r.N), dead: make([]bool, 16)}
}

// Step applies one simultaneous move for every snake. moves[i] for dead snakes is ignored.
func (sm *Sim) Step(dst, src *State, moves []int8) {
	r := sm.r
	n := len(src.Snakes)
	dst.Snakes = dst.Snakes[:n]
	copy(dst.Food, src.Food)
	dst.Turn = src.Turn + 1
	for i := 0; i < n; i++ {
		s, d := &src.Snakes[i], &dst.Snakes[i]
		sm.dead[i] = false
		if !s.Alive {
			d.Alive = false
			d.Body = d.Body[:0]
			continue
		}
		nh := r.Nbr[s.Body[0]][moves[i]]
		if nh < 0 {
			d.Alive = false
			d.Body = d.Body[:0]
			continue
		}
		L := len(s.Body)
		d.Body = d.Body[:L]
		d.Body[0] = nh
		copy(d.Body[1:], s.Body[:L-1])
		d.Health = s.Health - 1
		d.Alive = true
	}
	// hazards
	if r.AnyHazard {
		for i := 0; i < n; i++ {
			d := &dst.Snakes[i]
			if !d.Alive {
				continue
			}
			h := d.Body[0]
			if hz := r.Hazard[h]; hz > 0 && !dst.Food[h] {
				d.Health -= r.HazardDamage * int(hz)
				if d.Health < 0 {
					d.Health = 0
				}
			}
		}
	}
	// feeding
	sm.ate = sm.ate[:0]
	for i := 0; i < n; i++ {
		d := &dst.Snakes[i]
		if !d.Alive {
			continue
		}
		h := d.Body[0]
		if dst.Food[h] {
			d.Health = 100
			d.Body = append(d.Body, d.Body[len(d.Body)-1])
			sm.ate = append(sm.ate, h)
		}
	}
	for _, c := range sm.ate {
		dst.Food[c] = false
	}
	if r.Constrictor {
		for i := 0; i < n; i++ {
			d := &dst.Snakes[i]
			if d.Alive {
				d.Health = 100
				L := len(d.Body)
				if L < 2 || d.Body[L-1] != d.Body[L-2] {
					d.Body = append(d.Body, d.Body[L-1])
				}
			}
		}
	}
	// elimination: starvation first
	for i := 0; i < n; i++ {
		d := &dst.Snakes[i]
		if d.Alive && d.Health <= 0 {
			d.Alive = false
			d.Body = d.Body[:0]
		}
	}
	sm.gen++
	g := sm.gen
	for i := 0; i < n; i++ {
		d := &dst.Snakes[i]
		if !d.Alive {
			continue
		}
		for _, c := range d.Body[1:] {
			if sm.stamp[c] != g {
				sm.stamp[c] = g
				sm.occ[c] = 0
			}
			sm.occ[c]++
		}
	}
	for i := 0; i < n; i++ {
		d := &dst.Snakes[i]
		if !d.Alive {
			continue
		}
		h := d.Body[0]
		if sm.stamp[h] == g && sm.occ[h] > 0 {
			sm.dead[i] = true
			continue
		}
		for j := 0; j < n; j++ {
			if j == i {
				continue
			}
			o := &dst.Snakes[j]
			if o.Alive && o.Body[0] == h && len(d.Body) <= len(o.Body) {
				sm.dead[i] = true
				break
			}
		}
	}
	for i := 0; i < n; i++ {
		if sm.dead[i] {
			dst.Snakes[i].Alive = false
			dst.Snakes[i].Body = dst.Snakes[i].Body[:0]
		}
	}
}

// Blocked marks cells that will certainly be occupied next turn (body except moving tails).
func (sm *Sim) markBlocked(s *State) uint32 {
	sm.gen++
	g := sm.gen
	for i := range s.Snakes {
		sn := &s.Snakes[i]
		if !sn.Alive {
			continue
		}
		L := len(sn.Body)
		end := L - 1
		if L >= 2 && sn.Body[L-1] == sn.Body[L-2] {
			end = L // stacked tail stays
		}
		if sm.r.Constrictor {
			end = L
		}
		for _, c := range sn.Body[:end] {
			sm.stamp[c] = g
		}
	}
	return g
}

// SafeMoves returns plausible moves for snake i (not into walls or bodies). If none, returns one move.
func (sm *Sim) SafeMoves(s *State, i int, g uint32, out []int8) []int8 {
	out = out[:0]
	sn := &s.Snakes[i]
	h := sn.Body[0]
	for d := int8(0); d < 4; d++ {
		nc := sm.r.Nbr[h][d]
		if nc < 0 || sm.stamp[nc] == g {
			continue
		}
		out = append(out, d)
	}
	if len(out) == 0 {
		out = append(out, 0)
	}
	return out
}
