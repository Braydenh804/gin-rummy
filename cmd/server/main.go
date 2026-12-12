package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
)

func main() {
	addr, err := ListenAddr()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, newMux()))
}

// ListenAddr is the game process address. It is always loopback.
// PORT selects the port and defaults to 8080.
// GAME_DB is the SQLite path, read when a later wave opens the database.
// SESSION_SECRET is the login pepper, read when a later wave issues cookies.
func ListenAddr() (string, error) {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 0 || n > 65535 {
		return "", fmt.Errorf("PORT must be a number from 0 to 65535")
	}
	return net.JoinHostPort("127.0.0.1", port), nil
}

func newMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	return mux
}
