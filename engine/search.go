package engine

import (
	"math"
	"sort"
	"time"
)

// Paranoid simultaneous-move alpha-beta with iterative deepening.
// Each ply = all snakes move once. Our move is chosen first (max), then the
// searched opponents choose a joint reply (min) knowing it.

const MaxPly = 64

type Searcher struct {
	r        *Rules
	sim      *Sim
	ev       *Evaluator
	pool     []*State
	me       int
	rel      []int
	greedy   []int
	deadline time.Time
	nodes    int64
	abort    bool
	moves    [MaxPly + 2][]int8
	myMv     [MaxPly + 2][]int8
	oppMv    [MaxPly + 2][][]int8
	killer   [MaxPly + 2]int8
	oppKill  [MaxPly + 2][16]int8
	idx      [MaxPly + 2][]int
	relBuf   [MaxPly + 2][]int
	nsnakes  int
	duel     bool
	MaxDepth int
}

func NewSearcher(r *Rules, root *State, me int, w Weights) *Searcher {
	n := len(root.Snakes)
	s := &Searcher{r: r, sim: NewSim(r), ev: NewEvaluator(r, w), me: me, nsnakes: n, MaxDepth: MaxPly - 1}
	s.pool = make([]*State, MaxPly+2)
	for i := range s.pool {
		s.pool[i] = NewStateBuf(r, n)
	}
	s.pool[0].CopyFrom(root)
	for p := 0; p < MaxPly+2; p++ {
		s.moves[p] = make([]int8, n)
		s.myMv[p] = make([]int8, 0, 4)
		s.oppMv[p] = make([][]int8, n)
		for i := range s.oppMv[p] {
			s.oppMv[p][i] = make([]int8, 0, 4)
		}
		s.idx[p] = make([]int, n)
		s.relBuf[p] = make([]int, 0, n)
		s.killer[p] = -1
		for i := range s.oppKill[p] {
			s.oppKill[p][i] = -1
		}
	}
	// choose relevant opponents
	head := root.Snakes[me].Body[0]
	type od struct{ i, d int }
	var ops []od
	for i := range root.Snakes {
		if i == me || !root.Snakes[i].Alive {
			continue
		}
		ops = append(ops, od{i, r.dist(head, root.Snakes[i].Body[0])})
	}
	sort.Slice(ops, func(a, b int) bool { return ops[a].d < ops[b].d })
	s.duel = len(ops) == 1
	for k, o := range ops {
		if k < 2 && (k == 0 || o.d <= 7) {
			s.rel = append(s.rel, o.i)
		} else {
			s.greedy = append(s.greedy, o.i)
		}
	}
	return s
}

func (r *Rules) dist(a, b int16) int {
	ax, ay := int(a)%r.W, int(a)/r.W
	bx, by := int(b)%r.W, int(b)/r.W
	dx, dy := ax-bx, ay-by
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if r.Wrapped {
		if r.W-dx < dx {
			dx = r.W - dx
		}
		if r.H-dy < dy {
			dy = r.H - dy
		}
	}
	return dx + dy
}

func (se *Searcher) terminal(s *State, p int) (float64, bool) {
	meAlive := s.Snakes[se.me].Alive
	opp := 0
	for i := range s.Snakes {
		if i != se.me && s.Snakes[i].Alive {
			opp++
		}
	}
	if !meAlive {
		if opp == 0 {
			return se.ev.W.DrawScore + float64(p)*1000, true
		}
		return LossScore + float64(p)*1000, true
	}
	if opp == 0 {
		return WinScore - float64(p)*1000, true
	}
	return 0, false
}

func (se *Searcher) greedyMove(s *State, i int, g uint32) int8 {
	sn := &s.Snakes[i]
	h := sn.Body[0]
	best, bestScore := int8(0), -1
	for d := int8(0); d < 4; d++ {
		nc := se.r.Nbr[h][d]
		if nc < 0 || se.sim.stamp[nc] == g {
			continue
		}
		free := 0
		for k := 0; k < 4; k++ {
			c2 := se.r.Nbr[nc][k]
			if c2 >= 0 && se.sim.stamp[c2] != g {
				free++
			}
		}
		sc := free * 10
		if s.Food[nc] && sn.Health < 50 {
			sc += 25
		}
		if sc > bestScore {
			bestScore, best = sc, d
		}
	}
	return best
}

func (se *Searcher) search(p, depth int, alpha, beta float64) float64 {
	s := se.pool[p]
	if v, ok := se.terminal(s, p); ok {
		return v
	}
	if depth == 0 || p >= MaxPly {
		return se.ev.Eval(s, se.me)
	}
	se.nodes++
	if se.nodes&127 == 0 && time.Now().After(se.deadline) {
		se.abort = true
		return 0
	}
	g := se.sim.markBlocked(s)
	my := se.sim.SafeMoves(s, se.me, g, se.myMv[p])
	se.myMv[p] = my
	if k := se.killer[p]; k >= 0 {
		for j := 1; j < len(my); j++ {
			if my[j] == k {
				my[0], my[j] = my[j], my[0]
				break
			}
		}
	}
	mv := se.moves[p]
	relAlive := se.relBuf[p][:0]
	for _, o := range se.rel {
		if s.Snakes[o].Alive {
			om := se.sim.SafeMoves(s, o, g, se.oppMv[p][o])
			if k := se.oppKill[p][o]; k >= 0 {
				for j := 1; j < len(om); j++ {
					if om[j] == k {
						om[0], om[j] = om[j], om[0]
						break
					}
				}
			}
			se.oppMv[p][o] = om
			relAlive = append(relAlive, o)
		}
	}
	se.relBuf[p] = relAlive
	for _, o := range se.greedy {
		if s.Snakes[o].Alive {
			mv[o] = se.greedyMove(s, o, g)
		}
	}
	idx := se.idx[p]
	best := math.Inf(-1)
	for _, m := range my {
		mv[se.me] = m
		worst := math.Inf(1)
		for _, o := range relAlive {
			idx[o] = 0
		}
		for {
			for _, o := range relAlive {
				mv[o] = se.oppMv[p][o][idx[o]]
			}
			se.sim.Step(se.pool[p+1], s, mv)
			a := alpha
			if best > a {
				a = best
			}
			b := beta
			if worst < b {
				b = worst
			}
			v := se.search(p+1, depth-1, a, b)
			if se.abort {
				return 0
			}
			if v < worst {
				worst = v
				for _, o := range relAlive {
					se.oppKill[p][o] = mv[o]
				}
			}
			if worst <= a {
				break
			}
			// advance combination
			k := 0
			for k < len(relAlive) {
				o := relAlive[k]
				idx[o]++
				if idx[o] < len(se.oppMv[p][o]) {
					break
				}
				idx[o] = 0
				k++
			}
			if k == len(relAlive) {
				break
			}
		}
		if worst > best {
			best = worst
			se.killer[p] = m
		}
		if best >= beta {
			break
		}
	}
	return best
}

type Result struct {
	Move  int8
	Score float64
	Depth int
	Nodes int64
}

func (se *Searcher) Run(deadline time.Time) Result {
	se.deadline = deadline
	root := se.pool[0]
	g := se.sim.markBlocked(root)
	rootMoves := append([]int8(nil), se.sim.SafeMoves(root, se.me, g, nil)...)
	// if no safe move at all, try any in-bounds move
	res := Result{Move: rootMoves[0], Score: math.Inf(-1)}
	if len(rootMoves) == 1 {
		res.Depth = 0
		// still search a bit for score but not necessary
		return res
	}
	scores := make([]float64, len(rootMoves))
	for depth := 1; depth <= se.MaxDepth; depth++ {
		bestIdx := -1
		best := math.Inf(-1)
		for i, m := range rootMoves {
			v := se.rootMove(m, depth, best)
			if se.abort {
				break
			}
			scores[i] = v
			if v > best {
				best, bestIdx = v, i
			}
		}
		if se.abort {
			// accept a partially searched iteration only if its first move (the
			// previous best) was fully searched and something else beat it.
			if bestIdx > 0 {
				res.Move, res.Score = rootMoves[bestIdx], best
			}
			break
		}
		res = Result{Move: rootMoves[bestIdx], Score: best, Depth: depth}
		// move best to front
		rootMoves[0], rootMoves[bestIdx] = rootMoves[bestIdx], rootMoves[0]
		if best > WinScore/2 || best < LossScore/2 {
			// decided: all moves lose or we found a forced win
			if best > WinScore/2 {
				break
			}
			// all lose: deeper won't find a non-losing move in paranoid model, keep
			// longest survival (already encoded)
			if depth >= 3 {
				break
			}
		}
	}
	res.Nodes = se.nodes
	return res
}

// rootMove evaluates our move m at the root with the given depth.
func (se *Searcher) rootMove(m int8, depth int, alpha float64) float64 {
	// emulate one max-node with a single move
	saved := se.myMv[0]
	p := 0
	s := se.pool[p]
	g := se.sim.markBlocked(s)
	mv := se.moves[p]
	var relAlive []int
	for _, o := range se.rel {
		if s.Snakes[o].Alive {
			se.oppMv[p][o] = se.sim.SafeMoves(s, o, g, se.oppMv[p][o])
			if k := se.oppKill[p][o]; k >= 0 {
				om := se.oppMv[p][o]
				for j := 1; j < len(om); j++ {
					if om[j] == k {
						om[0], om[j] = om[j], om[0]
						break
					}
				}
			}
			relAlive = append(relAlive, o)
		}
	}
	for _, o := range se.greedy {
		if s.Snakes[o].Alive {
			mv[o] = se.greedyMove(s, o, g)
		}
	}
	_ = saved
	idx := se.idx[p]
	for _, o := range relAlive {
		idx[o] = 0
	}
	mv[se.me] = m
	worst := math.Inf(1)
	for {
		for _, o := range relAlive {
			mv[o] = se.oppMv[p][o][idx[o]]
		}
		se.sim.Step(se.pool[p+1], s, mv)
		v := se.search(p+1, depth-1, alpha, worst)
		if se.abort {
			return 0
		}
		if v < worst {
			worst = v
			for _, o := range relAlive {
				se.oppKill[p][o] = mv[o]
			}
		}
		if worst <= alpha {
			break
		}
		k := 0
		for k < len(relAlive) {
			o := relAlive[k]
			idx[o]++
			if idx[o] < len(se.oppMv[p][o]) {
				break
			}
			idx[o] = 0
			k++
		}
		if k == len(relAlive) {
			break
		}
	}
	return worst
}
