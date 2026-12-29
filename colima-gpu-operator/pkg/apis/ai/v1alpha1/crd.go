package v1alpha1

import (
	"context"
	"fmt"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apiextensionsclientset "k8s.io/apiextensions-apiserver/pkg/client/clientset/clientset"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/rest"
)

func EnsureOllamaModelCRD(ctx context.Context, config *rest.Config) error {
	extClient, err := apiextensionsclientset.NewForConfig(config)
	if err != nil {
		return fmt.Errorf("failed to create apiextensions client: %w", err)
	}

	crdName := "ollamamodels.ai.apple.local"
	crd := &apiextensionsv1.CustomResourceDefinition{
		ObjectMeta: metav1.ObjectMeta{
			Name: crdName,
		},
		Spec: apiextensionsv1.CustomResourceDefinitionSpec{
			Group: "ai.apple.local",
			Names: apiextensionsv1.CustomResourceDefinitionNames{
				Kind:       "OllamaModel",
				ListKind:   "OllamaModelList",
				Plural:     "ollamamodels",
				Singular:   "ollamamodel",
				ShortNames: []string{"om"},
			},
			Scope: apiextensionsv1.NamespaceScoped,
			Versions: []apiextensionsv1.CustomResourceDefinitionVersion{
				{
					Name:    "v1alpha1",
					Served:  true,
					Storage: true,
					Subresources: &apiextensionsv1.CustomResourceSubresources{
						Status: &apiextensionsv1.CustomResourceSubresourceStatus{},
					},
					AdditionalPrinterColumns: []apiextensionsv1.CustomResourceColumnDefinition{
						{
							Name:     "Model",
							Type:     "string",
							JSONPath: ".spec.modelName",
						},
						{
							Name:     "Phase",
							Type:     "string",
							JSONPath: ".status.phase",
						},
						{
							Name:     "Age",
							Type:     "date",
							JSONPath: ".metadata.creationTimestamp",
						},
					},
					Schema: &apiextensionsv1.CustomResourceValidation{
						OpenAPIV3Schema: &apiextensionsv1.JSONSchemaProps{
							Type: "object",
							Properties: map[string]apiextensionsv1.JSONSchemaProps{
								"spec": {
									Type:     "object",
									Required: []string{"modelName"},
									Properties: map[string]apiextensionsv1.JSONSchemaProps{
										"modelName": {
											Type:        "string",
											Description: "Ollama model tag to pull (e.g., llama3.2, qwen2.5-coder:7b)",
										},
									},
								},
								"status": {
									Type: "object",
									Properties: map[string]apiextensionsv1.JSONSchemaProps{
										"phase":   {Type: "string"},
										"message": {Type: "string"},
									},
								},
								"reclamPolicy": {
									Type:	"string",
									Description: "Delete(default) removes model weights from Ollama on CR deletion; Retain keeps them",
									Enum: []apiextensionsv1.JSON{
										{Raw: []byte(`"Delete"`)},
										{Raw: []byte(`"Retain"`)},
									},
								},
							//
							},
						},
					},
				},
			},
		},
	}

	_, err = extClient.ApiextensionsV1().CustomResourceDefinitions().Create(ctx, crd, metav1.CreateOptions{})
	if err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("failed to create CRD: %w", err)
		}
		fmt.Printf("CRD %q already exists\n", crdName)
	} else {
		fmt.Printf("Created CRD %q\n", crdName)
	}

	// Wait until the API server registers and establishes the new endpoint
	return wait.PollUntilContextTimeout(ctx, 500*time.Millisecond, 15*time.Second, true, func(ctx context.Context) (bool, error) {
		curr, err := extClient.ApiextensionsV1().CustomResourceDefinitions().Get(ctx, crdName, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		for _, cond := range curr.Status.Conditions {
			if cond.Type == apiextensionsv1.Established && cond.Status == apiextensionsv1.ConditionTrue {
				return true, nil
			}
		}
		return false, nil
	})
}

