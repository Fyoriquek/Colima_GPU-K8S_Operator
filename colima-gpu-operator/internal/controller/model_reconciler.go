package controller

import (
	"context"
	"fmt"
	"slices"
	"time"

	"colima-gpu-operator/pkg/apis/ai/v1alpha1"
	metrics "colima-gpu-operator/internal/metrics"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/tools/cache"
)

const ollamaFinalizer = "ai.apple.local/finalizer"

func (o *GPUOperator) reconcileModel(ctx context.Context, key string) error {
	ns, name, err := cache.SplitMetaNamespaceKey(key)
	if err != nil {
		return err
	}

	model := &v1alpha1.OllamaModel{}
	err = o.typedClient.Get().
		Namespace(ns).
		Resource(v1alpha1.ResourceName).
		Name(name).
		Do(ctx).
		Into(model)

	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	// 1. Handle deletion when DeletionTimestamp is set
	if !model.DeletionTimestamp.IsZero() {
		if slices.Contains(model.Finalizers, ollamaFinalizer) {
			if model.Spec.ReclaimPolicy == "Retain" {
				fmt.Printf("ReclaimPolicy is Retain: keeping %q on host disk\n", model.Spec.ModelName)
			} else {
				fmt.Printf("Deleting Ollama model %q from host disk...\n", model.Spec.ModelName)
				if err := o.ollamaClient.DeleteModel(ctx, model.Spec.ModelName); err != nil {
					return err
				}
				fmt.Printf("Deleted Ollama model %q\n", model.Spec.ModelName)
			}

			// Remove finalizer so Kubernetes completes the CR deletion
			copyModel := model.DeepCopy()
			copyModel.Finalizers = slices.DeleteFunc(copyModel.Finalizers, func(f string) bool {
				return f == ollamaFinalizer
			})
			return o.typedClient.Put().
				Namespace(ns).
				Resource(v1alpha1.ResourceName).
				Name(name).
				Body(copyModel).
				Do(ctx).
				Into(model)
		}

		metrics.ModelReady.DeleteLabelValues(ns, name, model.Spec.ModelName)
		return nil
	}

	// 2. Ensure finalizer is attached before pulling
	if !slices.Contains(model.Finalizers, ollamaFinalizer) {
		copyModel := model.DeepCopy()
		copyModel.Finalizers = append(copyModel.Finalizers, ollamaFinalizer)
		err := o.typedClient.Put().
			Namespace(ns).
			Resource(v1alpha1.ResourceName).
			Name(name).
			Body(copyModel).
			Do(ctx).
			Into(model)
		if err != nil {
			return err
		}
	}

	// 3. Pull model if not yet Ready
	// at this if, drift detection
	/*	if model.Status.Phase == "Ready" {
		return nil
	}
	*/

	if model.Status.Phase == "Ready"{
		exists, err := o.ollamaClient.ModelExists(ctx, model.Spec.ModelName)
		if err != nil {
			return fmt.Errorf("failed checking model existence: %w", err)
		}
		if exists{
			return nil
		}
		fmt.Printf("Drift detected: mwodel %q missing from Ollama, re-pulling for %s/%s...\n", model.Spec.ModelName, ns, name)
		metrics.DriftRecoveriesTotal.WithLabelValues(model.Spec.ModelName).Inc()
	}

	fmt.Printf("Pulling Ollama model %q for %s/%s...\n", model.Spec.ModelName, ns, name)
	if err := o.updateModelStatus(ctx, model, "Pulling", "Downloading model on Apple M1 Max GPU"); err != nil {
		return err
	}

	if err := o.ollamaClient.PullModel(ctx, model.Spec.ModelName); err != nil {
		_ = o.updateModelStatus(ctx, model, "Failed", err.Error())
		return err
	}
	

	fmt.Printf("Model %q is Ready!\n", model.Spec.ModelName)
	return o.updateModelStatus(ctx, model, "Ready", "Model loaded and ready on Metal GPU")

	//metrics
	metrics.ModelReady.WithLabelValues(ns, name, model.Spec.ModelName).Set(0)

	start := time.Now()

	if err := o.ollamaClient.PullModel(ctx, model.Spec.ModelName); err != nil{
		_ = o.updateModelStatus(ctx, model, "Failed", err.Error())
		return err
	}

	metrics.ModelPullDuration.WithLabelValues(model.Spec.ModelName).Observe(time.Since(start).Seconds())
	metrics.ModelReady.WithLabelValues(ns, name, model.Spec.ModelName).Set(1)

	return nil
}

func (o *GPUOperator) updateModelStatus(ctx context.Context, model *v1alpha1.OllamaModel, phase, message string) error {
	copyModel := model.DeepCopy()
	copyModel.Status.Phase = phase
	copyModel.Status.Message = message

	return o.typedClient.Put().
		Namespace(copyModel.Namespace).
		Resource(v1alpha1.ResourceName).
		Name(copyModel.Name).
		SubResource("status").
		Body(copyModel).
		Do(ctx).
		Into(model)
}

