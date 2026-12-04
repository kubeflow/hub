package inferenceservicecontroller

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/go-logr/logr"
	kservev1beta1 "github.com/kserve/kserve/pkg/apis/serving/v1beta1"
	"github.com/kubeflow/hub/pkg/openapi"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestReconcileWithoutPredictorModel(t *testing.T) {
	const (
		isvcIDLabel = "modelregistry.kubeflow.org/inference-service-id"
		regModelID  = "1"
		namespace   = "user-ns"
	)

	tests := []struct {
		name            string
		predictor       kservev1beta1.PredictorSpec
		expectedRuntime *string
	}{
		{
			name: "framework predictor with nil Model",
			predictor: kservev1beta1.PredictorSpec{
				SKLearn: &kservev1beta1.SKLearnSpec{},
			},
			expectedRuntime: nil,
		},
		{
			name: "custom containers predictor with nil Model",
			predictor: kservev1beta1.PredictorSpec{
				PodSpec: kservev1beta1.PodSpec{
					Containers: []corev1.Container{{Name: "kserve-container", Image: "example/model:v1"}},
				},
			},
			expectedRuntime: nil,
		},
		{
			name: "model predictor with explicit runtime",
			predictor: kservev1beta1.PredictorSpec{
				Model: &kservev1beta1.ModelSpec{
					Runtime: func() *string { s := "kserve-sklearnserver"; return &s }(),
				},
			},
			expectedRuntime: func() *string { s := "kserve-sklearnserver"; return &s }(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var createdPayload *openapi.InferenceServiceCreate

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/api/model_registry/v1alpha3/serving_environment":
					_, _ = w.Write([]byte(`{"id":"10","name":"user-ns"}`))
				case r.Method == http.MethodGet && r.URL.Path == "/api/model_registry/v1alpha3/inference_service":
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write([]byte(`{"code":"404","message":"not found"}`))
				case r.Method == http.MethodPost && r.URL.Path == "/api/model_registry/v1alpha3/inference_services":
					var payload openapi.InferenceServiceCreate
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
						t.Fatalf("failed to decode InferenceServiceCreate payload: %v", err)
					}
					createdPayload = &payload
					_, _ = w.Write([]byte(`{"id":"42","name":"isvc/uid-1","registeredModelId":"1","servingEnvironmentId":"10"}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()

			target, err := url.Parse(srv.URL)
			if err != nil {
				t.Fatal(err)
			}

			isvc := &kservev1beta1.InferenceService{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "isvc",
					Namespace: namespace,
					UID:       types.UID("uid-1"),
					Labels: map[string]string{
						tokenTestRegModelLabel: regModelID,
					},
				},
				Spec: kservev1beta1.InferenceServiceSpec{
					Predictor: tt.predictor,
				},
			}

			scheme := runtime.NewScheme()
			utilruntime.Must(clientgoscheme.AddToScheme(scheme))
			utilruntime.Must(kservev1beta1.AddToScheme(scheme))
			cli := fake.NewClientBuilder().
				WithScheme(scheme).
				WithObjects(isvc, mrService(tokenTestRegistriesNS)).
				Build()

			r := NewInferenceServiceController(
				cli,
				logr.Discard(),
				false,
				"",
				isvcIDLabel,
				tokenTestRegModelLabel,
				"modelregistry.kubeflow.org/model-version-id",
				tokenTestNamespaceLabel,
				"modelregistry.kubeflow.org/name",
				tokenTestURLAnnotation,
				"modelregistry.kubeflow.org/finalizer",
				"routing.kubeflow.org/external-address-rest",
				tokenTestRegistriesNS,
			)
			r.OverrideHTTPClient(&http.Client{Transport: rewriteToServer{target: target, next: http.DefaultTransport}})

			if _, err := r.Reconcile(context.Background(), ctrl.Request{
				NamespacedName: types.NamespacedName{Name: isvc.Name, Namespace: isvc.Namespace},
			}); err != nil {
				t.Fatalf("Reconcile returned unexpected error: %v", err)
			}

			if createdPayload == nil {
				t.Fatal("expected CreateInferenceService to be called")
			}
			if tt.expectedRuntime == nil {
				if createdPayload.Runtime != nil {
					t.Fatalf("expected nil Runtime, got %q", *createdPayload.Runtime)
				}
			} else if createdPayload.Runtime == nil || *createdPayload.Runtime != *tt.expectedRuntime {
				t.Fatalf("expected Runtime %q, got %v", *tt.expectedRuntime, createdPayload.Runtime)
			}

			updated := &kservev1beta1.InferenceService{}
			if err := cli.Get(context.Background(), types.NamespacedName{Name: isvc.Name, Namespace: isvc.Namespace}, updated); err != nil {
				t.Fatalf("failed to fetch updated InferenceService: %v", err)
			}
			if updated.Labels[isvcIDLabel] != "42" {
				t.Fatalf("expected %s label to be %q, got %q", isvcIDLabel, "42", updated.Labels[isvcIDLabel])
			}
		})
	}
}

func TestReconcilePropagatesContextCancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected HTTP call %s %s with canceled context", r.Method, r.URL.Path)
	}))
	defer srv.Close()

	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	isvc := &kservev1beta1.InferenceService{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "isvc",
			Namespace:  tokenTestUserNS,
			Finalizers: []string{"modelregistry.kubeflow.org/finalizer"},
			Labels: map[string]string{
				tokenTestRegModelLabel: "1",
			},
			Annotations: map[string]string{
				tokenTestURLAnnotation: srv.URL,
			},
		},
	}

	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(kservev1beta1.AddToScheme(scheme))
	cli := fake.NewClientBuilder().WithScheme(scheme).WithObjects(isvc).Build()

	r := NewInferenceServiceController(
		cli,
		logr.Discard(),
		false,
		"",
		"modelregistry.kubeflow.org/inference-service-id",
		tokenTestRegModelLabel,
		"modelregistry.kubeflow.org/model-version-id",
		tokenTestNamespaceLabel,
		"modelregistry.kubeflow.org/name",
		tokenTestURLAnnotation,
		"modelregistry.kubeflow.org/finalizer",
		"routing.kubeflow.org/external-address-rest",
		tokenTestRegistriesNS,
	)
	r.OverrideHTTPClient(&http.Client{Transport: rewriteToServer{target: target, next: http.DefaultTransport}})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// Note: fake client Get ignores ctx cancellation, so Reconcile reaches the
	// Model Registry HTTP call with the canceled ctx and must fail with context.Canceled.
	_, err = r.Reconcile(ctx, ctrl.Request{
		NamespacedName: types.NamespacedName{Name: isvc.Name, Namespace: isvc.Namespace},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled error, got %v", err)
	}
}
