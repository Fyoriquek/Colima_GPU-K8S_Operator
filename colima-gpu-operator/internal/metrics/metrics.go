package metrics

import (
	"net/http"
	"context"
	"fmt"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/prometheus/client_golang/prometheus/promauto"

)


var (
	//  tracks how many Apple GPU cores the operator registered on the node.
	AdvertisedGPUCores = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "colima_gpu_advertised_cores",
		Help: "Number of Apple Silicon GPU cores advertised to the Kubernetes scheduler.",
	})

	// tracks whether a given OllamaModel CR is Ready (1) or not Ready (0).
	ModelReady = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "colima_ollama_model_ready",
		Help: "Whether an OllamaModel resource is currently Ready (1) or not Ready (0).",
	}, []string{"namespace", "name", "model"})

	//  measures how many seconds Ollama takes to download a model.
	ModelPullDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "colima_ollama_model_pull_duration_seconds",
		Help:    "Time taken to pull an Ollama model onto the host Metal GPU.",
		Buckets: []float64{1, 5, 15, 30, 60, 120, 300, 600},
	}, []string{"model"})

	// counts how many times a missing model was detected and re-pulled.
	DriftRecoveriesTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "colima_ollama_drift_recoveries_total",
		Help: "Total number of out-of-band model deletions detected and recovered.",
	}, []string{"model"})

	//  counts reconciliation errors by controller type ("node" or "model").
	ReconcileErrorsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "colima_gpu_operator_reconcile_errors_total",
		Help: "Total number of reconciliation errors encountered by the operator.",
	}, []string{"controller"})

	// tracks the numbers of currently running Pods using apple.local/gpu
	ActiveGPUPods = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "colima_gpu_active_pods",
		Help: "Number of running Pods currently allocated apple.local/gpu resources",
	})

	// tracks the sum of apple.local/gpu cores requested by active Pods
	AllocatedGPUCores = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "colima_gpu_allocated_cores",
		Help: "Total number of Apple Silicon GPU cores currently allocated to active Pods.",
	})
)

// exposes /metrics and /healthz until ctx is canceled.
func StartServer(ctx context.Context, addr string) {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	srv := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	go func() {
		fmt.Printf("Metrics and health server listening on %s (/metrics, /healthz)\n", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Printf("Metrics server error: %v\n", err)
		}
	}()
}

