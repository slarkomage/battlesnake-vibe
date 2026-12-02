package engine

// Static evaluation: tail-aware multi-source Voronoi territory + length + food.

type Weights struct {
	Area       float64 // per cell of territory difference
	OppArea    float64 // weight of opponents' area
	Trap       float64 // per cell missing when area < length
	OppTrap    float64
	LenDiff    float64 // per length unit of advantage (up to LenCap)
	LenCap     float64
	LenExtra   float64 // per unit beyond cap
	Food       float64 // per step distance to nearest owned food (when hungry/short)
	Health     float64 // per health point
	HazardCell float64 // value of a hazard cell relative to 1
	Starve     float64 // penalty when health cannot reach food
	WantLen    float64 // desired length advantage
	DrawScore  float64
	HeadPress  float64 // bonus per opponent-adjacent cell when longer
	HungerHP   float64 // health below which we actively seek food
}

var DefaultWeights = Weights{
	Area:       10,
	OppArea:    10,
	Trap:       60,
	OppTrap:    40,
	LenDiff:    60,
	LenCap:     4,
	LenExtra:   10,
	Food:       6,
	Health:     0.3,
	HazardCell: 0.3,
	Starve:     400,
	WantLen:    2,
	DrawScore:  -200000,
	HeadPress:  0,
	HungerHP:   40,
}

const (
	WinScore  = 1e7
	LossScore = -1e7
)

type Evaluator struct {
	r      *Rules
	W      Weights
	blockT []int16
	dist   []int16
	owner  []int8
	q1, q2 []int16
	area   [16]float64
	foodD  [16]int
	cost   []int16
	steps  []int16
	bucket [][]int16
}

// foodCost returns the minimal health spent to reach any food from snake i's
// head (hazard aware), or -1. Must be called after voronoi (uses blockT).
func (e *Evaluator) foodCost(s *State, i int) int {
	r := e.r
	if !r.AnyHazard {
		return e.foodD[i]
	}
	for c := range e.cost {
		e.cost[c] = -1
	}
	for b := range e.bucket {
		e.bucket[b] = e.bucket[b][:0]
	}
	h := s.Snakes[i].Body[0]
	maxC := s.Snakes[i].Health + 1
	e.cost[h] = 0
	e.steps[h] = 0
	e.bucket[0] = append(e.bucket[0], h)
	for c := 0; c < maxC && c < len(e.bucket); c++ {
		for j := 0; j < len(e.bucket[c]); j++ {
			cell := e.bucket[c][j]
			if int(e.cost[cell]) != c {
				continue
			}
			if c > 0 && s.Food[cell] {
				return c
			}
			st := e.steps[cell] + 1
			for k := 0; k < 4; k++ {
				nc := r.Nbr[cell][k]
				if nc < 0 || e.blockT[nc] > st {
					continue
				}
				nco := c + 1
				if !s.Food[nc] {
					nco += r.HazardDamage * int(r.Hazard[nc])
				}
				if nco >= len(e.bucket) {
					continue
				}
				if e.cost[nc] < 0 || int(e.cost[nc]) > nco {
					e.cost[nc] = int16(nco)
					e.steps[nc] = st
					e.bucket[nco] = append(e.bucket[nco], nc)
				}
			}
		}
	}
	return -1
}

func NewEvaluator(r *Rules, w Weights) *Evaluator {
	return &Evaluator{r: r, W: w, blockT: make([]int16, r.N), dist: make([]int16, r.N), owner: make([]int8, r.N),
		q1: make([]int16, 0, r.N), q2: make([]int16, 0, r.N),
		cost: make([]int16, r.N), steps: make([]int16, r.N), bucket: make([][]int16, 102)}
}

// voronoi fills e.area and e.foodD for each snake.
func (e *Evaluator) voronoi(s *State) {
	r := e.r
	N := r.N
	for c := 0; c < N; c++ {
		e.blockT[c] = 0
		e.dist[c] = -1
		e.owner[c] = -1
	}
	n := len(s.Snakes)
	for i := 0; i < n; i++ {
		e.area[i] = 0
		e.foodD[i] = -1
		sn := &s.Snakes[i]
		if !sn.Alive {
			continue
		}
		L := len(sn.Body)
		for k := L - 1; k >= 1; k-- {
			t := int16(L - k)
			if r.Constrictor {
				t = 1000
			}
			if t > e.blockT[sn.Body[k]] {
				e.blockT[sn.Body[k]] = t
			}
		}
	}
	cur := e.q1[:0]
	for i := 0; i < n; i++ {
		sn := &s.Snakes[i]
		if !sn.Alive {
			continue
		}
		h := sn.Body[0]
		e.blockT[h] = 1000
		e.dist[h] = 0
		e.owner[h] = int8(i)
		cur = append(cur, h)
	}
	next := e.q2[:0]
	for d := int16(1); len(cur) > 0; d++ {
		next = next[:0]
		for _, c := range cur {
			o := e.owner[c]
			if o < 0 {
				continue
			}
			for k := 0; k < 4; k++ {
				nc := r.Nbr[c][k]
				if nc < 0 || e.blockT[nc] > d {
					continue
				}
				if e.dist[nc] < 0 {
					e.dist[nc] = d
					e.owner[nc] = o
					next = append(next, nc)
				} else if e.dist[nc] == d {
					po := e.owner[nc]
					if po == o || po == -2 {
						continue
					}
					lo, lp := len(s.Snakes[o].Body), len(s.Snakes[po].Body)
					if lo > lp {
						e.owner[nc] = o
					} else if lo == lp {
						e.owner[nc] = -2
					}
				}
			}
		}
		cur, next = next, cur
	}
	e.q1, e.q2 = cur[:0], next[:0]
	hz := e.W.HazardCell
	for c := 0; c < N; c++ {
		o := e.owner[c]
		if o < 0 {
			continue
		}
		v := 1.0
		if r.AnyHazard && r.Hazard[c] > 0 {
			v = hz
		}
		e.area[o] += v
		if s.Food[c] {
			dd := int(e.dist[c])
			if e.foodD[o] < 0 || dd < e.foodD[o] {
				e.foodD[o] = dd
			}
		}
	}
}

// Eval scores state s for snake `me`. Assumes me alive and at least one opponent alive.
func (e *Evaluator) Eval(s *State, me int) float64 {
	e.voronoi(s)
	w := &e.W
	n := len(s.Snakes)
	my := &s.Snakes[me]
	myLen := len(my.Body)
	score := 0.0

	oppArea := 0.0
	nOpp := 0
	maxOppLen := 0
	for i := 0; i < n; i++ {
		if i == me || !s.Snakes[i].Alive {
			continue
		}
		nOpp++
		oa := e.area[i]
		oppArea += oa
		ol := len(s.Snakes[i].Body)
		if ol > maxOppLen {
			maxOppLen = ol
		}
		if oa < float64(ol) {
			score += w.OppTrap * (float64(ol) - oa)
		}
	}
	if nOpp > 0 {
		oppArea /= float64(nOpp)
	}
	myArea := e.area[me]
	score += w.Area*myArea - w.OppArea*oppArea
	if myArea < float64(myLen) {
		score -= w.Trap * (float64(myLen) - myArea)
	}

	if !e.r.Constrictor {
		ld := float64(myLen - maxOppLen)
		if ld > w.LenCap {
			score += w.LenDiff*w.LenCap + w.LenExtra*(ld-w.LenCap)
		} else {
			score += w.LenDiff * ld
		}
		fd := e.foodD[me]
		fc := fd
		if e.r.AnyHazard {
			fc = e.foodCost(s, me)
		}
		hth := w.HungerHP
		hungry := float64(my.Health) < hth || ld < w.WantLen
		if fc >= 0 {
			if hungry {
				urg := 1.0
				if float64(my.Health) < hth {
					urg = 1 + (hth-float64(my.Health))/10
				}
				score -= w.Food * urg * float64(fc)
			}
			if fc >= my.Health {
				score -= w.Starve
			}
		} else if float64(my.Health) < hth {
			score -= w.Starve * (hth - float64(my.Health)) / hth
		}
		score += w.Health * float64(my.Health)
	}
	return score
}
