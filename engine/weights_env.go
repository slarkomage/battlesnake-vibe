package engine

import (
	"os"
	"reflect"
	"strconv"
	"strings"
)

// loadWeightsEnv overrides weights from env vars W_<FieldName>, or a single
// WEIGHTS="Area=10,Trap=60" string. Used for local tuning.
func loadWeightsEnv(w *Weights) {
	v := reflect.ValueOf(w).Elem()
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		if s := os.Getenv("W_" + t.Field(i).Name); s != "" {
			if f, err := strconv.ParseFloat(s, 64); err == nil {
				v.Field(i).SetFloat(f)
			}
		}
	}
	s := os.Getenv("WEIGHTS")
	if f := os.Getenv("WEIGHTS_FILE"); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			s = strings.TrimSpace(string(b))
		}
	}
	if s != "" {
		for _, kv := range strings.Split(s, ",") {
			p := strings.SplitN(kv, "=", 2)
			if len(p) != 2 {
				continue
			}
			if f := v.FieldByName(strings.TrimSpace(p[0])); f.IsValid() {
				if x, err := strconv.ParseFloat(strings.TrimSpace(p[1]), 64); err == nil {
					f.SetFloat(x)
				}
			}
		}
	}
}
