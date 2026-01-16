# Code Review - Irrigation Controller

## Overview
This is a comprehensive code review of the irrigation controller application. The codebase is well-structured with a clean separation of concerns between the controller logic, observability, and device interfaces.

## Summary
Overall, this is a **solid, production-quality codebase** with good architecture. The code is clean, readable, and follows Go best practices. Below are recommendations for improvements across several categories.

---

## 1. Architecture & Design ✅

### Strengths
- Clean separation of concerns with interfaces (`MoistureSensor`, `Relay`, `Observer`)
- Good use of dependency injection in the `Controller`
- Observer pattern implementation for extensibility
- Thread-safe state management with `StatusStore`

### Recommendations

#### 1.1 Controller State Management
**File**: `pkg/irrigation/controller.go`

The controller maintains state variables (`pumpOn`, `lastSwitch`, `pumpOnSince`) outside of the `Status` struct, which could lead to inconsistencies.

**Suggestion**: Consider encapsulating all state in the `Status` struct or create a separate `ControllerState` struct to make state management more explicit and easier to test.

#### 1.2 Interface Segregation
**File**: `pkg/irrigation/observer.go`

The `Observer` interface has two methods that are always called together. Consider whether these could be consolidated or if the separation serves a specific purpose that should be documented.

---

## 2. Error Handling 🔴

### Critical Issues

#### 2.1 Silent Error Handling in Observer
**File**: `pkg/irrigation/mqtt.go:83-93`

The `publish` method silently ignores JSON marshaling errors and MQTT publish failures. This could mask serious issues in production.

**Current**:
```go
func (m *MQTTObserver) publish(ctx context.Context, topic string, v any) {
    if m.client == nil {
        return
    }
    b, err := json.Marshal(v)
    if err != nil {
        return  // ❌ Silent failure
    }
    tok := m.client.Publish(topic, m.cfg.QoS, m.cfg.Retain, b)
    _ = tok.WaitTimeout(2 * time.Second)  // ❌ Ignoring timeout/error
}
```

**Recommended**:
```go
func (m *MQTTObserver) publish(ctx context.Context, topic string, v any) error {
    if m.client == nil {
        return fmt.Errorf("mqtt client not initialized")
    }
    b, err := json.Marshal(v)
    if err != nil {
        return fmt.Errorf("json marshal failed: %w", err)
    }
    tok := m.client.Publish(topic, m.cfg.QoS, m.cfg.Retain, b)
    if !tok.WaitTimeout(2 * time.Second) {
        return fmt.Errorf("mqtt publish timeout for topic %s", topic)
    }
    if err := tok.Error(); err != nil {
        return fmt.Errorf("mqtt publish failed: %w", err)
    }
    return nil
}
```

Then log errors in the calling methods or add a logging mechanism to the observer.

#### 2.2 HTTP Server Error Handling
**File**: `cmd/irrigation/main.go:99-101`

HTTP server errors are only logged, not handled. If the server fails to start, the application continues running without HTTP endpoints.

**Current**:
```go
go func() {
    log.Printf("HTTP listening on %s", *httpAddr)
    if err := srv.ListenAndServe(); err != nil {
        log.Printf("http server error: %v", err)  // ❌ Only logs
    }
}()
```

**Recommended**: Use `http.ErrServerClosed` to distinguish between expected shutdown and errors, and consider exiting on startup failures:
```go
errCh := make(chan error, 1)
go func() {
    log.Printf("HTTP listening on %s", *httpAddr)
    if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
        errCh <- fmt.Errorf("http server failed: %w", err)
    }
}()
// Later, select on errCh to handle startup failures
```

#### 2.3 Pump Control Error Handling
**File**: `pkg/irrigation/controller.go:45, 62`

The initial pump state setting and shutdown errors are ignored.

**Current**:
```go
_ = c.pump.Set(false)  // ❌ Ignored error
```

**Recommended**: At minimum, log these errors:
```go
if err := c.pump.Set(false); err != nil {
    return fmt.Errorf("failed to initialize pump state: %w", err)
}
```

---

## 3. Concurrency & Thread Safety ⚠️

### Issues

#### 3.1 MovingAverage Not Thread-Safe
**File**: `pkg/irrigation/filter.go`

The `MovingAverage` struct is not thread-safe, but it's used in a concurrent context (receiving from channels and ticker).

**Current**:
```go
type MovingAverage struct {
    window []float64
    size   int
    sum    float64
}
```

While the current implementation is safe because it's only accessed from a single goroutine in `controller.Run()`, this should be documented or made explicitly thread-safe if the API is meant to be reusable.

**Recommended**: Add a comment documenting the thread-safety expectations:
```go
// MovingAverage computes a simple moving average.
// Not thread-safe: caller must ensure exclusive access.
type MovingAverage struct {
```

#### 3.2 Metrics Snapshot Consistency
**File**: `pkg/irrigation/metrics.go:15-19`

The `Snapshot()` method reads three separate atomic variables, which means the snapshot might not be consistent (race between reads).

**Current**:
```go
func (m *Metrics) Snapshot() (samples, pumpOn, pumpOff uint64) {
    return atomic.LoadUint64(&m.samples),
        atomic.LoadUint64(&m.pumpOnCount),
        atomic.LoadUint64(&m.pumpOffCount)
}
```

This is likely acceptable for metrics, but consider documenting that snapshots may have slight inconsistencies, or use a mutex if exact consistency is required.

#### 3.3 Channel Buffer Size
**File**: `internal/mocks/mock_devices.go:14`

The mock sensor uses a buffer size of 1, which could lead to dropped readings under load.

**Current**:
```go
ch: make(chan float64, 1)
```

**Recommended**: Document the buffering behavior or consider if a larger buffer or unbuffered channel would be more appropriate for production code.

---

## 4. Configuration & Validation ✅

### Good Practices
- Flag-based configuration with sensible defaults
- Configuration validation in `New()` constructor

### Recommendations

#### 4.1 Configuration Validation
**File**: `pkg/irrigation/controller.go:18-24`

Add more validation for configuration values:

**Current**:
```go
if cfg.LowMark >= cfg.HighMark {
    return nil, fmt.Errorf("invalid marks: LowMark must be < HighMark")
}
```

**Recommended**: Add validation for other fields:
```go
if cfg.LowMark >= cfg.HighMark {
    return nil, fmt.Errorf("invalid marks: LowMark must be < HighMark")
}
if cfg.LowMark < 0 || cfg.HighMark < 0 {
    return nil, fmt.Errorf("marks must be non-negative")
}
if cfg.SampleEvery <= 0 {
    return nil, fmt.Errorf("SampleEvery must be positive")
}
if cfg.MaxOnTime > 0 && cfg.MinOnTime > cfg.MaxOnTime {
    return nil, fmt.Errorf("MinOnTime cannot exceed MaxOnTime")
}
```

#### 4.2 Environment Variables
**File**: `cmd/irrigation/main.go`

Consider supporting environment variables alongside flags for container/cloud deployments:
```go
import "os"

httpAddr := flag.String("http", os.Getenv("HTTP_ADDR"), "HTTP listen address")
```

---

## 5. Code Quality & Maintainability ✅

### Strengths
- Clean, readable code with good naming conventions
- Appropriate use of Go idioms
- Minimal dependencies

### Recommendations

#### 5.1 Magic Numbers
**File**: `pkg/irrigation/mqtt.go:56, 92`

Hard-coded timeout values should be constants or configurable:

**Current**:
```go
if !tok.WaitTimeout(10 * time.Second) {
```

**Recommended**:
```go
const (
    mqttConnectTimeout = 10 * time.Second
    mqttPublishTimeout = 2 * time.Second
)
```

#### 5.2 Exported vs Unexported Fields
**File**: `pkg/irrigation/http.go:9-13`

`HTTPServer` exports all fields, but they should probably be set through options or a constructor:

**Current**:
```go
type HTTPServer struct {
    Addr    string
    Store   *StatusStore
    Metrics *Metrics
}
```

**Recommended**: Make fields unexported and use a constructor:
```go
type HTTPServer struct {
    addr    string
    store   *StatusStore
    metrics *Metrics
}

func NewHTTPServer(addr string, store *StatusStore, metrics *Metrics) *HTTPServer {
    return &HTTPServer{addr: addr, store: store, metrics: metrics}
}
```

#### 5.3 Code Duplication
**File**: `pkg/irrigation/controller.go:90-103, 105-145`

The pump state change logic is duplicated. Consider extracting a helper method:

```go
func (c *Controller) setPumpState(ctx context.Context, on bool, st *Status) error {
    if err := c.pump.Set(on); err != nil {
        return err
    }
    st.PumpOn = on
    st.LastSwitch = time.Now()
    if on {
        st.PumpOnSince = st.LastSwitch
        c.metrics.IncPumpOn()
    } else {
        c.metrics.IncPumpOff()
    }
    c.store.Set(*st)
    if c.obs != nil {
        c.obs.OnPumpChange(ctx, *st)
    }
    return nil
}
```

---

## 6. Documentation 📝

### Good
- README with clear usage examples
- Some inline comments

### Needs Improvement

#### 6.1 Package Documentation
Add package-level documentation to each package:

**File**: `pkg/irrigation/types.go`

**Recommended**:
```go
// Package irrigation provides a controller for automated irrigation systems.
// It monitors moisture levels and controls a pump with configurable hysteresis
// and safety timeouts.
package irrigation
```

#### 6.2 Exported Function Documentation
**File**: `pkg/irrigation/controller.go:44`

The `Run()` method should document its behavior, especially regarding blocking and error conditions:

```go
// Run starts the irrigation controller and blocks until ctx is cancelled.
// It continuously monitors moisture levels, applies a moving average filter,
// and controls the pump based on configured thresholds and timing constraints.
//
// The controller enforces:
// - MinOnTime/MinOffTime: prevents rapid cycling
// - MaxOnTime: safety cutoff for continuous operation
// - LowMark/HighMark: hysteresis thresholds
//
// Returns an error only if pump control fails; otherwise returns nil on clean shutdown.
func (c *Controller) Run(ctx context.Context) error {
```

#### 6.3 Interface Documentation
**File**: `pkg/irrigation/types.go:7-9`

Document the threading and lifecycle expectations:

```go
// MoistureSensor provides a stream of moisture readings in whatever unit you choose
// (volts, percent, VWC). Thresholds must be in the same unit.
// Implementations must be safe for concurrent use and should close the channel
// when the sensor is no longer available.
type MoistureSensor interface {
    Readings() <-chan float64
}
```

---

## 7. Testing 🧪

### Critical Gap

The project has **no tests**. This is a significant risk for production code that controls physical hardware.

#### 7.1 Recommended Test Coverage

**Priority 1 - Unit Tests**:
1. `filter_test.go` - Test `MovingAverage` with various window sizes and edge cases
2. `controller_test.go` - Test pump control logic with mock devices
3. `store_test.go` - Test concurrent access to `StatusStore`
4. `metrics_test.go` - Test atomic operations and snapshot consistency

**Priority 2 - Integration Tests**:
1. Test controller with mock devices over time
2. Test HTTP endpoints with various states
3. Test MQTT publishing (with test broker or mock)

**Example test structure**:
```go
// pkg/irrigation/filter_test.go
package irrigation

import "testing"

func TestMovingAverage_SingleValue(t *testing.T) {
    ma := NewMovingAverage(3)
    avg, n := ma.Add(10.0)
    if avg != 10.0 || n != 1 {
        t.Errorf("expected avg=10.0, n=1, got avg=%v, n=%v", avg, n)
    }
}

func TestMovingAverage_FullWindow(t *testing.T) {
    ma := NewMovingAverage(3)
    ma.Add(1.0)
    ma.Add(2.0)
    avg, n := ma.Add(3.0)
    if avg != 2.0 || n != 3 {
        t.Errorf("expected avg=2.0, n=3, got avg=%v, n=%v", avg, n)
    }
}
```

#### 7.2 Makefile Test Target
**File**: `Makefile:18-20`

The test target exists but doesn't produce useful output since there are no tests. Consider adding a check:

```makefile
test:
	@echo "Running tests..."
	@go test -benchmem -coverprofile=cover.out -cover ./... || exit 1
	@echo "Test coverage:"
	@go tool cover -func=cover.out | grep total
```

---

## 8. Security 🔒

### Considerations

#### 8.1 MQTT Credentials
**File**: `cmd/irrigation/main.go:31-32`

MQTT credentials are passed as command-line flags, which may be visible in process listings.

**Recommendation**: Support environment variables or config files for sensitive data:
```go
mqttUser := flag.String("mqtt-user", os.Getenv("MQTT_USER"), "MQTT username")
mqttPass := flag.String("mqtt-pass", os.Getenv("MQTT_PASS"), "MQTT password")
```

And document the security implications in the README.

#### 8.2 HTTP Server Security
**File**: `pkg/irrigation/http.go`

The HTTP server has no authentication, rate limiting, or HTTPS support. For production:

**Recommendations**:
1. Add authentication middleware
2. Implement rate limiting
3. Support TLS configuration
4. Add CORS configuration if needed for web UIs
5. Consider adding request logging

#### 8.3 Resource Limits
**File**: `pkg/irrigation/controller.go:44`

The controller runs indefinitely with no resource limits on channel buffer sizes or memory usage.

**Recommendation**: Document expected resource usage and consider adding limits or monitoring for:
- Channel buffer sizes (currently unbuffered or size 1)
- Memory usage of moving average windows
- MQTT message queue sizes

---

## 9. Performance ⚡

### Generally Good

The code is efficient for its purpose. A few minor optimizations:

#### 9.1 Status Copying
**File**: `pkg/irrigation/controller.go:73-84`

The `Status` struct is copied multiple times per sample. Consider if reference semantics would be more efficient:

**Current**:
```go
st := Status{
    Moisture: avg,
    // ... many fields
}
c.store.Set(st)  // Copies entire struct
```

For this application, the overhead is negligible, but document if Status grows significantly.

#### 9.2 JSON Encoding in HTTP Handler
**File**: `pkg/irrigation/http.go:30-32`

Creating a new encoder for each request is fine but could be pooled if this becomes a hot path:

```go
enc := json.NewEncoder(w)
enc.SetIndent("", "  ")
_ = enc.Encode(st)
```

Current implementation is appropriate for the expected load.

---

## 10. Observability & Operations 📊

### Strengths
- Good separation with Observer pattern
- Prometheus-compatible metrics
- Health and status endpoints

### Recommendations

#### 10.1 Logging
**File**: Throughout codebase

Inconsistent logging approach (stdlib `log` package). Consider:
1. Structured logging (e.g., `slog` from Go 1.21+)
2. Log levels (debug, info, warn, error)
3. Contextual logging with request IDs

#### 10.2 Metrics Expansion
**File**: `pkg/irrigation/metrics.go`

Consider adding more metrics:
```go
- irrigation_moisture_current gauge
- irrigation_pump_on_seconds_total counter
- irrigation_controller_uptime_seconds gauge
- irrigation_errors_total counter by type
```

#### 10.3 Graceful Shutdown
**File**: `cmd/irrigation/main.go:105-118`

HTTP server doesn't shut down gracefully. Consider:

```go
httpServer := &http.Server{Addr: *httpAddr, Handler: srv.Handler()}
go func() {
    if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
        log.Printf("http server error: %v", err)
    }
}()

// ... signal handling ...

// Graceful shutdown
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()
if err := httpServer.Shutdown(ctx); err != nil {
    log.Printf("http shutdown error: %v", err)
}
```

---

## 11. Build & Deployment 🏗️

### Issues

#### 11.1 Makefile Issues
**File**: `Makefile`

Several issues:
1. Line 10: `git update --init` is invalid syntax (no such git command)
   - If submodules are used: change to `git submodule update --init`
   - Otherwise: remove this target as it serves no purpose
2. Missing `build` target referenced in line 7 and 38
3. BINARY_NAME variable not defined (lines 34, 50) but `IRRIGATION_BINARY` and `IRRIGATIONCTL_BINARY` are defined (lines 2-3)
4. `irrigation` and `irrigationctl` targets referenced but not defined

**Recommended fixes**:
```makefile
# Use the defined variable or define BINARY_NAME
build:
	go build -o $(IRRIGATION_BINARY) ./cmd/irrigation

# Remove init target if submodules aren't used, or fix if they are:
init:
	@echo "Running project initialization..."
	go mod download
```

#### 11.2 Version Management
**File**: `Makefile:5`

Version is hardcoded. Consider:
```makefile
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
```

And embed it in the binary:
```go
// version.go
package main

var Version = "dev" // Set via -ldflags at build time
```

Build with:
```makefile
build:
	go build -ldflags="-X main.Version=$(VERSION)" -o $(BINARY_NAME) ./cmd/irrigation
```

---

## 12. Minor Issues & Polish 🎨

### 12.1 Unused Variables/Imports
Run `go vet` and `golangci-lint` to catch:
- Unused error returns (marked with `_`)
- Potential nil pointer dereferences
- Shadowed variables

### 12.2 README Improvements
**File**: `README.md`

Consider adding:
1. Architecture diagram
2. Configuration reference (all flags documented)
3. Deployment guide
4. Troubleshooting section
5. Examples of expected log output
6. How to implement real device interfaces

### 12.3 Missing `.gitignore` Entries
**File**: `.gitignore`

Ensure these are ignored:
```
# Test artifacts
cover.out
coverage.html

# Binary
irrigation
irrigationctl

# IDE
.vscode/
.idea/
*.swp
*.swo
```

---

## Priority Action Items

### 🔴 Critical (Do First)
1. Add comprehensive tests (especially for controller logic)
2. Fix error handling in MQTT publish method
3. Add validation for all configuration parameters
4. Fix Makefile build target issues

### 🟡 High Priority
1. Document thread-safety expectations for all types
2. Add package and function documentation
3. Implement graceful HTTP shutdown
4. Add structured logging

### 🟢 Nice to Have
1. Extract duplicate pump state change logic
2. Add more metrics
3. Support environment variables for config
4. Add authentication to HTTP endpoints
5. Create architecture diagram

---

## Conclusion

This is a well-architected, clean codebase that demonstrates good Go practices. The main gaps are:
1. **Testing** - Critical for hardware control code (NO TESTS CURRENTLY EXIST)
2. **Error handling** - Several silent failures (particularly in MQTT observer)
3. **Documentation** - Needs more comprehensive docs
4. **Build system** - Makefile needs fixes

**Important**: This code review identifies issues that need to be addressed. The code will be production-ready **after** implementing the critical fixes, especially:
- Adding comprehensive test coverage
- Fixing silent error handling in MQTT observer
- Validating all configuration parameters
- Fixing Makefile issues

## Positive Highlights 🌟

- Clean separation of concerns
- Good use of interfaces for testability
- Thread-safe state management
- Sensible defaults and configuration
- Optional observability (MQTT, HTTP, metrics)
- Clear README with examples

Great job overall! The architecture is solid and the code is maintainable.
