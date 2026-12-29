package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"colima-gpu-operator/internal/ollama"
	"colima-gpu-operator/pkg/apis/ai/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestReconcileModel_PullAndFinalizerCleanup(t *testing.T) {
	ctx := context.Background()
	var pulledModels, deletedModels []string

	ollamaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("expected Content-Type application/json, got %q", r.Header.Get("Content-Type"))
		}
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		modelName, _ := payload["model"].(string)

		switch r.URL.Path {
		case "/api/pull":
			pulledModels = append(pulledModels, modelName)
		case "/api/delete":
			deletedModels = append(deletedModels, modelName)
		case "/api/show":
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ollamaSrv.Close()

	initialCR := &v1alpha1.OllamaModel{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "qwen-coder",
			Namespace: "default",
		},
		Spec: v1alpha1.OllamaModelSpec{
			ModelName:     "qwen2.5-coder:1.5b",
			ReclaimPolicy: "Delete",
		},
	}

	typedClient, store := newFakeTypedClient(initialCR)
	op := NewGPUOperator(nil, typedClient, ollama.NewClient(ollamaSrv.URL), "32")

	if err := op.reconcileModel(ctx, "default/qwen-coder"); err != nil {
		t.Fatalf("reconcile create failed: %v", err)
	}
	if !slices.Contains(store.model.Finalizers, ollamaFinalizer) {
		t.Fatalf("expected finalizer %q to be attached", ollamaFinalizer)
	}
	if store.model.Status.Phase != "Ready" {
		t.Fatalf("expected phase Ready, got %q", store.model.Status.Phase)
	}
	if len(pulledModels) != 1 || pulledModels[0] != "qwen2.5-coder:1.5b" {
		t.Fatalf("expected 1 pull for qwen2.5-coder:1.5b, got %v", pulledModels)
	}

	now := metav1.NewTime(time.Now())
	store.model.DeletionTimestamp = &now

	if err := op.reconcileModel(ctx, "default/qwen-coder"); err != nil {
		t.Fatalf("reconcile delete failed: %v", err)
	}
	if len(deletedModels) != 1 || deletedModels[0] != "qwen2.5-coder:1.5b" {
		t.Fatalf("expected /api/delete to be called once, got %v", deletedModels)
	}
	if slices.Contains(store.model.Finalizers, ollamaFinalizer) {
		t.Fatalf("expected finalizer to be removed after deletion")
	}
}

func TestReconcileModel_RetainPolicySkipsOllamaDelete(t *testing.T) {
	ctx := context.Background()
	deleteCalled := false

	ollamaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/delete" {
			deleteCalled = true
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ollamaSrv.Close()

	now := metav1.NewTime(time.Now())
	cr := &v1alpha1.OllamaModel{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "shared-llama",
			Namespace:         "default",
			Finalizers:        []string{ollamaFinalizer},
			DeletionTimestamp: &now,
		},
		Spec: v1alpha1.OllamaModelSpec{
			ModelName:     "llama3.2",
			ReclaimPolicy: "Retain",
		},
	}

	typedClient, store := newFakeTypedClient(cr)
	op := NewGPUOperator(nil, typedClient, ollama.NewClient(ollamaSrv.URL), "32")

	if err := op.reconcileModel(ctx, "default/shared-llama"); err != nil {
		t.Fatalf("reconcile retain delete failed: %v", err)
	}
	if deleteCalled {
		t.Fatalf("expected /api/delete NOT to be called when reclaimPolicy is Retain")
	}
	if slices.Contains(store.model.Finalizers, ollamaFinalizer) {
		t.Fatalf("expected finalizer to still be removed so CR finishes deleting")
	}
}

func TestReconcileModel_DriftDetectionRePullsMissingModel(t *testing.T) {
	ctx := context.Background()
	modelPresentOnDisk := false
	pullCount := 0

	ollamaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/show":
			if modelPresentOnDisk {
				w.WriteHeader(http.StatusOK)
			} else {
				w.WriteHeader(http.StatusNotFound)
			}
		case "/api/pull":
			pullCount++
			modelPresentOnDisk = true
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer ollamaSrv.Close()

	driftedCR := &v1alpha1.OllamaModel{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "qwen-coder",
			Namespace:  "default",
			Finalizers: []string{ollamaFinalizer},
		},
		Spec: v1alpha1.OllamaModelSpec{
			ModelName: "qwen2.5-coder:1.5b",
		},
		Status: v1alpha1.OllamaModelStatus{
			Phase:   "Ready",
			Message: "Model loaded and ready on Metal GPU",
		},
	}

	typedClient, store := newFakeTypedClient(driftedCR)
	op := NewGPUOperator(nil, typedClient, ollama.NewClient(ollamaSrv.URL), "32")

	if err := op.reconcileModel(ctx, "default/qwen-coder"); err != nil {
		t.Fatalf("reconcile drift failed: %v", err)
	}
	if pullCount != 1 {
		t.Fatalf("expected 1 re-pull on drift, got %d", pullCount)
	}
	if store.model.Status.Phase != "Ready" {
		t.Fatalf("expected phase Ready after recovery, got %q", store.model.Status.Phase)
	}

	if err := op.reconcileModel(ctx, "default/qwen-coder"); err != nil {
		t.Fatalf("reconcile steady-state failed: %v", err)
	}
	if pullCount != 1 {
		t.Fatalf("expected no extra pull when model exists, got %d", pullCount)
	}
}
