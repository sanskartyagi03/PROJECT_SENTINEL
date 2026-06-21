package main

import (
    "context"
    "errors"
    "log"
    "net/http"
    "os"
    "os/signal"
    "syscall"
    "time"

    "sentinel/backend/internal/circuitbreaker"
    "sentinel/backend/internal/config"
    "sentinel/backend/internal/metrics"
    "sentinel/backend/internal/middleware"
    "sentinel/backend/internal/proxy"
    "sentinel/backend/internal/websocket"
)

func main() {
    cfg := config.Load()
    ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
    defer stop()

    breaker := circuitbreaker.New(cfg.FailureThreshold, cfg.RecoveryTimeout)
    collector := metrics.NewCollector(ctx)
    hub := websocket.NewHub()

    router, err := proxy.New(
        cfg.PrimaryAPIURL,
        cfg.SecondaryAPIURL,
        breaker,
        collector,
        cfg.RequestTimeout,
    )
    if err != nil {
        log.Fatal(err)
    }

    mux := http.NewServeMux()
    mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        _, _ = w.Write([]byte(`{"status":"ok"}`))
    })
    mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        _, _ = w.Write([]byte(`{"status":"ready"}`))
    })
    mux.Handle("/ws", hub.Handler())
    mux.Handle("/", router)

    go func() {
        ticker := time.NewTicker(100 * time.Millisecond)
        defer ticker.Stop()

        for {
            select {
            case <-ctx.Done():
                return
            case <-ticker.C:
                snapshot := collector.Snapshot()
                snapshot.CircuitState = string(breaker.State())
                collector.SetCircuitState(snapshot.CircuitState)
                hub.Broadcast(snapshot)
            }
        }
    }()

    server := &http.Server{
        Addr:              ":" + cfg.Port,
        Handler:           middleware.Logging(mux),
        ReadHeaderTimeout: 5 * time.Second,
        ReadTimeout:       15 * time.Second,
        WriteTimeout:      30 * time.Second,
    }

    log.Printf("backend server listening on :%s", cfg.Port)

    go func() {
        if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
            log.Printf("server error: %v", err)
            stop()
        }
    }()

    <-ctx.Done()

    shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()

    if err := server.Shutdown(shutdownCtx); err != nil {
        log.Printf("server shutdown error: %v", err)
    }

    hub.Close()
    log.Println("backend shutdown complete")
}
