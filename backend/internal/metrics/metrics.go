package metrics

import (
    "context"
    "sync"
    "sync/atomic"
    "time"
)

// Snapshot represents the latest metrics view.
type Snapshot struct {
    RPS            int64 `json:"rps"`
    ActiveRequests int64 `json:"activeRequests"`
    SuccessCount   int64 `json:"successCount"`
    FailureCount   int64 `json:"failureCount"`
    TimeoutCount   int64 `json:"timeoutCount"`
    FallbackCount  int64 `json:"fallbackCount"`
    CircuitState   string `json:"circuitState"`
}

// Collector stores metrics used by the dashboard.
type Collector struct {
    windowRequests atomic.Int64
    currentRPS     atomic.Int64
    activeRequests atomic.Int64
    successCount   atomic.Int64
    failureCount   atomic.Int64
    timeoutCount   atomic.Int64
    fallbackCount  atomic.Int64
    circuitStateMu sync.RWMutex
    circuitState   string
}

func NewCollector(ctx context.Context) *Collector {
    c := &Collector{}
    go c.runRPSLoop(ctx)
    return c
}

func (c *Collector) runRPSLoop(ctx context.Context) {
    ticker := time.NewTicker(time.Second)
    defer ticker.Stop()

    for {
        select {
        case <-ctx.Done():
            return
        case <-ticker.C:
            current := c.windowRequests.Swap(0)
            c.currentRPS.Store(current)
        }
    }
}

func (c *Collector) RecordRequestStart() {
    c.windowRequests.Add(1)
}

func (c *Collector) IncrementSuccess() { c.successCount.Add(1) }
func (c *Collector) IncrementFailure() { c.failureCount.Add(1) }
func (c *Collector) IncrementTimeout() { c.timeoutCount.Add(1) }
func (c *Collector) IncrementFallback() { c.fallbackCount.Add(1) }
func (c *Collector) IncrementActive() { c.activeRequests.Add(1) }
func (c *Collector) DecrementActive() { c.activeRequests.Add(-1) }

func (c *Collector) SetCircuitState(state string) {
    c.circuitStateMu.Lock()
    defer c.circuitStateMu.Unlock()
    c.circuitState = state
}

func (c *Collector) Snapshot() Snapshot {
    c.circuitStateMu.RLock()
    state := c.circuitState
    c.circuitStateMu.RUnlock()

    return Snapshot{
        RPS:            c.currentRPS.Load(),
        ActiveRequests: c.activeRequests.Load(),
        SuccessCount:   c.successCount.Load(),
        FailureCount:   c.failureCount.Load(),
        TimeoutCount:   c.timeoutCount.Load(),
        FallbackCount:  c.fallbackCount.Load(),
        CircuitState:   state,
    }
}
