package main

import (
	"log"
	"net/http"
	"os"

	"github.com/slarkomage/battlesnake-vibe/engine"
)

func main() {
	engine.Init()
	port := os.Getenv("PORT")
	if port == "" {
		port = "8000"
	}
	log.Printf("listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, http.HandlerFunc(engine.Handler)))
}
