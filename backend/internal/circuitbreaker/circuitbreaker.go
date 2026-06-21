package circuitbreaker

import (
    "sync"
    "time"
)

// State defines the current circuit breaker state.
type State string

const (
    Closed   State = "CLOSED"
    Open     State = "OPEN"
    HalfOpen State = "HALF_OPEN"
)

// CircuitBreaker implements closed/open/half-open behavior with a mutex-protected state machine.
type CircuitBreaker struct {
    mu              sync.RWMutex
    state           State
    failureCount    int
    threshold       int
    recoveryTimeout time.Duration
    lastStateChange time.Time
    probeInFlight   bool
    generation      uint64
}

func New(threshold int, recoveryTimeout time.Duration) *CircuitBreaker {
    if threshold <= 0 {
        threshold = 1
    }
    if recoveryTimeout <= 0 {
        recoveryTimeout = 10 * time.Second
    }

    return &CircuitBreaker{
        state:           Closed,
        threshold:       threshold,
        recoveryTimeout: recoveryTimeout,
        lastStateChange: time.Now(),
    }
}

func (cb *CircuitBreaker) State() State {
    cb.mu.RLock()
    defer cb.mu.RUnlock()
    return cb.state
}

func (cb *CircuitBreaker) AllowRequest() (bool, uint64) {
    cb.mu.Lock()
    defer cb.mu.Unlock()

    switch cb.state {
    case Open:
        if time.Since(cb.lastStateChange) >= cb.recoveryTimeout {
            cb.state = HalfOpen
            cb.probeInFlight = true
            cb.generation++
            cb.lastStateChange = time.Now()
            return true, cb.generation
        }
        return false, cb.generation
    case HalfOpen:
        if cb.probeInFlight {
            return false, cb.generation
        }
        cb.probeInFlight = true
        cb.generation++
        return true, cb.generation
    default:
        return true, cb.generation
    }
}

func (cb *CircuitBreaker) RecordSuccess(gen uint64) {
    cb.mu.Lock()
    defer cb.mu.Unlock()

    if gen != cb.generation {
        return // Ignore stale request
    }

    switch cb.state {
    case HalfOpen:
        cb.state = Closed
        cb.failureCount = 0
        cb.probeInFlight = false
        cb.generation++
        cb.lastStateChange = time.Now()
    case Closed:
        cb.failureCount = 0
        cb.probeInFlight = false
    }
}

func (cb *CircuitBreaker) RecordFailure(gen uint64) {
    cb.mu.Lock()
    defer cb.mu.Unlock()

    if gen != cb.generation {
        return // Ignore stale request
    }

    switch cb.state {
    case HalfOpen:
        cb.state = Open
        cb.failureCount = cb.threshold
        cb.probeInFlight = false
        cb.generation++
        cb.lastStateChange = time.Now()
    case Closed:
        cb.failureCount++
        if cb.failureCount >= cb.threshold {
            cb.state = Open
            cb.failureCount = cb.threshold
            cb.generation++
            cb.lastStateChange = time.Now()
        }
    }
}

