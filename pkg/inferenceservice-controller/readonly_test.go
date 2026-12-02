package inferenceservicecontroller

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
)

type bodyError string

func (e bodyError) Error() string { return "403 Forbidden" }
func (e bodyError) Body() []byte  { return []byte(e) }

type wrappedBodyError struct {
	inner error
}

func (e wrappedBodyError) Error() string { return e.inner.Error() }
func (e wrappedBodyError) Unwrap() error { return e.inner }
func (e wrappedBodyError) Body() []byte  { return e.inner.(bodyError).Body() }

func TestClassifyRegistryWriteError(t *testing.T) {
	legacyMessage := "Model Registry is running in read-only mode."

	tests := []struct {
		name           string
		response       *http.Response
		err            error
		expectReadOnly bool
	}{
		{
			name:           "403 ReadOnly code is read-only regardless of message",
			response:       &http.Response{StatusCode: http.StatusForbidden},
			err:            bodyError(`{"code":"ReadOnly","message":"maintenance"}`),
			expectReadOnly: true,
		},
		{
			name:           "403 Forbidden code with legacy message is read-only",
			response:       &http.Response{StatusCode: http.StatusForbidden},
			err:            bodyError(`{"code":"Forbidden","message":"` + legacyMessage + `"}`),
			expectReadOnly: true,
		},
		{
			name:           "403 Forbidden code with permission-denied message is not read-only",
			response:       &http.Response{StatusCode: http.StatusForbidden},
			err:            bodyError(`{"code":"Forbidden","message":"permission denied"}`),
			expectReadOnly: false,
		},
		{
			name:           "403 with a different code is not read-only",
			response:       &http.Response{StatusCode: http.StatusForbidden},
			err:            bodyError(`{"code":"ReadOnlySomethingElse","message":"` + legacyMessage + `"}`),
			expectReadOnly: false,
		},
		{
			name:           "403 with invalid JSON is not read-only",
			response:       &http.Response{StatusCode: http.StatusForbidden},
			err:            bodyError(`<html>Forbidden</html>`),
			expectReadOnly: false,
		},
		{
			name:           "401 claiming ReadOnly is not read-only",
			response:       &http.Response{StatusCode: http.StatusUnauthorized},
			err:            bodyError(`{"code":"ReadOnly","message":"maintenance"}`),
			expectReadOnly: false,
		},
		{
			name:           "500 claiming ReadOnly is not read-only",
			response:       &http.Response{StatusCode: http.StatusInternalServerError},
			err:            bodyError(`{"code":"ReadOnly","message":"maintenance"}`),
			expectReadOnly: false,
		},
		{
			name:           "nil response with transport error is not read-only",
			response:       nil,
			err:            errors.New("connection refused"),
			expectReadOnly: false,
		},
		{
			name:           "403 ordinary error without Body is not read-only",
			response:       &http.Response{StatusCode: http.StatusForbidden},
			err:            errors.New("403 Forbidden"),
			expectReadOnly: false,
		},
		{
			name:           "nil error yields nil",
			response:       &http.Response{StatusCode: http.StatusForbidden},
			err:            nil,
			expectReadOnly: false,
		},
		{
			name:           "wrapped error implementing Body is recognized",
			response:       &http.Response{StatusCode: http.StatusForbidden},
			err:            wrappedBodyError{inner: bodyError(`{"code":"ReadOnly","message":"maintenance"}`)},
			expectReadOnly: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			original := tt.err
			got := classifyRegistryWriteError(tt.response, original)

			if tt.err == nil {
				if got != nil {
					t.Fatalf("expected nil, got %v", got)
				}
				return
			}

			if errors.Is(got, errRegistryReadOnly) != tt.expectReadOnly {
				t.Fatalf("read-only classification = %v, want %v (got %v)", errors.Is(got, errRegistryReadOnly), tt.expectReadOnly, got)
			}

			if !errors.Is(got, original) {
				t.Fatalf("classification must preserve the original error, got %v", got)
			}
		})
	}

	t.Run("positive case preserves cause for errors.As", func(t *testing.T) {
		original := bodyError(`{"code":"ReadOnly","message":"maintenance"}`)
		got := classifyRegistryWriteError(
			&http.Response{StatusCode: http.StatusForbidden}, original)
		if !errors.Is(got, errRegistryReadOnly) || !errors.Is(got, original) {
			t.Fatalf("expected read-only classification preserving cause, got %v", got)
		}
		var body interface {
			error
			Body() []byte
		}
		if !errors.As(got, &body) {
			t.Fatalf("expected underlying body error accessible via errors.As, got %v", got)
		}
		if string(body.Body()) != string(original) {
			t.Fatalf("expected original body preserved, got %s", body.Body())
		}
	})

	t.Run("wrapped error with fmt.Errorf formatting", func(t *testing.T) {
		inner := bodyError(`{"code":"ReadOnly","message":"maintenance"}`)
		got := classifyRegistryWriteError(
			&http.Response{StatusCode: http.StatusForbidden}, fmt.Errorf("create failed: %w", inner))
		if !errors.Is(got, errRegistryReadOnly) {
			t.Fatalf("expected read-only classification through wrapped error, got %v", got)
		}
	})
}
