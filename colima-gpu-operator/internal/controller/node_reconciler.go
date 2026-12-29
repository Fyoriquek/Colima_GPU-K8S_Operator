package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"colima-gpu-operator/internal/metrics"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

const GPUResourceName = "apple.local/gpu"

func (o *GPUOperator) reconcileNode(ctx context.Context, nodeName string) error {
	node, err := o.clientset.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
	if err != nil {
		return err
	}

	// Ensure the Prometheus gauge always reflects our detected GPU cores, even on no-op restarts
	if coresFloat, err := strconv.ParseFloat(o.gpuCores, 64); err == nil {
		metrics.AdvertisedGPUCores.Set(coresFloat)
	}

	// Skip patching if capacity already matches our detected GPU cores (idempotency)
	if qty, exists := node.Status.Capacity[corev1.ResourceName(GPUResourceName)]; exists && qty.String() == o.gpuCores {
		return nil
	}

	// JSON Patch requires '/' in resource names to be escaped as '~1'
	patchBytes, err := json.Marshal([]map[string]string{{
		"op":    "add",
		"path":  "/status/capacity/apple.local~1gpu",
		"value": cOrO(o.gpuCores),
	}})
	if err != nil {
		return err
	}

	_, err = o.clientset.CoreV1().Nodes().Patch(
		ctx,
		nodeName,
		types.JSONPatchType,
		patchBytes,
		metav1.PatchOptions{},
		"status",
	)
	if err == nil {
		fmt.Printf("Patched node %q with %s=%s\n", nodeName, GPUResourceName, o.gpuCores)
	}
	return err
}

func cOrO(v string) string { return v }
