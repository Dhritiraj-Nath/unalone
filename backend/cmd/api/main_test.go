package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/config"
)

func TestHealthz(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler, cleanup, err := buildServer(config.Config{
		Env:         "test",
		TokenSecret: "test-only-32-byte-secret-value-for-ci-1234",
	}, logger, nil, nil)
	if err != nil {
		t.Fatalf("buildServer failed: %v", err)
	}
	defer cleanup()

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var body healthResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if body.Status != "ok" || body.Service != "unalone-api" || body.Env != "test" {
		t.Fatalf("unexpected health response: %+v", body)
	}
}
