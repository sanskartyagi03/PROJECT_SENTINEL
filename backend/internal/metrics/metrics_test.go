package metrics

import (
    "context"
    "testing"
    "time"
)

func TestCollectorTracksCountsAndCircuitState(t *testing.T) {
    ctx, cancel := context.WithCancel(context.Background())
    defer cancel()

    collector := NewCollector(ctx)
    collector.SetCircuitState("OPEN")
    collector.RecordRequestStart()
    collector.IncrementSuccess()
    collector.IncrementFailure()
    collector.IncrementTimeout()
    collector.IncrementFallback()
    collector.IncrementActive()
    collector.IncrementActive()

    snapshot := collector.Snapshot()

    if snapshot.SuccessCount != 1 || snapshot.FailureCount != 1 || snapshot.TimeoutCount != 1 || snapshot.FallbackCount != 1 {
        t.Fatalf("unexpected counts: %+v", snapshot)
    }

    if snapshot.ActiveRequests != 2 {
        t.Fatalf("expected active requests 2, got %d", snapshot.ActiveRequests)
    }

    if snapshot.CircuitState != "OPEN" {
        t.Fatalf("expected circuit state OPEN, got %q", snapshot.CircuitState)
    }

    collector.DecrementActive()
    if collector.Snapshot().ActiveRequests != 1 {
        t.Fatalf("expected active requests to decrement to 1")
    }

    time.Sleep(1100 * time.Millisecond)
    if collector.Snapshot().RPS < 1 {
        t.Fatalf("expected RPS to be updated after one second, got %d", collector.Snapshot().RPS)
    }
}