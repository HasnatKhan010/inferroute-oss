package observability

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// BuildInfo contains build-owned labels, never client-controlled input.
type BuildInfo struct {
	Version   string
	Commit    string
	GoVersion string
}

// Metrics owns the private process registry and its Phase 1 counters.
type Metrics struct {
	handler http.Handler
	panics  *prometheus.CounterVec
}

func (m *Metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) { m.handler.ServeHTTP(w, r) }

// PanicRecovered increments the bounded route-labelled panic counter.
func (m *Metrics) PanicRecovered(route string) { m.panics.WithLabelValues(route).Inc() }

// NewMetrics creates an isolated registration site for Phase 1 process metrics.
// Future application collectors extend this registry in their owning tasks.
func NewMetrics(build BuildInfo, started time.Time) (*Metrics, error) {
	registry := prometheus.NewRegistry()
	buildGauge := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "inferroute_build_info", Help: "InferRoute build information.",
		ConstLabels: prometheus.Labels{"version": build.Version, "commit": build.Commit, "go_version": build.GoVersion},
	})
	buildGauge.Set(1)
	startGauge := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "inferroute_start_time_seconds", Help: "InferRoute process initialization time in Unix seconds.",
	})
	startGauge.Set(float64(started.UnixNano()) / float64(time.Second))
	panics := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "inferroute_panics_recovered_total", Help: "Recovered HTTP handler panics."}, []string{"route"})
	for _, collector := range []prometheus.Collector{
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}), buildGauge, startGauge, panics,
	} {
		if err := registry.Register(collector); err != nil {
			return nil, err
		}
	}
	return &Metrics{handler: promhttp.HandlerFor(registry, promhttp.HandlerOpts{}), panics: panics}, nil
}
