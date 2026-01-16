# irrigation-app-v2

External irrigation app skeleton with:
- reusable controller package (`pkg/irrigation`)
- MQTT observability (optional)
- HTTP observability (`/healthz`, `/status`, `/metrics`)

## Run (mock devices)
```bash
go run ./cmd/irrigation --mock
```

## Run with MQTT + HTTP
```bash
go run ./cmd/irrigation --mock \
  --http :8080 \
  --mqtt tcp://localhost:1883 \
  --mqtt-topic otto/irrigation/demo
```

## HTTP endpoints
- `GET /healthz` -> 200 OK
- `GET /status`  -> JSON (latest reading, pump state, marks, timestamps)
- `GET /metrics` -> basic Prometheus-style text (no dependency)
