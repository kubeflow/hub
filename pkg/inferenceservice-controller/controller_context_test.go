package inferenceservicecontroller

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/go-logr/logr"
	kservev1beta1 "github.com/kserve/kserve/pkg/apis/serving/v1beta1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestReconcilePropagatesContextCancellation(t *testing.T) {
	t.Run("create/update path aborts Model Registry calls when ctx is canceled", func(t *testing.T) {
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
	})

	t.Run("deletion path skips Model Registry HTTP call when ctx is canceled", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatalf("unexpected HTTP call %s %s with canceled context", r.Method, r.URL.Path)
		}))
		defer srv.Close()

		target, err := url.Parse(srv.URL)
		if err != nil {
			t.Fatal(err)
		}

		now := metav1.NewTime(time.Now())
		isvc := &kservev1beta1.InferenceService{
			ObjectMeta: metav1.ObjectMeta{
				Name:              "isvc-del",
				Namespace:         tokenTestUserNS,
				DeletionTimestamp: &now,
				Finalizers:        []string{"modelregistry.kubeflow.org/finalizer"},
				Labels: map[string]string{
					"modelregistry.kubeflow.org/inference-service-id": "99",
					tokenTestRegModelLabel:                            "1",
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

		if _, err := r.Reconcile(ctx, ctrl.Request{
			NamespacedName: types.NamespacedName{Name: isvc.Name, Namespace: isvc.Namespace},
		}); err != nil {
			t.Fatalf("expected best-effort deletion path to remove finalizer without error, got %v", err)
		}
	})
}
