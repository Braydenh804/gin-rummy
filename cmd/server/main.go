package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"

	"github.com/Braydenh804/gin-rummy/internal/server"
	"github.com/Braydenh804/gin-rummy/internal/store"
)

func main() {
	if os.Getenv("SESSION_SECRET") == "" {
		log.Fatal("SESSION_SECRET is required")
	}
	addr, err := ListenAddr()
	if err != nil {
		log.Fatal(err)
	}
	dbPath := os.Getenv("GAME_DB")
	if dbPath == "" {
		dbPath = "ginrummy.db"
	}
	db, err := store.Open(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := store.Migrate(db); err != nil {
		log.Fatal(err)
	}
	webRoot := os.Getenv("GAME_WEB")
	if webRoot == "" {
		webRoot = "web"
	}
	game, err := server.New(db, webRoot)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, game.Handler()))
}

// ListenAddr is the game process address. It is always loopback.
// PORT selects the port and defaults to 8080.
// GAME_DB is the SQLite path. SESSION_SECRET is the login pepper.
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
