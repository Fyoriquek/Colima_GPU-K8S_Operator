package controller

import (
	"context"
	"fmt"

	"colima-gpu-operator/internal/metrics"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/cache"
)

func (o *GPUOperator) reconcilePod(ctx context.Context, key string) error {
	ns, name, err := cache.SplitMetaNamespaceKey(key)
	if err != nil {
		return err
	}

	pod, err := o.clientset.CoreV1().Pods(ns).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		o.refreshPodMetrics(ctx)
		return nil
	}
	if err != nil {
		return err
	}

	gpuRequested := extractPodGPURequest(pod)
	if gpuRequested == 0 {
		return nil
	}

	// Emit Kubernetes Events onto the Pod based on its scheduling/lifecycle phase
	switch pod.Status.Phase {
	case corev1.PodPending:
		for _, cond := range pod.Status.Conditions {
			if cond.Type == corev1.PodScheduled && cond.Status == corev1.ConditionFalse && cond.Reason == corev1.PodReasonUnschedulable {
				o.recorder.Eventf(pod, corev1.EventTypeWarning, "AppleGPUUnschedulable",
					"Pod %s/%s requesting %d %s cores cannot be scheduled: %s",
					ns, name, gpuRequested, GPUResourceName, cond.Message)
			}
		}
	case corev1.PodRunning:
		o.recorder.Eventf(pod, corev1.EventTypeNormal, "AppleGPUActive",
			"Pod %s/%s is running with %d %s cores on node %s",
			ns, name, gpuRequested, GPUResourceName, pod.Spec.NodeName)
	case corev1.PodSucceeded, corev1.PodFailed:
		fmt.Printf("GPU Pod %s/%s finished (phase=%s), releasing %d %s cores\n",
			ns, name, pod.Status.Phase, gpuRequested, GPUResourceName)
	}

	o.refreshPodMetrics(ctx)
	return nil
}

// extractPodGPURequest sums apple.local/gpu limits (or requests) across all containers in a Pod.
func extractPodGPURequest(pod *corev1.Pod) int64 {
	var total int64
	resName := corev1.ResourceName(GPUResourceName)
	for _, c := range pod.Spec.Containers {
		if qty, ok := c.Resources.Limits[resName]; ok {
			total += qty.Value()
		} else if qty, ok := c.Resources.Requests[resName]; ok {
			total += qty.Value()
		}
	}
	return total
}

// refreshPodMetrics updates Prometheus gauges for active GPU pods and total allocated cores.
func (o *GPUOperator) refreshPodMetrics(ctx context.Context) {
	podList, err := o.clientset.CoreV1().Pods(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return
	}

	var activePods, allocatedCores int64
	for i := range podList.Items {
		p := &podList.Items[i]
		if p.Status.Phase == corev1.PodRunning || p.Status.Phase == corev1.PodPending {
			if req := extractPodGPURequest(p); req > 0 {
				if p.Status.Phase == corev1.PodRunning {
					activePods++
					allocatedCores += req
				}
			}
		}
	}

	metrics.ActiveGPUPods.Set(float64(activePods))
	metrics.AllocatedGPUCores.Set(float64(allocatedCores))
}
