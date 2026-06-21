package proxy

import (
    "bytes"
    "context"
    "errors"
    "fmt"
    "io"
    "log"
    "net/http"
    "net/http/httputil"
    "net/url"
    "time"

    "sentinel/backend/internal/circuitbreaker"
    "sentinel/backend/internal/metrics"
)

var errPrimaryFallback = errors.New("primary upstream returned a server error")

type contextKey int

const (
    genKey contextKey = iota
    originalReqKey
    bodyBytesKey
    fallbackTriggeredKey
)

const MaxRequestBodySize = 2 * 1024 * 1024 // 2MB limit

// Proxy routes requests to the primary or secondary API based on breaker state.
type Proxy struct {
    primaryTarget   *url.URL
    secondaryTarget *url.URL
    primaryProxy    *httputil.ReverseProxy
    secondaryProxy  *httputil.ReverseProxy
    breaker         *circuitbreaker.CircuitBreaker
    collector       *metrics.Collector
    timeout         time.Duration
}

func New(primaryURL, secondaryURL string, breaker *circuitbreaker.CircuitBreaker, collector *metrics.Collector, timeout time.Duration) (*Proxy, error) {
    primaryTarget, err := url.Parse(primaryURL)
    if err != nil {
        return nil, fmt.Errorf("parse primary target: %w", err)
    }
    secondaryTarget, err := url.Parse(secondaryURL)
    if err != nil {
        return nil, fmt.Errorf("parse secondary target: %w", err)
    }

    p := &Proxy{
        primaryTarget:   primaryTarget,
        secondaryTarget: secondaryTarget,
        breaker:         breaker,
        collector:       collector,
        timeout:         timeout,
    }

    // Initialize Primary Reverse Proxy
    p.primaryProxy = httputil.NewSingleHostReverseProxy(primaryTarget)
    defaultPrimaryDirector := p.primaryProxy.Director
    p.primaryProxy.Director = func(req *http.Request) {
        defaultPrimaryDirector(req)
        req.Host = primaryTarget.Host
    }
    p.primaryProxy.ModifyResponse = func(resp *http.Response) error {
        gen, ok := resp.Request.Context().Value(genKey).(uint64)
        if !ok {
            return fmt.Errorf("missing breaker generation in context")
        }

        if resp.StatusCode >= http.StatusInternalServerError {
            p.collector.IncrementFailure()
            p.breaker.RecordFailure(gen)
            return errPrimaryFallback
        }
        p.collector.IncrementSuccess()
        p.breaker.RecordSuccess(gen)
        return nil
    }
    p.primaryProxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
        gen, _ := r.Context().Value(genKey).(uint64)
        origReq, _ := r.Context().Value(originalReqKey).(*http.Request)
        bodyBytes, _ := r.Context().Value(bodyBytesKey).([]byte)
        fallbackTriggeredPtr, _ := r.Context().Value(fallbackTriggeredKey).(*bool)

        if fallbackTriggeredPtr != nil && *fallbackTriggeredPtr {
            return
        }
        if fallbackTriggeredPtr != nil {
            *fallbackTriggeredPtr = true
        }

        switch {
        case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
            p.collector.IncrementTimeout()
            p.breaker.RecordFailure(gen)
        case errors.Is(err, errPrimaryFallback):
            // Already counted as failure in ModifyResponse
        default:
            p.collector.IncrementFailure()
            p.breaker.RecordFailure(gen)
        }

        p.collector.IncrementFallback()
        p.forwardToSecondary(w, origReq, bodyBytes)
    }

    // Initialize Secondary Reverse Proxy
    p.secondaryProxy = httputil.NewSingleHostReverseProxy(secondaryTarget)
    defaultSecondaryDirector := p.secondaryProxy.Director
    p.secondaryProxy.Director = func(req *http.Request) {
        defaultSecondaryDirector(req)
        req.Host = secondaryTarget.Host
    }
    p.secondaryProxy.ModifyResponse = func(resp *http.Response) error {
        if resp.StatusCode >= http.StatusInternalServerError {
            p.collector.IncrementFailure()
            return nil
        }
        p.collector.IncrementSuccess()
        return nil
    }
    p.secondaryProxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
        switch {
        case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
            p.collector.IncrementTimeout()
        default:
            p.collector.IncrementFailure()
        }
        log.Printf("secondary proxy error: %v", err)
        http.Error(w, "secondary upstream unavailable", http.StatusBadGateway)
    }

    return p, nil
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    p.collector.RecordRequestStart()
    p.collector.IncrementActive()
    defer p.collector.DecrementActive()

    // Read and preserve body for potential fallback use
    var bodyBytes []byte
    if r.Body != nil {
        var err error
        // Read up to MaxRequestBodySize + 1 to detect if it exceeds the limit
        bodyBytes, err = io.ReadAll(io.LimitReader(r.Body, MaxRequestBodySize+1))
        if err != nil {
            http.Error(w, "failed to read request body", http.StatusBadRequest)
            return
        }
        r.Body.Close()
        if len(bodyBytes) > MaxRequestBodySize {
            http.Error(w, "Request Entity Too Large", http.StatusRequestEntityTooLarge)
            return
        }
    }

    allowed, gen := p.breaker.AllowRequest()
    if !allowed {
        p.collector.IncrementFallback()
        p.forwardToSecondary(w, r, bodyBytes)
        return
    }

    ctx, cancel := context.WithTimeout(r.Context(), p.timeout)
    defer cancel()

    req := r.Clone(ctx)
    if bodyBytes != nil {
        req.Body = io.NopCloser(bytes.NewReader(bodyBytes))
    }

    fallbackTriggered := false
    ctx = context.WithValue(req.Context(), genKey, gen)
    ctx = context.WithValue(ctx, originalReqKey, r)
    ctx = context.WithValue(ctx, bodyBytesKey, bodyBytes)
    ctx = context.WithValue(ctx, fallbackTriggeredKey, &fallbackTriggered)

    req = req.WithContext(ctx)

    p.primaryProxy.ServeHTTP(w, req)
}

func (p *Proxy) forwardToSecondary(w http.ResponseWriter, r *http.Request, bodyBytes []byte) {
    ctx, cancel := context.WithTimeout(r.Context(), p.timeout)
    defer cancel()

    req := r.Clone(ctx)
    if bodyBytes != nil {
        req.Body = io.NopCloser(bytes.NewReader(bodyBytes))
    }

    p.secondaryProxy.ServeHTTP(w, req)
}

