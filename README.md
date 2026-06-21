# Project Sentinel 🛡️

Project Sentinel is an API gateway and reverse proxy built in Go. It handles routing between a primary upstream service (routed through Toxiproxy for chaos simulation) and a secondary fallback service. It uses a custom concurrency-safe Circuit Breaker to detect failures on the primary path and route requests to the fallback. Real-time metrics and circuit breaker states are pushed over WebSockets to a React dashboard.

---

## 🏗️ Architecture

```mermaid
graph TD
    Client[Client / Web Browser] -->|HTTP Requests| Sentinel[Sentinel Gateway :8080]
    Client -->|WebSocket Connection| Sentinel
    
    subgraph Gateway Core [Sentinel Go Backend]
        Proxy[Proxy Handler]
        CB[Circuit Breaker]
        Coll[Metrics Collector]
        Hub[WebSocket Hub]
        
        Proxy <--> CB
        Proxy <--> Coll
        Hub <--> Coll
    end
    
    Proxy -->|Primary Path| Toxi[Toxiproxy :8083]
    Toxi -->|Upstream| PrimaryAPI[Primary API :8081]
    
    Proxy -->|Fallback Path| SecondaryAPI[Secondary API :8082]
    Hub -->|Telemetry Stream| Dashboard[React Dashboard :3000]
```

---

## ⚙️ Component Designs

### 1. Circuit Breaker
The circuit breaker (`backend/internal/circuitbreaker`) uses a mutex-protected state machine and a **generation counter** to manage state transitions safely under concurrent requests:
* **Generations**: `AllowRequest()` returns a unique generation count. When recording successes or failures, the caller must pass this generation. If the generation doesn't match the current breaker generation (due to a state change in the meantime), the result is ignored. This prevents slow or out-of-order request responses from previous cycles from corrupting the new state.
* **Transitions**: State transitions (`Closed` ⇄ `Open` ⇄ `Half-Open`) are synchronized using `sync.RWMutex`.

### 2. Reverse Proxy with Body Preservation
The gateway (`backend/internal/proxy`) implements HTTP reverse proxying using Go's built-in `httputil.ReverseProxy`:
* **Reused Transport**: Instantiates separate, persistent `httputil.ReverseProxy` instances for the primary and secondary targets to reuse connections.
* **Request Body Preservation**: If the primary service fails or times out, the proxy reads and buffers the request body using `io.NopCloser` so that the request can be resent to the secondary fallback service.
* **Timeout Boundaries**: Uses context timeouts (`REQUEST_TIMEOUT`) on requests to prevent goroutines from hanging.

### 3. WebSocket Hub
The WebSocket module (`backend/internal/websocket`) streams telemetry to dashboard clients:
* **Dedicated Pumps**: Reads and writes are separated into dedicated goroutines per client connection.
* **Heartbeats**: Periodically sends ping messages and monitors read deadlines to clean up disconnected clients.
* **Safe Writes**: All writes to a connection are serialized through a Go channel to avoid concurrent write issues.

### 4. React Dashboard Frontend
The React Dashboard (`frontend`) visualizes gateway metrics:
* **Throttled Updates**: Dashboard updates are limited to once per second, helping reduce excessive re-renders while keeping charts accurate.
* **Clean Disconnects**: Component unmounting triggers a close on the WebSocket controller, preventing memory leaks and reconnection loops in the browser.

---

## 📁 Repository Structure

```text
├── backend/
│   ├── cmd/server/       # Gateway application entry point & graceful shutdown
│   └── internal/
│       ├── circuitbreaker/ # Generation-based circuit breaker
│       ├── config/       # Configuration loader from environment variables
│       ├── metrics/      # Telemetry collector & state snapshotting
│       ├── middleware/   # Request logging middleware
│       ├── proxy/        # HTTP reverse proxy & fallback management
│       └── websocket/    # Client-hub WebSocket server
├── frontend/             # React dashboard (Zustand, Recharts, CSS styling)
├── primary-api/          # Mock Primary Upstream
├── secondary-api/        # Mock Secondary Upstream
├── scripts/              # Performance & load testing script
├── Makefile              # Automation targets
├── toxiproxy-config.json # Auto-start Toxiproxy routing rules
└── docker-compose.yml    # Docker Compose configuration
```

---

## ⚡ Quick Start

### Prerequisites
* Docker & Docker Compose
* Go 1.24+ (if running tests locally)

### Running the Services
Start all containers in detached mode:
```bash
docker compose up --build -d
```
All containers will start with configured health checks:
* **Sentinel Proxy**: [http://localhost:8080](http://localhost:8080)
* **React Dashboard**: [http://localhost:3000](http://localhost:3000)
* **Primary API**: [http://localhost:8081](http://localhost:8081)
* **Secondary API**: [http://localhost:8082](http://localhost:8082)
* **Toxiproxy Admin**: [http://localhost:8474](http://localhost:8474)

---

## 🧪 Chaos Testing & Telemetry

Toxiproxy routes traffic destined for the Primary API. You can inject failures and restore paths using Makefile targets:

### 1. Introduce Latency
Add a `500ms` downstream latency (exceeding the `200ms` gateway request timeout):
```bash
make toxic-latency
```
The gateway will transition state to `Open` after consecutive timeouts, falling back to the Secondary API.

### 2. Introduce Connection Drops
Inject packet drops on the primary channel:
```bash
make toxic-drop
```

### 3. Recover System
Clear all toxics and restore the healthy path:
```bash
make toxic-reset
```
Once the recovery timeout passes, the circuit breaker enters `Half-Open`, routes a probe request to the primary API, and returns to `Closed` on success.

---

## 🚦 Verification and Testing

### 1. Run Tests with Go Race Detector
To run the Go tests with the race detector enabled, execute:
```bash
docker run --rm -v "$(pwd)/backend":/app -w /app golang:1.24 go test -race -v ./...
```

### 2. Run Load Testing
Verify the gateway's throughput limits and metrics under stress:
```bash
make load-test
```
