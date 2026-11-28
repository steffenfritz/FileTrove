package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os/exec"
	"runtime"
	"time"

	flag "github.com/spf13/pflag"
	_ "github.com/mattn/go-sqlite3"
)

const (
	host = "127.0.0.1"
	port = "9000"
)

func main() {
	dbPath := flag.StringP("db", "d", "", "Path to the FileTrove database file (required)")
	flag.Parse()

	if *dbPath == "" {
		log.Fatal("--db is required: provide the path to a filetrove.db file")
	}

	db, err := sql.Open("sqlite3", fmt.Sprintf("file:%s?mode=ro", *dbPath))
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("connect to database %s: %v", *dbPath, err)
	}

	addr := "http://" + host + ":" + port
	log.Printf("FileTrove Web running at %s", addr)

	srv := newServer(db)

	go func() {
		time.Sleep(500 * time.Millisecond)
		openBrowser(addr)
	}()

	if err := http.ListenAndServe(host+":"+port, srv); err != nil {
		log.Fatalf("server: %v", err)
	}
}

// newServer builds the HTTP handler. Cross-origin protection rejects
// state-changing requests (POST .../open) sent by other websites. The host
// check rejects requests whose Host header is not ours, which defeats DNS
// rebinding.
func newServer(db *sql.DB) http.Handler {
	h := &handler{db: db}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.sessionsHandler)
	mux.HandleFunc("GET /session/{uuid}", h.sessionHandler)
	mux.HandleFunc("GET /session/{uuid}/files", h.filesPartialHandler)
	mux.HandleFunc("GET /session/{uuid}/file/{fileuuid}", h.fileHandler)
	mux.HandleFunc("GET /session/{uuid}/file/{fileuuid}/download", h.fileDownloadHandler)
	mux.HandleFunc("GET /session/{uuid}/dirs", h.dirsHandler)
	mux.HandleFunc("POST /session/{uuid}/file/{fileuuid}/open", h.openHandler)

	return hostCheck(http.NewCrossOriginProtection().Handler(mux))
}

// hostCheck only serves requests addressed to this server on the loopback
// interface. A DNS rebinding attack resolves an attacker's domain to
// 127.0.0.1, but the browser still sends the attacker's domain as Host.
func hostCheck(next http.Handler) http.Handler {
	allowed := map[string]bool{
		"127.0.0.1:" + port: true,
		"localhost:" + port: true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed[r.Host] {
			http.Error(w, "invalid host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func openBrowser(url string) {
	var cmd string
	switch runtime.GOOS {
	case "darwin":
		cmd = "open"
	case "windows":
		cmd = "start"
	default:
		cmd = "xdg-open"
	}
	if err := exec.Command(cmd, url).Start(); err != nil {
		log.Printf("could not open browser: %v", err)
	}
}
