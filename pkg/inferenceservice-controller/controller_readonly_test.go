package inferenceservicecontroller

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/go-logr/logr"
	kservev1beta1 "github.com/kserve/kserve/pkg/apis/serving/v1beta1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	apis "knative.dev/pkg/apis"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const (
	readOnlyTestISVCIDLabel = "modelregistry.kubeflow.org/inference-service-id"
	readOnlyTestFinalizer   = "modelregistry.kubeflow.org/finalizer"

	newReadOnlyPayload    = `{"code":"ReadOnly","message":"Model Registry is running in read-only mode."}`
	legacyReadOnlyPayload = `{"code":"Forbidden","message":"Model Registry is running in read-only mode."}`
	ordinaryForbiddenBody = `{"code":"Forbidden","message":"permission denied"}`

	readOnlyTestISVCURL = "http://isvc.user-ns.example.com"
	readOnlyTestMRISvc  = `{"id":"42","name":"isvc/fixed-uid","registeredModelId":"1","servingEnvironmentId":"7","desiredState":"DEPLOYED","customProperties":{"url":{"metadataType":"MetadataStringValue","string_value":"http://old.example.com"}}}`
)

// captureSink records log entries so tests can assert on controller logging.
type captureSink struct {
	mu     sync.Mutex
	infos  []string
	errors []string
}

func (c *captureSink) Init(logr.RuntimeInfo) {}
func (c *captureSink) Enabled(int) bool      { return true }

func (c *captureSink) Info(level int, msg string, kv ...any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.infos = append(c.infos, msg)
}

func (c *captureSink) Error(err error, msg string, kv ...any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.errors = append(c.errors, msg)
}

func (c *captureSink) WithValues(kv ...any) logr.LogSink { return c }
func (c *captureSink) WithName(string) logr.LogSink      { return c }

func (c *captureSink) snapshot() (infos, errs []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string{}, c.infos...), append([]string{}, c.errors...)
}

// fakeRegistry is an HTTP model registry that can serve reads, reject or
// accept writes, and record every request it receives.
type fakeRegistry struct {
	mu       sync.Mutex
	requests []string

	writable        bool
	writePayload    string // body used when rejecting writes
	servingEnvFound bool
	servingEnvFail  bool // when true, serving environment routes fail if called
	findISvcFound   bool
	mrISvcID        string
	readFailStatus  int // when nonzero, every GET fails with this status
}

func (f *fakeRegistry) record(method, path string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, method+" "+path)
}

func (f *fakeRegistry) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.requests...)
}

func (f *fakeRegistry) setWritable(writable bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writable = writable
}

func (f *fakeRegistry) resetRequests() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = nil
}

func (f *fakeRegistry) rejectWrite(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusForbidden)
	fmt.Fprint(w, f.writePayload)
}

func (f *fakeRegistry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.record(r.Method, r.URL.Path)
	w.Header().Set("Content-Type", "application/json")

	if r.Method == http.MethodGet && f.readFailStatus != 0 {
		w.WriteHeader(f.readFailStatus)
		return
	}

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/model_registry/v1alpha3/serving_environment":
		if f.servingEnvFail {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"code":"Internal","message":"serving environment routes must not be called"}`)
			return
		}
		if f.servingEnvFound {
			fmt.Fprint(w, `{"name":"user-ns","id":"7"}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"code":"Not Found","message":"entity not found"}`)

	case r.Method == http.MethodPost && r.URL.Path == "/api/model_registry/v1alpha3/serving_environments":
		if f.servingEnvFail {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"code":"Internal","message":"serving environment routes must not be called"}`)
			return
		}
		if !f.writable {
			f.rejectWrite(w)
			return
		}
		fmt.Fprint(w, `{"name":"user-ns","id":"7"}`)

	case r.Method == http.MethodGet && r.URL.Path == "/api/model_registry/v1alpha3/inference_service":
		if f.findISvcFound {
			fmt.Fprint(w, readOnlyTestMRISvc)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"code":"Not Found","message":"entity not found"}`)

	case r.Method == http.MethodGet && r.URL.Path == "/api/model_registry/v1alpha3/inference_services/"+f.mrISvcID:
		fmt.Fprint(w, readOnlyTestMRISvc)

	case r.Method == http.MethodPost && r.URL.Path == "/api/model_registry/v1alpha3/inference_services":
		if !f.writable {
			f.rejectWrite(w)
			return
		}
		fmt.Fprint(w, `{"id":"99","name":"isvc/fixed-uid","registeredModelId":"1","servingEnvironmentId":"7"}`)

	case r.Method == http.MethodPatch && r.URL.Path == "/api/model_registry/v1alpha3/inference_services/"+f.mrISvcID:
		if !f.writable {
			f.rejectWrite(w)
			return
		}
		fmt.Fprint(w, readOnlyTestMRISvc)

	default:
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprintf(w, `{"code":"Not Found","message":"unexpected %s %s"}`, r.Method, r.URL.Path)
	}
}

// readOnlyISVC builds an InferenceService carrying registry labels and a
// nonnil predictor model. Its URL annotation is pointed at the fake registry
// by newReadOnlyFixture.
func readOnlyISVC(idLabel string, extra func(*kservev1beta1.InferenceService)) *kservev1beta1.InferenceService {
	labels := map[string]string{}
	if idLabel != "" {
		labels[readOnlyTestISVCIDLabel] = idLabel
	}

	isvc := newISVC(labels, map[string]string{tokenTestURLAnnotation: "unset"})
	isvc.Spec = kservev1beta1.InferenceServiceSpec{
		Predictor: kservev1beta1.PredictorSpec{
			Model: &kservev1beta1.ModelSpec{
				ModelFormat: kservev1beta1.ModelFormat{Name: "onnx"},
			},
		},
	}
	isvc.Status.URL = apis.HTTP("isvc.user-ns.example.com")
	if extra != nil {
		extra(isvc)
	}
	return isvc
}

type readOnlyFixture struct {
	registry   *fakeRegistry
	server     *httptest.Server
	sink       *captureSink
	controller *InferenceServiceController
	k8s        client.Client
}

// newReadOnlyFixture starts a fake registry and builds a controller wired to
// it through the isvc's URL annotation. interceptors, when set, is applied to
// the fake Kubernetes client.
func newReadOnlyFixture(t *testing.T, isvc *kservev1beta1.InferenceService, registry *fakeRegistry, interceptors interceptor.Funcs) *readOnlyFixture {
	t.Helper()

	server := httptest.NewServer(registry)
	t.Cleanup(server.Close)

	// Point the isvc's URL annotation at the fake registry before the client
	// is built so intercepted updates are not needed during setup.
	isvc.Annotations[tokenTestURLAnnotation] = server.URL

	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(kservev1beta1.AddToScheme(scheme))

	cli := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(isvc).
		WithInterceptorFuncs(interceptors).
		Build()

	sink := &captureSink{}

	r := NewInferenceServiceController(
		cli,
		logr.New(sink),
		false,
		"",
		readOnlyTestISVCIDLabel,
		tokenTestRegModelLabel,
		"modelregistry.kubeflow.org/model-version-id",
		tokenTestNamespaceLabel,
		"modelregistry.kubeflow.org/name",
		tokenTestURLAnnotation,
		readOnlyTestFinalizer,
		"routing.kubeflow.org/external-address-rest",
		tokenTestRegistriesNS,
	)
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	r.OverrideHTTPClient(&http.Client{Transport: rewriteToServer{target: target, next: http.DefaultTransport}})

	return &readOnlyFixture{
		registry:   registry,
		server:     server,
		sink:       sink,
		controller: r,
		k8s:        cli,
	}
}

func (f *readOnlyFixture) reconcile(t *testing.T) (ctrl.Result, error) {
	t.Helper()
	return f.controller.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: "isvc", Namespace: tokenTestUserNS},
	})
}

func (f *readOnlyFixture) getISVC(t *testing.T) *kservev1beta1.InferenceService {
	t.Helper()
	isvc := &kservev1beta1.InferenceService{}
	if err := f.k8s.Get(context.Background(), types.NamespacedName{Name: "isvc", Namespace: tokenTestUserNS}, isvc); err != nil {
		t.Fatal(err)
	}
	return isvc
}

func assertDeferred(t *testing.T, result ctrl.Result, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("read-only synchronization should be deferred: %v", err)
	}
	if result.RequeueAfter != readOnlyRequeueAfter {
		t.Fatalf("unexpected retry result: %+v", result)
	}
}

func assertSpecStatusUnchanged(t *testing.T, specBefore kservev1beta1.InferenceServiceSpec, statusBefore kservev1beta1.InferenceServiceStatus, after *kservev1beta1.InferenceService) {
	t.Helper()
	if !reflect.DeepEqual(specBefore, after.Spec) {
		t.Fatalf("serving spec changed:\nbefore: %+v\nafter:  %+v", specBefore, after.Spec)
	}
	if !reflect.DeepEqual(statusBefore, after.Status) {
		t.Fatalf("serving status changed:\nbefore: %+v\nafter:  %+v", statusBefore, after.Status)
	}
}

func assertReadOnlyDeferralLogged(t *testing.T, sink *captureSink) {
	t.Helper()
	infos, errs := sink.snapshot()
	if len(errs) != 0 {
		t.Fatalf("expected no error-level logs for a read-only deferral, got %v", errs)
	}
	found := false
	for _, msg := range infos {
		if strings.Contains(msg, "read-only") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected an informational read-only deferral log, got %v", infos)
	}
}

func containsRequest(t *testing.T, requests []string, want string) bool {
	t.Helper()
	return slices.Contains(requests, want)
}

func TestReadOnlyReconcile(t *testing.T) {
	tests := []struct {
		name string
		// writePayload is the rejection body the registry returns for writes.
		writePayload string
		// setup configures the fake registry for the case.
		setup func(*fakeRegistry)
		// isvc builds the InferenceService under test.
		isvc func() *kservev1beta1.InferenceService
		// expectWrite is the final write request the controller must reach.
		expectWrite string
		// existingID: when true, the isvc keeps its registry ID label after
		// the failed write; when false, no ID label may be invented.
		existingID bool
	}{
		{
			name:         "missing serving environment, new payload",
			writePayload: newReadOnlyPayload,
			setup:        func(f *fakeRegistry) { f.servingEnvFound = false },
			isvc:         func() *kservev1beta1.InferenceService { return readOnlyISVC("", nil) },
			expectWrite:  "POST /api/model_registry/v1alpha3/serving_environments",
			existingID:   false,
		},
		{
			name:         "missing serving environment, legacy payload",
			writePayload: legacyReadOnlyPayload,
			setup:        func(f *fakeRegistry) { f.servingEnvFound = false },
			isvc:         func() *kservev1beta1.InferenceService { return readOnlyISVC("", nil) },
			expectWrite:  "POST /api/model_registry/v1alpha3/serving_environments",
			existingID:   false,
		},
		{
			name:         "missing registry inference service, new payload",
			writePayload: newReadOnlyPayload,
			setup: func(f *fakeRegistry) {
				f.servingEnvFound = true
				f.findISvcFound = false
			},
			isvc:        func() *kservev1beta1.InferenceService { return readOnlyISVC("", nil) },
			expectWrite: "POST /api/model_registry/v1alpha3/inference_services",
			existingID:  false,
		},
		{
			name:         "missing registry inference service, legacy payload",
			writePayload: legacyReadOnlyPayload,
			setup: func(f *fakeRegistry) {
				f.servingEnvFound = true
				f.findISvcFound = false
			},
			isvc:        func() *kservev1beta1.InferenceService { return readOnlyISVC("", nil) },
			expectWrite: "POST /api/model_registry/v1alpha3/inference_services",
			existingID:  false,
		},
		{
			name:         "changed url, new payload",
			writePayload: newReadOnlyPayload,
			setup: func(f *fakeRegistry) {
				f.servingEnvFound = true
				f.mrISvcID = "42"
			},
			isvc:        func() *kservev1beta1.InferenceService { return readOnlyISVC("42", nil) },
			expectWrite: "PATCH /api/model_registry/v1alpha3/inference_services/42",
			existingID:  true,
		},
		{
			name:         "changed url, legacy payload",
			writePayload: legacyReadOnlyPayload,
			setup: func(f *fakeRegistry) {
				f.servingEnvFound = true
				f.mrISvcID = "42"
			},
			isvc:        func() *kservev1beta1.InferenceService { return readOnlyISVC("42", nil) },
			expectWrite: "PATCH /api/model_registry/v1alpha3/inference_services/42",
			existingID:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registry := &fakeRegistry{writePayload: tt.writePayload}
			tt.setup(registry)

			isvc := tt.isvc()
			specBefore, statusBefore := isvc.Spec, isvc.Status

			fixture := newReadOnlyFixture(t, isvc, registry, interceptor.Funcs{})

			result, err := fixture.reconcile(t)
			assertDeferred(t, result, err)

			requests := registry.recorded()
			if !containsRequest(t, requests, tt.expectWrite) {
				t.Fatalf("expected request %q to reach the registry, got %v", tt.expectWrite, requests)
			}

			after := fixture.getISVC(t)
			assertSpecStatusUnchanged(t, specBefore, statusBefore, after)
			_, hasID := after.Labels[readOnlyTestISVCIDLabel]
			if tt.existingID && !hasID {
				t.Fatalf("existing registry ID label was lost: %v", after.Labels)
			}
			if !tt.existingID && hasID {
				t.Fatalf("registry ID label invented after failed creation: %v", after.Labels)
			}

			assertReadOnlyDeferralLogged(t, fixture.sink)
		})
	}
}

func TestReadOnlyReconcileUnchangedURL(t *testing.T) {
	registry := &fakeRegistry{servingEnvFound: true, mrISvcID: "42", writePayload: newReadOnlyPayload}

	isvc := readOnlyISVC("42", func(isvc *kservev1beta1.InferenceService) {
		// Match the URL stored in the registry so no update is needed.
		isvc.Status.URL = apis.HTTP("old.example.com")
	})
	specBefore, statusBefore := isvc.Spec, isvc.Status

	fixture := newReadOnlyFixture(t, isvc, registry, interceptor.Funcs{})

	result, err := fixture.reconcile(t)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result != (ctrl.Result{}) {
		t.Fatalf("expected zero result, got %+v", result)
	}

	for _, req := range registry.recorded() {
		if strings.HasPrefix(req, "POST") || strings.HasPrefix(req, "PATCH") {
			t.Fatalf("no write expected for unchanged URL, got %v", registry.recorded())
		}
	}

	assertSpecStatusUnchanged(t, specBefore, statusBefore, fixture.getISVC(t))
}

func TestReadOnlyReconcileAuthorizationFailure(t *testing.T) {
	registry := &fakeRegistry{
		writePayload:    ordinaryForbiddenBody,
		servingEnvFound: true,
		findISvcFound:   false,
	}

	isvc := readOnlyISVC("", nil)

	fixture := newReadOnlyFixture(t, isvc, registry, interceptor.Funcs{})

	result, err := fixture.reconcile(t)
	if err == nil {
		t.Fatalf("an ordinary 403 must remain a reconciliation error")
	}
	if errors.Is(err, errRegistryReadOnly) {
		t.Fatalf("ordinary authorization failure must not be classified as read-only: %v", err)
	}
	if result.RequeueAfter != 0 {
		t.Fatalf("no read-only delayed retry expected, got %+v", result)
	}
}

func TestReadOnlyReconcileReadFailure(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusInternalServerError} {
		t.Run(fmt.Sprintf("GET returns %d", status), func(t *testing.T) {
			registry := &fakeRegistry{
				writePayload:   newReadOnlyPayload,
				readFailStatus: status,
			}

			isvc := readOnlyISVC("", nil)

			fixture := newReadOnlyFixture(t, isvc, registry, interceptor.Funcs{})

			result, err := fixture.reconcile(t)
			if err == nil {
				t.Fatalf("registry read failure must remain a reconciliation error")
			}
			if errors.Is(err, errRegistryReadOnly) {
				t.Fatalf("read failure must not be classified as read-only: %v", err)
			}
			if result.RequeueAfter != 0 {
				t.Fatalf("no delayed retry expected for read failure, got %+v", result)
			}
			for _, req := range registry.recorded() {
				if strings.HasPrefix(req, "POST") || strings.HasPrefix(req, "PATCH") {
					t.Fatalf("no create must follow a failed read, got %v", registry.recorded())
				}
			}
		})
	}
}

func TestReadOnlyReconcileDeletion(t *testing.T) {
	for name, payload := range map[string]string{"new payload": newReadOnlyPayload, "legacy payload": legacyReadOnlyPayload} {
		t.Run(name, func(t *testing.T) {
			registry := &fakeRegistry{
				writePayload:    payload,
				servingEnvFound: true,
				mrISvcID:        "42",
			}

			now := metav1.Now()
			isvc := readOnlyISVC("42", func(isvc *kservev1beta1.InferenceService) {
				isvc.Finalizers = []string{readOnlyTestFinalizer}
				isvc.DeletionTimestamp = &now
			})

			fixture := newReadOnlyFixture(t, isvc, registry, interceptor.Funcs{})

			result, err := fixture.reconcile(t)
			if err != nil {
				t.Fatalf("deletion must proceed despite read-only rejection: %v", err)
			}
			if result != (ctrl.Result{}) {
				t.Fatalf("deletion needs no scheduled metadata retry, got %+v", result)
			}

			if !containsRequest(t, registry.recorded(), "PATCH /api/model_registry/v1alpha3/inference_services/42") {
				t.Fatalf("expected the deletion PATCH to be attempted, got %v", registry.recorded())
			}

			// With the only finalizer removed, the fake client no longer
			// finds the object.
			err = fixture.k8s.Get(context.Background(), types.NamespacedName{Name: "isvc", Namespace: tokenTestUserNS}, &kservev1beta1.InferenceService{})
			if err == nil {
				t.Fatalf("expected the InferenceService to be deleted after finalizer removal")
			}

			_, errs := fixture.sink.snapshot()
			if len(errs) != 0 {
				t.Fatalf("read-only rejection during deletion must be informational, got error logs %v", errs)
			}
		})
	}
}

func TestReadOnlyReconcileFinalizerUpdateFailure(t *testing.T) {
	registry := &fakeRegistry{
		writePayload:    newReadOnlyPayload,
		servingEnvFound: true,
		mrISvcID:        "42",
	}

	now := metav1.Now()
	isvc := readOnlyISVC("42", func(isvc *kservev1beta1.InferenceService) {
		isvc.Finalizers = []string{readOnlyTestFinalizer}
		isvc.DeletionTimestamp = &now
	})

	updateErr := fmt.Errorf("injected kubernetes update failure")
	fixture := newReadOnlyFixture(t, isvc, registry, interceptor.Funcs{
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			return updateErr
		},
	})

	result, err := fixture.reconcile(t)
	if err == nil {
		t.Fatalf("a Kubernetes finalizer-update failure must propagate, got result %+v", result)
	}
	if !errors.Is(err, updateErr) {
		t.Fatalf("expected the injected Kubernetes error, got %v", err)
	}
}

func TestReadOnlyReconcileRecovery(t *testing.T) {
	registry := &fakeRegistry{
		writePayload:    newReadOnlyPayload,
		servingEnvFound: true,
		findISvcFound:   false,
	}

	isvc := readOnlyISVC("", nil)

	fixture := newReadOnlyFixture(t, isvc, registry, interceptor.Funcs{})

	result, err := fixture.reconcile(t)
	assertDeferred(t, result, err)

	// Make the registry writable and reconcile again without any restart.
	registry.setWritable(true)
	registry.resetRequests()

	result, err = fixture.reconcile(t)
	if err != nil {
		t.Fatalf("expected synchronization to succeed after writes are enabled: %v", err)
	}
	if result != (ctrl.Result{}) {
		t.Fatalf("expected zero result after recovery, got %+v", result)
	}

	if !containsRequest(t, registry.recorded(), "POST /api/model_registry/v1alpha3/inference_services") {
		t.Fatalf("expected the pending create to succeed after recovery, got %v", registry.recorded())
	}

	after := fixture.getISVC(t)
	if got := after.Labels[readOnlyTestISVCIDLabel]; got != "99" {
		t.Fatalf("expected the new registry ID label to be applied, got %q", got)
	}
}

func TestReadOnlyReconcileExistingIDSkipsServingEnvironment(t *testing.T) {
	t.Run("matching url needs only the registry GET", func(t *testing.T) {
		registry := &fakeRegistry{
			writePayload:   newReadOnlyPayload,
			servingEnvFail: true,
			mrISvcID:       "42",
		}

		isvc := readOnlyISVC("42", func(isvc *kservev1beta1.InferenceService) {
			// Match the URL stored in the registry so no update is needed.
			isvc.Status.URL = apis.HTTP("old.example.com")
		})

		fixture := newReadOnlyFixture(t, isvc, registry, interceptor.Funcs{})

		result, err := fixture.reconcile(t)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if result != (ctrl.Result{}) {
			t.Fatalf("expected zero result, got %+v", result)
		}

		requests := registry.recorded()
		if len(requests) != 1 || requests[0] != "GET /api/model_registry/v1alpha3/inference_services/42" {
			t.Fatalf("expected only the registry InferenceService GET, got %v", requests)
		}
	})

	t.Run("changed url needs the registry GET and PATCH only", func(t *testing.T) {
		registry := &fakeRegistry{
			writePayload:   newReadOnlyPayload,
			servingEnvFail: true,
			mrISvcID:       "42",
		}

		isvc := readOnlyISVC("42", nil)

		fixture := newReadOnlyFixture(t, isvc, registry, interceptor.Funcs{})

		result, err := fixture.reconcile(t)
		assertDeferred(t, result, err)

		requests := registry.recorded()
		expected := []string{
			"GET /api/model_registry/v1alpha3/inference_services/42",
			"PATCH /api/model_registry/v1alpha3/inference_services/42",
		}
		if !reflect.DeepEqual(requests, expected) {
			t.Fatalf("expected only the registry InferenceService GET and PATCH, got %v", requests)
		}
	})
}
