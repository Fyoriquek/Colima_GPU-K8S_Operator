package controller

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func TestReconcileNode_AddsGPUCapacityIdempotently(t *testing.T) {
	ctx := context.Background()
	nodeObj := &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "colima"},
		Status: corev1.NodeStatus{
			Capacity: corev1.ResourceList{},
		},
	}
	fakeKube := k8sfake.NewSimpleClientset(nodeObj)

	fakeKube.PrependReactor("patch", "nodes", func(action k8stesting.Action) (bool, runtime.Object, error) {
		updated := nodeObj.DeepCopy()
		updated.Status.Capacity[corev1.ResourceName(GPUResourceName)] = resource.MustParse("32")
		_ = fakeKube.Tracker().Update(
			schema.GroupVersionResource{Group: "", Version: "v1", Resource: "nodes"},
			updated,
			"",
		)
		return true, updated, nil
	})

	op := NewGPUOperator(fakeKube, nil, nil, "32")

	if err := op.reconcileNode(ctx, "colima"); err != nil {
		t.Fatalf("unexpected error on first reconcile: %v", err)
	}

	node, err := fakeKube.CoreV1().Nodes().Get(ctx, "colima", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("failed to get node: %v", err)
	}
	if got := node.Status.Capacity[corev1.ResourceName(GPUResourceName)]; got.String() != "32" {
		t.Fatalf("expected capacity 32, got %s", got.String())
	}

	actionsBefore := len(fakeKube.Actions())
	if err := op.reconcileNode(ctx, "colima"); err != nil {
		t.Fatalf("unexpected error on second reconcile: %v", err)
	}
	if len(fakeKube.Actions()) != actionsBefore+1 {
		t.Fatalf("expected idempotent no-op without extra Patch, got actions: %v", fakeKube.Actions())
	}
}
