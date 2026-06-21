package circuitbreaker

import (
    "testing"
    "time"
)

func TestCircuitBreakerTransitionsFromClosedToOpen(t *testing.T) {
    cb := New(1, 50*time.Millisecond)

    allowed, gen := cb.AllowRequest()
    if !allowed {
        t.Fatal("expected request to be allowed when circuit is closed")
    }

    cb.RecordFailure(gen)

    if cb.State() != Open {
        t.Fatalf("expected state %q, got %q", Open, cb.State())
    }
}

func TestCircuitBreakerTransitionsFromOpenToHalfOpenAfterRecoveryTimeout(t *testing.T) {
    cb := New(1, 5*time.Millisecond)
    _, gen := cb.AllowRequest()
    cb.RecordFailure(gen)

    time.Sleep(15 * time.Millisecond)

    allowed, gen2 := cb.AllowRequest()
    if !allowed {
        t.Fatal("expected request to be allowed after recovery timeout")
    }

    if cb.State() != HalfOpen {
        t.Fatalf("expected state %q, got %q", HalfOpen, cb.State())
    }
    
    cb.RecordSuccess(gen2)
}

func TestCircuitBreakerClosesOnSuccessfulProbe(t *testing.T) {
    cb := New(1, 5*time.Millisecond)
    _, gen := cb.AllowRequest()
    cb.RecordFailure(gen)

    time.Sleep(15 * time.Millisecond)
    allowed, gen2 := cb.AllowRequest()
    if !allowed {
        t.Fatal("expected probe request to be allowed")
    }
    cb.RecordSuccess(gen2)

    if cb.State() != Closed {
        t.Fatalf("expected state %q after successful probe, got %q", Closed, cb.State())
    }
}

