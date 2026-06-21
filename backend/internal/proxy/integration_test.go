package proxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"sentinel/backend/internal/circuitbreaker"
	"sentinel/backend/internal/metrics"
)

func TestIntegrationPrimaryHealthy(t *testing.T) {
	var primaryCalled int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&primaryCalled, 1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("primary response"))
	}))
	defer primary.Close()

	var secondaryCalled int32
	secondary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&secondaryCalled, 1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("secondary response"))
	}))
	defer secondary.Close()

	breaker := circuitbreaker.New(3, 10*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	collector := metrics.NewCollector(ctx)

	p, err := New(primary.URL, secondary.URL, breaker, collector, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("failed to create proxy: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()

	p.ServeHTTP(rr, req)

	resp := rr.Result()
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if string(body) != "primary response" {
		t.Errorf("expected primary response, got %q", string(body))
	}
	if atomic.LoadInt32(&primaryCalled) != 1 {
		t.Errorf("expected primary to be called 1 time, got %d", primaryCalled)
	}
	if atomic.LoadInt32(&secondaryCalled) != 0 {
		t.Errorf("expected secondary to be called 0 times, got %d", secondaryCalled)
	}

	snapshot := collector.Snapshot()
	if snapshot.SuccessCount != 1 {
		t.Errorf("expected 1 success in metrics, got %d", snapshot.SuccessCount)
	}
}

func TestIntegrationPrimaryFailsFallback(t *testing.T) {
	var primaryCalled int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&primaryCalled, 1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer primary.Close()

	var secondaryCalled int32
	secondary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&secondaryCalled, 1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("fallback response"))
	}))
	defer secondary.Close()

	breaker := circuitbreaker.New(3, 10*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	collector := metrics.NewCollector(ctx)

	p, err := New(primary.URL, secondary.URL, breaker, collector, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("failed to create proxy: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()

	p.ServeHTTP(rr, req)

	resp := rr.Result()
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if string(body) != "fallback response" {
		t.Errorf("expected fallback response, got %q", string(body))
	}
	if atomic.LoadInt32(&primaryCalled) != 1 {
		t.Errorf("expected primary to be called 1 time, got %d", primaryCalled)
	}
	if atomic.LoadInt32(&secondaryCalled) != 1 {
		t.Errorf("expected secondary to be called 1 time, got %d", secondaryCalled)
	}

	snapshot := collector.Snapshot()
	if snapshot.FailureCount != 1 {
		t.Errorf("expected 1 failure in metrics, got %d", snapshot.FailureCount)
	}
	if snapshot.FallbackCount != 1 {
		t.Errorf("expected 1 fallback in metrics, got %d", snapshot.FallbackCount)
	}
}

func TestIntegrationPrimaryTimeout(t *testing.T) {
	var primaryCalled int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&primaryCalled, 1)
		time.Sleep(150 * time.Millisecond) // exceeds proxy timeout
		w.WriteHeader(http.StatusOK)
	}))
	defer primary.Close()

	var secondaryCalled int32
	secondary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&secondaryCalled, 1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("secondary response"))
	}))
	defer secondary.Close()

	breaker := circuitbreaker.New(3, 10*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	collector := metrics.NewCollector(ctx)

	p, err := New(primary.URL, secondary.URL, breaker, collector, 50*time.Millisecond)
	if err != nil {
		t.Fatalf("failed to create proxy: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()

	p.ServeHTTP(rr, req)

	resp := rr.Result()
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if string(body) != "secondary response" {
		t.Errorf("expected secondary response, got %q", string(body))
	}

	snapshot := collector.Snapshot()
	if snapshot.TimeoutCount != 1 {
		t.Errorf("expected 1 timeout in metrics, got %d", snapshot.TimeoutCount)
	}
}

func TestIntegrationCircuitBreakerTripsOpen(t *testing.T) {
	var primaryCalled int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&primaryCalled, 1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer primary.Close()

	var secondaryCalled int32
	secondary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&secondaryCalled, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer secondary.Close()

	breaker := circuitbreaker.New(2, 10*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	collector := metrics.NewCollector(ctx)

	p, err := New(primary.URL, secondary.URL, breaker, collector, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("failed to create proxy: %v", err)
	}

	// First failure
	p.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	// Second failure -> should trip to OPEN
	p.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if breaker.State() != circuitbreaker.Open {
		t.Fatalf("expected breaker to be OPEN, got %v", breaker.State())
	}

	// Reset primary call count
	atomic.StoreInt32(&primaryCalled, 0)
	atomic.StoreInt32(&secondaryCalled, 0)

	// Third request while OPEN -> should go straight to secondary
	p.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if atomic.LoadInt32(&primaryCalled) != 0 {
		t.Errorf("expected primary NOT to be called while breaker is open, got %d", primaryCalled)
	}
	if atomic.LoadInt32(&secondaryCalled) != 1 {
		t.Errorf("expected secondary to be called while breaker is open, got %d", secondaryCalled)
	}
}

func TestIntegrationCircuitBreakerRecovery(t *testing.T) {
	var isPrimaryHealthy int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.LoadInt32(&isPrimaryHealthy) == 1 {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("healthy primary"))
		} else {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer primary.Close()

	var secondaryCalled int32
	secondary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&secondaryCalled, 1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("secondary fallback"))
	}))
	defer secondary.Close()

	breaker := circuitbreaker.New(1, 20*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	collector := metrics.NewCollector(ctx)

	p, err := New(primary.URL, secondary.URL, breaker, collector, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("failed to create proxy: %v", err)
	}

	// Trip the breaker
	p.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if breaker.State() != circuitbreaker.Open {
		t.Fatalf("expected state to be OPEN, got %v", breaker.State())
	}

	// Sleep past recovery timeout
	time.Sleep(30 * time.Millisecond)

	// Make primary healthy
	atomic.StoreInt32(&isPrimaryHealthy, 1)

	// Next request should act as a probe (HALF_OPEN) and close the circuit on success
	rr := httptest.NewRecorder()
	p.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))

	resp := rr.Result()
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if string(body) != "healthy primary" {
		t.Errorf("expected healthy primary response, got %q", string(body))
	}

	if breaker.State() != circuitbreaker.Closed {
		t.Errorf("expected circuit to recover to CLOSED, got %v", breaker.State())
	}
}
