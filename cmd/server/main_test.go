package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListenAddrLoopback(t *testing.T) {
	t.Setenv("PORT", "")
	addr, err := ListenAddr()
	if err != nil {
		t.Fatal(err)
	}
	if addr != "127.0.0.1:8080" {
		t.Fatalf("default addr %s", addr)
	}

	t.Setenv("PORT", "9999")
	addr, err = ListenAddr()
	if err != nil {
		t.Fatal(err)
	}
	if addr != "127.0.0.1:9999" {
		t.Fatalf("addr %s", addr)
	}

	t.Setenv("PORT", "0.0.0.0:8080")
	if _, err := ListenAddr(); err == nil {
		t.Fatal("accepted a host in PORT")
	}
}

func TestHealth(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	newMux().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if strings.TrimSpace(rec.Body.String()) != "ok" {
		t.Fatalf("body %q", rec.Body.String())
	}
}
