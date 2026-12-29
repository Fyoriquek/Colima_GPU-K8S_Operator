package controller

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"sync"

	"colima-gpu-operator/pkg/apis/ai/v1alpha1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"
	restfake "k8s.io/client-go/rest/fake"
)

// inMemoryModelStore simulates the Kubernetes API server for typed RESTClient calls.
type inMemoryModelStore struct {
	mu    sync.Mutex
	model *v1alpha1.OllamaModel
	codec runtime.Codec
}

func newFakeTypedClient(initial *v1alpha1.OllamaModel) (*restfake.RESTClient, *inMemoryModelStore) {
	scheme := runtime.NewScheme()
	_ = v1alpha1.AddToScheme(scheme)
	codecs := serializer.NewCodecFactory(scheme)
	codec := codecs.LegacyCodec(v1alpha1.SchemeGroupVersion)

	store := &inMemoryModelStore{
		model: initial.DeepCopy(),
		codec: codec,
	}

	client := &restfake.RESTClient{
		GroupVersion:         v1alpha1.SchemeGroupVersion,
		NegotiatedSerializer: codecs.WithoutConversion(),
		Client: restfake.CreateHTTPClient(func(req *http.Request) (*http.Response, error) {
			store.mu.Lock()
			defer store.mu.Unlock()

			if req.Method == http.MethodPut && req.Body != nil {
				bodyBytes, _ := io.ReadAll(req.Body)
				updated := &v1alpha1.OllamaModel{}
				_ = json.Unmarshal(bodyBytes, updated)
				store.model = updated
			}

			respBytes, _ := runtime.Encode(store.codec, store.model)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewReader(respBytes)),
			}, nil
		}),
	}
	return client, store
}
