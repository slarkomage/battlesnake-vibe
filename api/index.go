// Package api is the Vercel serverless entry point: every route is rewritten here.
package api

import (
	"net/http"

	"github.com/slarkomage/battlesnake-vibe/engine"
)

func Handler(w http.ResponseWriter, r *http.Request) {
	engine.Handler(w, r)
}
