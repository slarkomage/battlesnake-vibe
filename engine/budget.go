package engine

import (
	"strconv"
	"sync"
	"time"
)

// Adaptive time budget: the engine reports our previous response latency
// (network + compute). We remember our compute time per game and derive the
// network overhead, then spend the rest of the timeout minus a safety margin.

var adaptive bool

type gameTiming struct {
	lastCompute time.Duration
	lastTurn    int
	net         float64 // smoothed network overhead in ms (max-biased)
	seen        time.Time
}

var timingMu sync.Mutex
var timings = map[string]*gameTiming{}

func recordCompute(game string, turn int, d time.Duration) {
	timingMu.Lock()
	defer timingMu.Unlock()
	g := timings[game]
	if g == nil {
		g = &gameTiming{net: -1}
		timings[game] = g
	}
	g.lastCompute, g.lastTurn, g.seen = d, turn, time.Now()
	if len(timings) > 200 {
		for k, v := range timings {
			if time.Since(v.seen) > 10*time.Minute {
				delete(timings, k)
			}
		}
	}
}

func adaptiveBudget(req *GameRequest, timeout int) time.Duration {
	timingMu.Lock()
	defer timingMu.Unlock()
	g := timings[req.Game.ID]
	net := float64(defaultNetMs)
	if g != nil {
		if lat, err := strconv.Atoi(req.You.Latency); err == nil && lat > 0 && g.lastTurn == req.Turn-1 {
			obs := float64(lat) - float64(g.lastCompute.Milliseconds())
			if obs < 0 {
				obs = 0
			}
			if g.net < 0 {
				g.net = obs
			} else if obs > g.net {
				g.net = 0.5*g.net + 0.5*obs // react fast to spikes
			} else {
				g.net = 0.9*g.net + 0.1*obs
			}
		}
		if g.net >= 0 {
			net = g.net
		}
	}
	b := float64(timeout) - net*1.25 - float64(safetyMs)
	if max := float64(timeout) * 0.8; b > max {
		b = max
	}
	return time.Duration(b) * time.Millisecond
}

var defaultNetMs = 250
var safetyMs = 60
