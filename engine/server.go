package engine

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Coord struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type APISnake struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Health  int     `json:"health"`
	Body    []Coord `json:"body"`
	Head    Coord   `json:"head"`
	Length  int     `json:"length"`
	Latency string  `json:"latency"`
}

type APIBoard struct {
	Height  int        `json:"height"`
	Width   int        `json:"width"`
	Food    []Coord    `json:"food"`
	Hazards []Coord    `json:"hazards"`
	Snakes  []APISnake `json:"snakes"`
}

type APIGame struct {
	ID      string `json:"id"`
	Ruleset struct {
		Name     string `json:"name"`
		Settings struct {
			HazardDamagePerTurn int `json:"hazardDamagePerTurn"`
		} `json:"settings"`
	} `json:"ruleset"`
	Map     string `json:"map"`
	Timeout int    `json:"timeout"`
}

type GameRequest struct {
	Game  APIGame  `json:"game"`
	Turn  int      `json:"turn"`
	Board APIBoard `json:"board"`
	You   APISnake `json:"you"`
}

var budgetFrac = 0.55
var latencyMargin = 0

func envFloat(name string, dst *float64) {
	if v := os.Getenv(name); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			*dst = f
		}
	}
}

func decide(req *GameRequest, start time.Time) (string, Result) {
	w, h := req.Board.Width, req.Board.Height
	name := req.Game.Ruleset.Name
	dmg := req.Game.Ruleset.Settings.HazardDamagePerTurn
	if dmg == 0 && len(req.Board.Hazards) > 0 {
		dmg = 14
	}
	r := NewRules(w, h, name == "wrapped", name == "constrictor" || name == "wrapped-constrictor", dmg)
	for _, c := range req.Board.Hazards {
		if c.X >= 0 && c.Y >= 0 && c.X < w && c.Y < h {
			r.Hazard[c.Y*w+c.X]++
			r.AnyHazard = true
		}
	}
	st := NewStateBuf(r, len(req.Board.Snakes))
	me := 0
	for i, sn := range req.Board.Snakes {
		if sn.ID == req.You.ID {
			me = i
		}
		s := &st.Snakes[i]
		s.Alive = true
		s.Health = sn.Health
		for _, c := range sn.Body {
			s.Body = append(s.Body, int16(c.Y*w+c.X))
		}
	}
	for _, c := range req.Board.Food {
		st.Food[c.Y*w+c.X] = true
	}
	st.Turn = req.Turn
	timeout := req.Game.Timeout
	if timeout <= 0 {
		timeout = 500
	}
	budget := time.Duration(float64(timeout)*budgetFrac)*time.Millisecond - time.Duration(latencyMargin)*time.Millisecond
	if adaptive {
		budget = adaptiveBudget(req, timeout)
	}
	if budget < 20*time.Millisecond {
		budget = 20 * time.Millisecond
	}
	se := NewSearcher(r, st, me, profiles[modeKey(name, len(req.Board.Snakes), r.AnyHazard)])
	res := se.Run(start.Add(budget))
	return dirNames[res.Move], res
}

var initOnce sync.Once

// Init reads configuration from the environment. Safe to call many times.
func Init() {
	initOnce.Do(func() {
		envFloat("BUDGET_FRAC", &budgetFrac)
		if v := os.Getenv("LATENCY_MS"); v != "" {
			latencyMargin, _ = strconv.Atoi(v)
		}
		loadProfiles()
		adaptive = os.Getenv("ADAPTIVE") != ""
		if v := os.Getenv("NET_MS"); v != "" {
			defaultNetMs, _ = strconv.Atoi(v)
		}
		if v := os.Getenv("SAFETY_MS"); v != "" {
			safetyMs, _ = strconv.Atoi(v)
		}
		quiet = os.Getenv("QUIET") != ""
	})
}

var quiet bool

// Handler serves the whole Battlesnake API (/, /start, /move, /end).
func Handler(wr http.ResponseWriter, r *http.Request) {
	Init()
	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case strings.HasSuffix(path, "/move"):
		start := time.Now()
		var req GameRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(wr, err.Error(), 400)
			return
		}
		mv, res := decide(&req, start)
		recordCompute(req.Game.ID, req.Turn, time.Since(start))
		if !quiet {
			log.Printf("game=%s turn=%d move=%s depth=%d score=%.0f nodes=%d t=%v lat=%s", req.Game.ID, req.Turn, mv, res.Depth, res.Score, res.Nodes, time.Since(start), req.You.Latency)
		}
		wr.Header().Set("Content-Type", "application/json")
		wr.Header().Set("X-Depth", strconv.Itoa(res.Depth))
		wr.Header().Set("X-Nodes", strconv.FormatInt(res.Nodes, 10))
		wr.Header().Set("X-Compute-Ms", strconv.FormatInt(time.Since(start).Milliseconds(), 10))
		json.NewEncoder(wr).Encode(map[string]string{"move": mv})
	case strings.HasSuffix(path, "/start"), strings.HasSuffix(path, "/end"):
		wr.WriteHeader(200)
	default:
		wr.Header().Set("Content-Type", "application/json")
		json.NewEncoder(wr).Encode(map[string]string{
			"apiversion": "1", "author": "slarkomage", "color": "#7b2ff7", "head": "evil", "tail": "bolt", "version": "1.1",
		})
	}
}
