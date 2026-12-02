package inferenceservicecontroller

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// readOnlyRequeueAfter is how long the controller waits before retrying
// metadata synchronization after the registry rejects a write because it is
// running in read-only mode.
const readOnlyRequeueAfter = 5 * time.Minute

// readOnlyMessage is the message the registry sends when rejecting a write in
// read-only mode. It is matched together with the legacy "Forbidden" code for
// compatibility with registries that predate the "ReadOnly" code.
const readOnlyMessage = "Model Registry is running in read-only mode."

// errRegistryReadOnly marks registry write failures caused by the registry
// running in read-only mode. Reconciliation treats it as a deferral rather
// than an error.
var errRegistryReadOnly = errors.New("model registry is read-only")

// classifyRegistryWriteError returns the original error unless it positively
// identifies a read-only rejection: an HTTP 403 response whose error body
// carries either the "ReadOnly" code or the legacy "Forbidden" code combined
// with the exact read-only message. Recognized errors are wrapped so both
// errors.Is(err, errRegistryReadOnly) and errors.As on the underlying
// generated-client error work.
//
// The response body is not reread: the generated client already consumes and
// closes the original stream and retains it on the returned error.
func classifyRegistryWriteError(response *http.Response, err error) error {
	if err == nil || response == nil || response.StatusCode != http.StatusForbidden {
		return err
	}
	var body interface {
		error
		Body() []byte
	}
	if !errors.As(err, &body) {
		return err
	}
	var payload struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body.Body(), &payload) != nil {
		return err
	}
	if payload.Code == "ReadOnly" ||
		(payload.Code == "Forbidden" && payload.Message == readOnlyMessage) {
		return fmt.Errorf("%w: %w", errRegistryReadOnly, err)
	}
	return err
}
