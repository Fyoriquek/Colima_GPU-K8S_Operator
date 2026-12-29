package controller

import (
	"context"
	"strings"
	"testing"

	"colima-gpu-operator/internal/metrics"
	"github.com/prometheus/client_golang/prometheus/testutil"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/tools/record"
)

func TestReconcilePod_EmitsActiveEventAndUpdatesMetrics(t *testing.T) {
	ctx := context.Background()
	gpuPod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "qwen-inference",
			Namespace: "default",
		},
		Spec: corev1.PodSpec{
			NodeName: "colima",
			Containers: []corev1.Container{
				{
					Name: "worker",
					Resources: corev1.ResourceRequirements{
						Limits: corev1.ResourceList{
							corev1.ResourceName(GPUResourceName): resource.MustParse("8"),
						},
					},
				},
			},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
		},
	}

	fakeKube := k8sfake.NewSimpleClientset(gpuPod)
	fakeRecorder := record.NewFakeRecorder(10)

	op := NewGPUOperator(fakeKube, nil, nil, "32")
	op.recorder = fakeRecorder

	if err := op.reconcilePod(ctx, "default/qwen-inference"); err != nil {
		t.Fatalf("reconcilePod failed: %v", err)
	}

	select {
	case event := <-fakeRecorder.Events:
		if !strings.Contains(event, "AppleGPUActive") || !strings.Contains(event, "8 apple.local/gpu") {
			t.Fatalf("unexpected event message: %q", event)
		}
	default:
		t.Fatalf("expected an AppleGPUActive event to be recorded, got none")
	}

	if got := testutil.ToFloat64(metrics.ActiveGPUPods); got != 1 {
		t.Fatalf("expected ActiveGPUPods=1, got %v", got)
	}
	if got := testutil.ToFloat64(metrics.AllocatedGPUCores); got != 8 {
		t.Fatalf("expected AllocatedGPUCores=8, got %v", got)
	}
}

func TestReconcilePod_EmitsUnschedulableWarning(t *testing.T) {
	ctx := context.Background()
	pendingPod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "gpu-overcommit",
			Namespace: "default",
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name: "worker",
					Resources: corev1.ResourceRequirements{
						Limits: corev1.ResourceList{
							corev1.ResourceName(GPUResourceName): resource.MustParse("64"),
						},
					},
				},
			},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodPending,
			Conditions: []corev1.PodCondition{
				{
					Type:    corev1.PodScheduled,
					Status:  corev1.ConditionFalse,
					Reason:  corev1.PodReasonUnschedulable,
					Message: "0/1 nodes are available: 1 Insufficient apple.local/gpu.",
				},
			},
		},
	}

	fakeKube := k8sfake.NewSimpleClientset(pendingPod)
	fakeRecorder := record.NewFakeRecorder(10)

	op := NewGPUOperator(fakeKube, nil, nil, "32")
	op.recorder = fakeRecorder

	if err := op.reconcilePod(ctx, "default/gpu-overcommit"); err != nil {
		t.Fatalf("reconcilePod failed: %v", err)
	}

	select {
	case event := <-fakeRecorder.Events:
		if !strings.Contains(event, "Warning") || !strings.Contains(event, "AppleGPUUnschedulable") {
			t.Fatalf("expected Warning AppleGPUUnschedulable event, got: %q", event)
		}
	default:
		t.Fatalf("expected Warning event to be recorded, got none")
	}
}

