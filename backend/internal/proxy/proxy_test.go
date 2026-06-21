package proxy

import (
    "bytes"
    "context"
    "io"
    "net/http"
    "net/http/httptest"
    "testing"
    "time"

    "sentinel/backend/internal/circuitbreaker"
    "sentinel/backend/internal/metrics"
)

func TestProxyRoutesToPrimaryWhenHealthy(t *testing.T) {
    primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
        _, _ = w.Write([]byte(`{"source":"primary"}`))
    }))
    defer primary.Close()

    secondary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusServiceUnavailable)
        _, _ = w.Write([]byte(`{"source":"secondary"}`))
    }))
    defer secondary.Close()

    breaker := circuitbreaker.New(1, 50*time.Millisecond)
    collector := metrics.NewCollector(context.Background())
    p, err := New(primary.URL, secondary.URL, breaker, collector, 200*time.Millisecond)
    if err != nil {
        t.Fatalf("New() error = %v", err)
    }

    req := httptest.NewRequest(http.MethodGet, "/data", nil)
    rr := httptest.NewRecorder()
    p.ServeHTTP(rr, req)

    if rr.Code != http.StatusOK {
        t.Fatalf("expected status %d, got %d", http.StatusOK, rr.Code)
    }

    body, _ := io.ReadAll(rr.Body)
    if string(body) != `{"source":"primary"}` {
        t.Fatalf("expected primary response, got %q", string(body))
    }
}

func TestProxyFallsBackToSecondaryWhenPrimaryFails(t *testing.T) {
    primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusServiceUnavailable)
        _, _ = w.Write([]byte(`{"source":"primary"}`))
    }))
    defer primary.Close()

    secondary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
        _, _ = w.Write([]byte(`{"source":"secondary"}`))
    }))
    defer secondary.Close()

    breaker := circuitbreaker.New(1, 50*time.Millisecond)
    collector := metrics.NewCollector(context.Background())
    p, err := New(primary.URL, secondary.URL, breaker, collector, 200*time.Millisecond)
    if err != nil {
        t.Fatalf("New() error = %v", err)
    }

    req := httptest.NewRequest(http.MethodGet, "/data", nil)
    rr := httptest.NewRecorder()
    p.ServeHTTP(rr, req)

    if rr.Code != http.StatusOK {
        t.Fatalf("expected status %d, got %d", http.StatusOK, rr.Code)
    }

    body, _ := io.ReadAll(rr.Body)
    if string(body) != `{"source":"secondary"}` {
        t.Fatalf("expected fallback response, got %q", string(body))
    }

    if collector.Snapshot().FallbackCount != 1 {
        t.Fatalf("expected a single fallback event, got %d", collector.Snapshot().FallbackCount)
    }
}

func TestProxyFallsBackOnPrimaryTimeout(t *testing.T) {
    primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        time.Sleep(300 * time.Millisecond)
        w.WriteHeader(http.StatusOK)
    }))
    defer primary.Close()

    secondary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
        _, _ = w.Write([]byte(`{"source":"secondary"}`))
    }))
    defer secondary.Close()

    breaker := circuitbreaker.New(1, 50*time.Millisecond)
    collector := metrics.NewCollector(context.Background())
    p, err := New(primary.URL, secondary.URL, breaker, collector, 50*time.Millisecond)
    if err != nil {
        t.Fatalf("New() error = %v", err)
    }

    req := httptest.NewRequest(http.MethodGet, "/data", nil)
    rr := httptest.NewRecorder()
    p.ServeHTTP(rr, req)

    if rr.Code != http.StatusOK {
        t.Fatalf("expected status %d, got %d", http.StatusOK, rr.Code)
    }

    body, _ := io.ReadAll(rr.Body)
    if string(body) != `{"source":"secondary"}` {
        t.Fatalf("expected fallback response on timeout, got %q", string(body))
    }
}

func TestProxyRejectsLargeRequestBody(t *testing.T) {
    primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
    }))
    defer primary.Close()

    secondary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(http.StatusOK)
    }))
    defer secondary.Close()

    breaker := circuitbreaker.New(5, 10*time.Second)
    collector := metrics.NewCollector(context.Background())
    p, err := New(primary.URL, secondary.URL, breaker, collector, 1*time.Second)
    if err != nil {
        t.Fatalf("New() error = %v", err)
    }

    // Create a body that is exactly MaxRequestBodySize + 1 bytes
    largeBody := make([]byte, MaxRequestBodySize+1)

    req := httptest.NewRequest(http.MethodPost, "/data", bytes.NewReader(largeBody))
    rr := httptest.NewRecorder()
    p.ServeHTTP(rr, req)

    if rr.Code != http.StatusRequestEntityTooLarge {
        t.Fatalf("expected status %d (Request Entity Too Large), got %d", http.StatusRequestEntityTooLarge, rr.Code)
    }
}