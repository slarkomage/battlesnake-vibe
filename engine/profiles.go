package engine

import (
	_ "embed"
	"encoding/json"
	"log"
	"os"
)

//go:embed weights.json
var weightsJSON []byte

// profiles maps a mode key (duel, standard, royale, constrictor) to weights.
var profiles = map[string]Weights{}

func loadProfiles() {
	raw := map[string]map[string]float64{}
	if err := json.Unmarshal(weightsJSON, &raw); err != nil {
		log.Printf("weights.json: %v", err)
	}
	for _, k := range []string{"duel", "standard", "royale", "constrictor"} {
		w := DefaultWeights
		if m, ok := raw[k]; ok {
			b, _ := json.Marshal(m)
			json.Unmarshal(b, &w)
		}
		if os.Getenv("WEIGHTS") != "" || os.Getenv("WEIGHTS_FILE") != "" {
			loadWeightsEnv(&w)
		}
		profiles[k] = w
	}
}

func modeKey(ruleset string, nsnakes int, hazards bool) string {
	switch {
	case ruleset == "constrictor" || ruleset == "wrapped-constrictor":
		return "constrictor"
	case ruleset == "royale" || hazards:
		return "royale"
	case nsnakes == 2:
		return "duel"
	}
	return "standard"
}
