# K8S Operator for GPU on Colima 


A lightweight, pure client-go Kubernetes operator built for Apple Silicon (M-series) Macs running Colima (k3s) and native Ollama. <br>
Because Kubernetes runs inside a Linux VM on macOS, Linux pods cannot natively access Apple's Metal GPU APIs. This operator bridges that gap by:<br>
<br>

1. Advertising Apple GPU Capacity: Detects your Mac's physical GPU core count (e.g., 32 cores on an M1 Max) and patches the Colima Kubernetes node's /status subresource with apple.local/gpu extended resources so the scheduler can schedule GPU-bound pods.
2. Managing LLM Lifecycles Declaratively: Registers a custom OllamaModel CRD (ai.apple.local/v1alpha1) and reconciles model pulls and deletions against your native Metal-accelerated macOS Ollama server—complete with Kubernetes Finalizers and reclaimPolicy (Delete or Retain).
3. Automatic Drift Detection & Self-Healing: Periodically verifies cached models against Ollama's /api/show API during informer resyncs and automatically re-pulls any model weights deleted out-of-band (e.g., via ollama rm).
4. Workload Pod Watching & Native Events: Watches Pods requesting apple.local/gpu, emits structured Kubernetes Events (AppleGPUActive when running, AppleGPUUnschedulable when over-subscribed), and tracks live GPU core allocations in real time.
5. Observability, Health Probes & Self-Contained Deployment: Exposes Prometheus metrics (/metrics) and health checks (/healthz for LivenessProbe and ReadinessProbe) via a NodePort Service (localhost:30080), packaged as a minimal multi-stage ARM64 distroless image with programmatic --deploy / --undeploy RBAC installation and modular offline unit tests.

---

### Architecture, Self-Healing Reconciliation & Observability Flow

   ```mermaid
  flowchart TD
    subgraph macOS["macOS Host (Apple Silicon Metal GPU)"]
        SYS["system_profiler / GPU_CORES=32"]
        OLLAMA["Native Ollama Server<br/>(:11434 • Metal Acceleration)"]
        DISK[("Local Model Weights")]
        PROM["curl / Prometheus Scraper<br/>(http://localhost:30080/metrics)"]
        OLLAMA <--> DISK
    end

    subgraph Colima["Colima Linux VM (k3s Cluster)"]
        API["Kubernetes API Server<br/>(Nodes, Pods, Events, RBAC & OllamaModels)"]
        SCHED["K8s Scheduler"]
        KUBELET["Kubelet<br/>(Liveness & Readiness Probes)"]
        NODE["Node: colima<br/>Capacity: apple.local/gpu=32"]
        SVC["Service: colima-gpu-operator<br/>(NodePort 30080 -> 8080)"]
        POD["Workload Pod<br/>limits: apple.local/gpu: 3"]

        subgraph OpPod["Pod: colima-gpu-operator (Distroless ARM64)"]
            MAIN["cmd/operator/main.go<br/>(CRD Registration & In-Cluster Config)"]
            METRICS["HTTP Server (:8080)<br/>(/metrics & /healthz)"]
            NODE_INF["Node SharedInformer<br/>+ Workqueue"]
            MODEL_INF["Typed OllamaModel Informer<br/>(30s Resync + Workqueue)"]
            POD_INF["Pod SharedInformer<br/>+ EventRecorder"]
            NODE_REC["reconcileNode()"]
            MODEL_REC["reconcileModel()<br/>(Pull, Drift Check, Finalizer & reclaimPolicy)"]
            POD_REC["reconcilePod()<br/>(Events & GPU Allocation Metrics)"]

            MAIN --> METRICS
            MAIN --> NODE_INF --> NODE_REC
            MAIN --> MODEL_INF --> MODEL_REC
            MAIN --> POD_INF --> POD_REC
        end

        API --- NODE
        SCHED -->|"Schedules via extended resource"| POD
        NODE_REC -->|"JSON Patch /status/capacity"| API
        MODEL_INF <-->|"ListWatch (Typed RESTClient)"| API
        MODEL_REC -->|"PUT /status & Finalizer updates"| API
        POD_INF <-->|"Watches Pod phases"| API
        POD_REC -->|"Emits AppleGPUActive /<br/>AppleGPUUnschedulable Events"| API
        KUBELET -->|"GET /healthz"| METRICS
        SVC --> METRICS
    end

    SYS -.->|"Configures GPU capacity"| MAIN
    MODEL_REC -->|"POST /api/show (Drift Check)<br/>POST /api/pull & DELETE /api/delete"| OLLAMA
    POD -->|"Inference HTTP calls<br/>(http://host.lima.internal:11434)"| OLLAMA
    PROM -->|"Scrapes colima_* metrics"| SVC

   ```

   ---

   ### Project Structure

 ```
  /Colima_GPU-K8S_Operator# cd colima-gpu-operator/
  /Colima_GPU-K8S_Operator/colima-gpu-operator#  tree .
.
colima-gpu-operator/
├── cmd/
│   └── operator/
│       └── main.go                   # Entrypoint: --deploy/--undeploy CLI, metrics & workers
├── pkg/
│   └── apis/
│       └── ai/
│           └── v1alpha1/
│               ├── types.go          # Strongly-typed OllamaModel structs & DeepCopy methods
│               ├── register.go       # Scheme registration & typed rest.RESTClient builder
│               └── crd.go            # Programmatic CustomResourceDefinition registration
├── internal/
│   ├── controller/
│   │   ├── operator.go               # SharedInformers (30s resync), EventRecorder & workers
│   │   ├── node_reconciler.go        # Patches Colima node capacity with apple.local/gpu
│   │   ├── model_reconciler.go       # Reconciles OllamaModel CRs, drift recovery & Finalizers
│   │   ├── pod_reconciler.go         # Watches GPU Pods, emits Events & updates allocation gauges
│   │   ├── test_helpers_test.go      # Shared fake typed RESTClient & in-memory model store
│   │   ├── node_reconciler_test.go   # Unit tests for node GPU capacity patching
│   │   ├── model_reconciler_test.go  # Unit tests for Pull, Finalizer, Retain & drift recovery
│   │   └── pod_reconciler_test.go    # Unit tests for Pod Events & Prometheus allocation gauges
│   ├── deploy/
│   │   └── installer.go              # Programmatic ServiceAccount, RBAC, Deployment & Service
│   ├── hardware/
│   │   └── metal.go                  # GPU_CORES env override & macOS system_profiler detection
│   ├── metrics/
│   │   └── metrics.go                # Prometheus metrics (/metrics) & health server (/healthz)
│   └── ollama/
│       └── client.go                 # HTTP client for Ollama (/api/pull, /api/show, /api/delete)
├── Dockerfile.operator               # Multi-stage ARM64 distroless container build
├── Makefile                          # Shortcuts: make test, build, push, deploy, logs, all
├── pod_test.yaml
├── gpu_validator.yaml
├── go.mod
└── go.sum

13 directories, 23 files

   ```

   ---


### Prerequisites

• macOS on Apple Silicon (M1/M2/M3/M4) <br>
• Homebrew, Go 1.22+, Colima, Docker, kubectl, and Ollama  <br>
• a local registry to push Docker images
```
brew install go colima docker kubectl ollama
```
---

### Quick Start

#### 1. Start Colima with Kubernetes (k3s)
```
colima start --kubernetes --cpu 4 --memory 4 --vm-type=vz --mount-type=virtiofs
```

#### 2. Test, Build, Push, and Deploy via Makefile

See all available targets with command:
```
make help
```
... or run the full pipeline in one command:
```
make all
```
Under the hood, "make all" runs:
1. make test — executes modular offline unit tests (go test -v ./...) covering node patching, Finalizer cleanup, reclaimPolicy: Retain, drift recovery, and Pod watcher Events/metrics.
2. make push — builds the multi-stage ARM64 distroless image and pushes it to localhost:5000/colima-gpu-operator:v0.1.0.
3. make deploy — creates the ServiceAccount, ClusterRole, ClusterRoleBinding, Deployment (with LivenessProbe and ReadinessProbe), and NodePort Service (30080) in Colima k3s.

---

### Observability & Prometheus Metrics 

The operator exposes an HTTP telemetry and health server on container port 8080, mapped to localhost:30080 on macOS via a NodePort Service: <br>
• Health Check: curl -s http://localhost:30080/healthz <br>
• Prometheus Metrics: curl -s http://localhost:30080/metrics | grep ^colima_ <br>

```

Metric Name                                      |  Type                      |  Description

colima_gpu_advertised_cores                      | Gauge                      |  Number of Apple Silicon GPU cores advertised to the scheduler (32)
colima_gpu_active_pods                           | Gauge                      |  Number of running Pods currently allocated apple.local/gpu resources
colima_gpu_allocated_cores                       | Gauge                      |  Total number of Apple Silicon GPU cores currently allocated to active Pods
colima_ollama_model_ready                        | Gauge                      |  Whether an OllamaModel CR is Ready (1) or not (0)
colima_ollama_model_pull_duration_seconds        | Histogram                  |  Time taken to download an Ollama model onto the host Metal GPU
colima_ollama_drift_recoveries_total             | Counter                    |  Total out-of-band model deletions detected and re-pulled
colima_gpu_operator_reconcile_errors_total       | Counter                    |  Total reconciliation errors by controller (node, model, or pod)

```
#### (local) Example metrics output
```
colima-gpu-operator# curl -s http://localhost:30080/metrics | grep ^colima_
colima_gpu_active_pods 0
colima_gpu_advertised_cores 32
colima_gpu_allocated_cores 0
```

---
### Examples

#### a. (no make commands) Deploy the Operator into Colima k3s
<i> Use the built-in --deploy flag to create the ServiceAccount, ClusterRole, ClusterRoleBinding and Deployment: </i>
```
colima-gpu-operator# go run ./cmd/operator --deploy
```

#### b. Pull a Model Declaratively
```bash
cat <<EOF | kubectl apply -f -
apiVersion: ai.apple.local/v1alpha1
kind: OllamaModel
metadata:
  name: qwen-coder
spec:
  modelName: qwen2.5-coder:1.5b
  reclaimPolicy: Delete # Optional: "Delete" (default) or "Retain"
EOF
```
<i> Possible output </i>
```
colima-gpu-operator# kubectl logs -f deployment/colima-gpu-operator
CRD "ollamamodels.ai.apple.local" already exists
---------------------Detected 32 Apple GPU cores on host
---------------------typed GPU Operator running: watching nodes and
Ollama Models...
Pulling Ollama model "qwen2.5-coder:1.5b" for default/qwen-coder...
Model "qwen2.5-coder:1.5b" is Ready!
```
```bash
colima-gpu-operator# kubectl get ollamamodels
 NAME         MODEL                PHASE   AGE
 qwen-coder   qwen2.5-coder:1.5b   Ready   12s
```

#### c. Use Inference Pod to test Ollama

 Apply pod_test.yaml and check logs

```bash
colima-gpu-operator# kubectl apply -f pod_test.yaml
colima-gpu-operator# kubectl logs -f qwen-inference-test
```
<i> Possible output </i>

```
colima-gpu-operator#  kubectl get  pod qwen-inference-test  -o json | jq -r ".spec.containers[0].resources"
{
  "limits": {
    "apple.local/gpu": "2"
  },
  "requests": {
    "apple.local/gpu": "2"
  }
}

colima-gpu-operator#
colima-gpu-operator#
colima-gpu-operator# kubectl logs -f qwen-inference-test
```go
package main

import "fmt"

// Reverse reverses the input string.
func Reverse(s string) string {
    runes := []rune(s)
    for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
        runes[i], runes[j] = runes[j], runes[i]
    }
    return string(runes)
}

func main() {
    fmt.Println(Reverse("hello"))
}```
```

#### d. Test Automatic Drift Detection & Self-Healing

Delete the model directly on your Mac host outside of Kubernetes:
```
ollama rm qwen2.5-coder:1.5b
```

Within 30 seconds (the informer resync interval), the operator detects that qwen2.5-coder:1.5b is missing via /api/show, 
increments colima_ollama_drift_recoveries_total, and automatically re-pulls it onto Metal GPU.

#### e. Delete a Model (Triggers Finalizer Cleanup)

```
kubectl delete ollamamodel qwen-coder
```

• reclaimPolicy: Delete (default): The operator's Finalizer calls Ollama's DELETE /api/delete API to remove the model weights from disk before releasing the Kubernetes resource. <br>
• reclaimPolicy: Retain: The Kubernetes resource is removed while keeping the downloaded weights cached in Ollama. <br>
