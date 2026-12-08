// Demo API server for the storage platform prototype.
// This is NOT the production server (../../../../server). It serves in-memory
// mock data only, so the prototype can be reviewed without PostgreSQL.
//
// Layering: main (startup) -> handler (HTTP) -> service (logic) -> store (data).
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"winter-demo-api/handler"
	"winter-demo-api/service"
	"winter-demo-api/store"
)

func main() {
	addr := os.Getenv("DEMO_LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18081"
	}

	st := store.New()
	svc := service.New(st)
	h := handler.New(svc)

	server := &http.Server{
		Addr:              addr,
		Handler:           h.Router(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("demo api listening on http://%s (in-memory data, NOT production)", addr)
	log.Printf("try: curl http://%s/healthz", addr)
	if err := server.ListenAndServe(); err != nil && !strings.Contains(err.Error(), "closed") {
		log.Fatal(fmt.Errorf("server error: %w", err))
	}
}
