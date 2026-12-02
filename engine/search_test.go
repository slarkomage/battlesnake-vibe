package engine

import (
	"testing"
	"time"
)

// The snake must not walk into a wall or its own body when an escape exists.
func TestAvoidsWall(t *testing.T) {
	r := NewRules(11, 11, false, false, 0)
	st := NewStateBuf(r, 2)
	st.Snakes[0] = Snake{Body: []int16{0*11 + 0, 1*11 + 0, 2*11 + 0}, Health: 90, Alive: true} // head (0,0) neck above
	st.Snakes[1] = Snake{Body: []int16{10*11 + 10, 9*11 + 10, 8*11 + 10}, Health: 90, Alive: true}
	se := NewSearcher(r, st, 0, DefaultWeights)
	res := se.Run(time.Now().Add(50 * time.Millisecond))
	if dirNames[res.Move] != "right" {
		t.Fatalf("expected right, got %s", dirNames[res.Move])
	}
}
