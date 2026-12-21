package http

import (
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServeUI(t *testing.T) {
	h, _, _, _, _ := newTestHandler(t, 100)

	rec := serve(h, httptest.NewRequest(nethttp.MethodGet, "/", nil))
	if rec.Code != nethttp.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, nethttp.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/html; charset=utf-8", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{"<!doctype html>", "ФизBuild", "POST /submissions", "latest_only"} {
		if !strings.Contains(body, want) {
			t.Errorf("ui page has no %q", want)
		}
	}

	unknown := serve(h, httptest.NewRequest(nethttp.MethodGet, "/unknown", nil))
	if unknown.Code != nethttp.StatusNotFound {
		t.Fatalf("unknown path status = %d, want %d", unknown.Code, nethttp.StatusNotFound)
	}
}
