# controller

The Model Registry controller synchronizes metadata for Kubeflow
InferenceServices (KServe) into the Model Registry. Serving
specifications, status, readiness, and inference traffic stay owned by
KServe; the controller only manages its own labels and finalizer.

## Getting Started

### Prerequisites
- go version v1.22.0+
- kubectl version v1.11.3+.
- Access to a Kubernetes v1.11.3+ cluster.

## Read-only mode

When the Model Registry runs with `MR_READ_ONLY=true`, it rejects
writes with HTTP 403 and the JSON error code `ReadOnly`:

```json
{"code":"ReadOnly","message":"Model Registry is running in read-only mode."}
```

Older registries report the same rejection with the code `Forbidden`.
The controller recognizes both the `ReadOnly` code and the legacy
`Forbidden` code combined with the exact read-only message, so it can
be updated before the registry.

Behavior while the registry is read-only:

- **Serving continues.** Inference traffic and the InferenceService
  spec and status are untouched.
- **Metadata synchronization is deferred.** A recognized read-only
  rejection is not a reconciliation error; the controller retries the
  pending write every five minutes. Kubernetes events on the
  InferenceService can trigger earlier attempts. Synchronization
  recovers automatically once writes are enabled — no controller
  restart is required.
- **Other failures remain errors.** Authorization failures (other
  403s), registry read errors, and transport errors fail
  reconciliation as before and never trigger unintended creates.
- **Deletion proceeds.** The registry finalizer is removed even when
  the registry rejects the state update, so InferenceServices are not
  blocked. The registry's metadata for a deleted InferenceService
  stays stale (desired state is not set to `UNDEPLOYED`); repair it
  manually if needed.
