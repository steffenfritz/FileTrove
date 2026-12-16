package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	ft "github.com/steffenfritz/FileTrove"
)

// newTestServer returns the web handler on a fresh database holding one
// file (fileuuid "f1") in session "s1". The file's content is "evidence".
func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	dir := t.TempDir()
	if err := ft.CreateFileTroveDB(dir, "test", "2026-11-28"); err != nil {
		t.Fatalf("create db: %v", err)
	}
	db, err := sql.Open("sqlite3", filepath.Join(dir, "filetrove.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	file := filepath.Join(dir, "evidence.txt")
	if err := os.WriteFile(file, []byte("evidence"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO files(fileuuid, sessionuuid, filename, filepath) VALUES(?,?,?,?)",
		"f1", "s1", "evidence.txt", file); err != nil {
		t.Fatalf("insert file: %v", err)
	}
	return newServer(db)
}

func serve(h http.Handler, method, target, host string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	req.Host = host
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const okHost = "127.0.0.1:" + port

func TestHostCheckRejectsForeignHost(t *testing.T) {
	h := newTestServer(t)
	// DNS rebinding: the attacker's domain resolves to 127.0.0.1.
	rec := serve(h, "GET", "/session/s1/file/f1/download", "attacker.example:"+port, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign host: got %d, want %d", rec.Code, http.StatusForbidden)
	}
	for _, host := range []string{okHost, "localhost:" + port} {
		if rec := serve(h, "GET", "/", host, nil); rec.Code != http.StatusOK {
			t.Errorf("host %s: got %d, want %d", host, rec.Code, http.StatusOK)
		}
	}
}

func TestOpenRejectsCrossOriginPost(t *testing.T) {
	h := newTestServer(t)
	rec := serve(h, "POST", "/session/s1/file/f1/open", okHost,
		map[string]string{"Sec-Fetch-Site": "cross-site"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin POST: got %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestOpenRejectsGet(t *testing.T) {
	h := newTestServer(t)
	rec := serve(h, "GET", "/session/s1/file/f1/open", okHost, nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET open: got %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestFileRoutesRequireMatchingSession(t *testing.T) {
	h := newTestServer(t)
	same := map[string]string{"Sec-Fetch-Site": "same-origin"}
	if rec := serve(h, "POST", "/session/s2/file/f1/open", okHost, same); rec.Code != http.StatusNotFound {
		t.Errorf("open with wrong session: got %d, want %d", rec.Code, http.StatusNotFound)
	}
	if rec := serve(h, "GET", "/session/s2/file/f1/download", okHost, nil); rec.Code != http.StatusNotFound {
		t.Errorf("download with wrong session: got %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestDownloadServesFileFromDatabase(t *testing.T) {
	h := newTestServer(t)
	rec := serve(h, "GET", "/session/s1/file/f1/download", okHost, nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "evidence" {
		t.Fatalf("download: got %d %q, want 200 \"evidence\"", rec.Code, rec.Body.String())
	}
}
