# Project Sentinel 🛡️

Project Sentinel is an API gateway and reverse proxy built in Go. It is designed to handle routing between a primary upstream service (routed through a chaos-injected Toxiproxy path) and a secondary fallback service. The gateway protects system availability using a custom concurrency-safe Circuit Breaker that detects failures on the primary path and automatically redirects client traffic to the fallback service. Real-time metrics and circuit state changes are streamed via WebSockets to a React dashboard.

---

## ⏱️ Reviewer Quick Start (5-Minute Validation)

1. **Clone the repository** and navigate to the project root directory.
2. **Start the containers** in detached mode:
   ```bash
   docker compose up --build -d
   ```
3. **Open the React Dashboard** in your browser at [http://localhost:3000](http://localhost:3000).
4. **Inject latency** on the primary upstream (exceeding the 200ms gateway timeout):
   ```bash
   make toxic-latency
   ```
5. **Generate traffic** and observe the circuit state transition from `CLOSED` to `OPEN` on the dashboard as requests fall back to the secondary service.
6. **Reset the failure state** to restore the healthy path:
   ```bash
   make toxic-reset
   ```

---

## 🏗️ System Architecture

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

### System Request Flow (Lifecycle)

1. **Client Request**: The client sends an HTTP request (e.g., to `/data`) targeted at the Sentinel Gateway on port `:8080`.
2. **Gateway Reception**: The Gateway intercepts the request, increments its active request counters, and logs the entry.
3. **Circuit Breaker Check**: The proxy queries the internal Circuit Breaker (`AllowRequest()`). 
   * If the breaker state is `CLOSED` or `HALF_OPEN` (probe), a generation ID is returned, and routing proceeds to the primary target.
   * If the breaker state is `OPEN`, the request skips the primary target entirely and is routed to the Fallback Service.
4. **Primary Service Routing**: The proxy forwards the request to the Primary API (via Toxiproxy on port `:8083`).
5. **Failure & Fallback**: If the primary service times out or returns a `5xx` error, the Circuit Breaker records a failure. The proxy recovers the buffered request body and routes the request to the Secondary Service on port `:8082`.
6. **Metrics Collection**: All routing results (successes, failures, timeouts, and fallbacks) are tracked by the memory-resident metrics collector.
7. **WebSocket Broadcast**: A background loop snapshots the metrics every 100ms and broadcasts a JSON payload to all active WebSocket clients.
8. **React Dashboard**: The frontend receives the telemetry stream and updates the status indicators and graphs.

---

## 🚦 API Endpoints

### 1. Sentinel Gateway (`:8080`)

* **`GET /health`**
  * **Purpose**: Gateway health probe.
  * **When Used**: Infrastructure readiness checks (e.g., Docker compose health check).
  * **Example Response**: 
    ```json
    { "status": "ok" }
    ```

* **`GET /ready`**
  * **Purpose**: Gateway readiness probe.
  * **When Used**: Internal validation check.
  * **Example Response**: 
    ```json
    { "status": "ready" }
    ```

* **`GET /ws`**
  * **Purpose**: Establishes a persistent WebSocket connection to stream metrics snapshots.
  * **When Used**: Used by the React dashboard frontend.
  * **Example Response**: Continuous stream of JSON frames:
    ```json
    {
      "rps": 12,
      "activeRequests": 1,
      "successCount": 150,
      "failureCount": 4,
      "timeoutCount": 2,
      "fallbackCount": 6,
      "circuitState": "CLOSED"
    }
    ```

* **`GET /data`** (and other proxy paths)
  * **Purpose**: Main reverse proxy endpoint. Routes traffic to the primary upstream or falls back to the secondary.
  * **When Used**: General client integrations.
  * **Example Response (Healthy Primary)**:
    ```json
    { "source": "primary" }
    ```
  * **Example Response (Fallback Active)**:
    ```json
    { "source": "secondary" }
    ```

---

### 2. Primary Service (`:8081`)

* **`GET /health`**
  * **Purpose**: Health validation probe.
  * **Example Response**: `{ "source": "primary", "status": "ok" }`

* **`GET /data`**
  * **Purpose**: Mock business logic response.
  * **Example Response**: `{ "source": "primary" }`

---

### 3. Secondary Fallback Service (`:8082`)

* **`GET /health`**
  * **Purpose**: Health validation probe.
  * **Example Response**: `{ "source": "secondary", "status": "ok" }`

* **`GET /data`**
  * **Purpose**: Mock backup service response.
  * **Example Response**: `{ "source": "secondary" }`

---

## 🔄 Circuit Breaker Walkthrough

The internal circuit breaker regulates request routing using a state machine:

```mermaid
stateDiagram-v2
    [*] --> CLOSED
    CLOSED --> OPEN : Failure Threshold Exceeded
    OPEN --> HALF_OPEN : Recovery Timeout Expires & Request Attempted
    HALF_OPEN --> CLOSED : Probe Request Success
    HALF_OPEN --> OPEN : Probe Request Failure
```

### 1. CLOSED State
* **Behavior**: Requests flow normally to the primary upstream service.
* **State Updates**: Any successful request to the primary service resets the internal failure counter. If consecutive failures reach the configured `FAILURE_THRESHOLD` (default: 5), the circuit transitions to `OPEN`.

### 2. OPEN State
* **Behavior**: All requests bypass the primary upstream service immediately. Traffic is routed directly to the fallback secondary service, preventing overloaded or failing primary services from holding connections open.
* **State Updates**: Once the `RECOVERY_TIMEOUT` (default: 10s) expires, the circuit allows the next incoming request to act as a probe, transitioning the state to `HALF_OPEN`.

### 3. HALF-OPEN State
* **Behavior**: Allows a single request (the probe) to route to the primary upstream service while blocking other concurrent requests until the outcome is determined.
* **State Updates**:
  * **Success**: If the probe request succeeds, the circuit returns to `CLOSED` and resets failure counts.
  * **Failure**: If the probe request fails or times out, the circuit immediately transitions back to `OPEN` and resets the recovery timer.

---

## 🧪 Chaos Engineering Demonstration

### Demonstrating Failure Recovery

You can simulate upstream network degradation and verify how the gateway responds under load.

#### 1. Setup the Environment
Start all containers in detached mode:
```bash
docker compose up --build -d
```

#### 2. Confirm Healthy Execution
Send a request to the gateway proxy:
```bash
curl http://localhost:8080/data
```
**Expected Output**:
```json
{"source":"primary"}
```

#### 3. Inject Primary Path Latency
Introduce a `500ms` downstream latency on the primary channel via Toxiproxy (exceeding the `200ms` gateway request timeout):
```bash
make toxic-latency
```

#### 4. Observe Failure Routing
Run a loop to generate traffic through the gateway:
```bash
for i in {1..20}; do
  curl http://localhost:8080/data
  echo ""
  sleep 0.1
done
```
**Expected Behavior**:
* The first 5 requests will attempt to reach the primary API but timeout after `200ms`. The terminal will show fallback responses from the secondary service: `{"source":"secondary"}`.
* After 5 failures, the circuit breaker state shifts to `OPEN`.
* The remaining requests immediately fall back to the secondary API `{"source":"secondary"}` without waiting for the `200ms` timeout, registering instant response times.
* The dashboard will show the `Circuit State` text and indicator orb change to `OPEN` and the `Fallback Count` incrementing.

#### 5. Reset and Recover
Clear the latency injection:
```bash
make toxic-reset
```
**Expected Behavior**:
* After the recovery timeout (10s) passes, the next request acts as a probe.
* The circuit breaker transitions to `HALF-OPEN`, verifies a successful request to the primary service, and shifts to `CLOSED`.
* Subsequent traffic routes back to `{"source":"primary"}`.

---

## 📊 Dashboard Metrics

The dashboard visualizes metrics collected by the gateway backend:

* **RPS**: Current Requests Per Second passing through the gateway.
* **Active Requests**: Number of concurrent HTTP request goroutines currently in-flight.
* **Success Count**: Total requests successfully handled by either the primary or secondary service.
* **Failure Count**: Total responses returning HTTP `5xx` server errors.
* **Timeout Count**: Number of requests to the primary upstream that exceeded the `REQUEST_TIMEOUT` limit.
* **Fallback Count**: Total client requests redirected to the secondary API.
* **Circuit State**: Current circuit state (`CLOSED` / `OPEN` / `HALF_OPEN`).

### Telemetry Pipeline
Telemetry data is collected in-memory in Go using atomic counters. A background loop in `main.go` runs on a 100ms ticker, gathers a snapshot of these metrics, adds the current circuit breaker state, serializes it to JSON, and broadcasts it over the WebSocket Hub. The React frontend reads this stream via a persistent WebSocket connection, updating the state charts.

---

## 🧪 Testing

The repository contains automated tests to validate core routing logic and state management.

### 1. Unit Tests
* **Location**: `backend/internal/circuitbreaker/circuitbreaker_test.go` and `backend/internal/metrics/metrics_test.go`
* **Coverage**: Checks that the circuit breaker state transitions correctly under simulated failures and recovery periods. Validates that the metrics collector counts successes, failures, and RPS calculations accurately.

### 2. Integration Tests
* **Location**: `backend/internal/proxy/proxy_test.go` and `backend/internal/proxy/integration_test.go`
* **Coverage**: Spins up mock upstream servers using `httptest.NewServer` to verify proxy redirection, fallback logic under timeouts or error responses, and request body preservation end-to-end.

### 3. Race Detector
* **Usage**: Runs the tests with Go's race detector enabled:
  ```bash
  docker run --rm -v "$(pwd)/backend":/app -w /app golang:1.24 go test -race -v ./...
  ```
* **Coverage**: Validates concurrency safety under high workloads, confirming that shared metric structures, WebSocket hubs, and circuit breaker states are free of race conditions.

---

## 🛠️ Operational Design Decisions

### 1. `sync.RWMutex` for State Synchronization
The circuit breaker state is read on every request but only written to when transitioning states. Using a `sync.RWMutex` allows multiple read locks (`RLock`) to be acquired concurrently, minimizing thread contention under heavy workloads compared to standard mutual exclusion (`sync.Mutex`).

### 2. Monotonic Generation Counters
In concurrent systems, request responses can arrive out of order. For example, a request initiated when the circuit is `CLOSED` might return a failure *after* the circuit has already tripped to `OPEN` and transitioned to `HALF_OPEN`. By assigning a monotonic generation ID to requests, the breaker ignores out-of-date responses, preventing late failures from corrupting state evaluations.

### 3. Request Body Buffering for Retry Safety
Standard HTTP reverse proxies consume the request body stream upon forwarding. If the primary upstream fails or times out, a direct fallback attempt would fail because the body stream is already exhausted. Sentinel buffers the request body in-memory up to 2MB, allowing it to re-initialize the request body stream and replay the payload to the fallback service.

### 4. Serialized WebSocket Writes
Gorilla WebSocket connections do not support concurrent writes from different goroutines. To prevent concurrent write panics, Sentinel uses a WebSocket hub design where messages are queued on a buffered channel per client. A single, dedicated write pump goroutine handles writing to the connection sequentially.

### 5. Graceful Shutdown
To avoid terminating active requests abruptly, the application listens for OS interrupt signals. Upon receiving a termination signal, it initiates HTTP server shutdown with a 10-second timeout, allowing in-flight requests to complete before closing the WebSocket hub and releasing system resources.
