package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	common "github.com/cerberus-tech/polyrep/examples/workspace/libs/go-common"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"message": common.Greet(name),
		})
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})

	addr := ":8080"
	if v := os.Getenv("PORT"); v != "" {
		addr = ":" + v
	}
	schema := filepath.Join(os.Getenv("POLYREP_ROOT"), "libs", "proto", "dist", "schema.json")
	log.Printf("api listening on %s (schema=%s)", addr, schema)
	log.Fatal(http.ListenAndServe(addr, mux))
}
