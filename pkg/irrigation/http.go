package irrigation

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type HTTPServer struct {
	Addr    string
	Store   *StatusStore
	Metrics *Metrics
}

func (s *HTTPServer) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})

	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		if s.Store == nil {
			http.Error(w, "no status store configured", http.StatusServiceUnavailable)
			return
		}
		st := s.Store.Get()
		w.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(st)
	})

	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		var samples, pumpOn, pumpOff uint64
		if s.Metrics != nil {
			samples, pumpOn, pumpOff = s.Metrics.Snapshot()
		}
		_, _ = fmt.Fprintf(w, "# HELP irrigation_samples_total Number of moisture samples processed\n")
		_, _ = fmt.Fprintf(w, "# TYPE irrigation_samples_total counter\n")
		_, _ = fmt.Fprintf(w, "irrigation_samples_total %d\n", samples)

		_, _ = fmt.Fprintf(w, "# HELP irrigation_pump_on_total Number of pump ON transitions\n")
		_, _ = fmt.Fprintf(w, "# TYPE irrigation_pump_on_total counter\n")
		_, _ = fmt.Fprintf(w, "irrigation_pump_on_total %d\n", pumpOn)

		_, _ = fmt.Fprintf(w, "# HELP irrigation_pump_off_total Number of pump OFF transitions\n")
		_, _ = fmt.Fprintf(w, "# TYPE irrigation_pump_off_total counter\n")
		_, _ = fmt.Fprintf(w, "irrigation_pump_off_total %d\n", pumpOff)
	})

	return mux
}

func (s *HTTPServer) ListenAndServe() error {
	return http.ListenAndServe(s.Addr, s.Handler())
}
