# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

This is a Kubernetes operator that provides multi-tenant telemetry data collection and routing. It deploys and configures:
- **OpenTelemetry Collector** (DaemonSet) — collects logs, metrics, and traces from containers
- **Routing infrastructure** — tenant-based isolation and subscription-driven data routing

Cluster operators define `Collector` and `Tenant` CRDs to set up multi-tenant isolation. Users define `Subscription` and `Output` CRDs to route telemetry data to destinations via OTLP, Fluentforward, or local file outputs.

## Project Structure

```
telemetry-controller/
├── .github/                               # GitHub Actions workflows
├── api/telemetry/v1alpha1/                # CRD type definitions
│   ├── common.go                          # Shared types (NamespacedName helper)
│   ├── collector_types.go                 # Global OTEL Collector DaemonSet configuration
│   ├── tenant_types.go                    # Routing rules and namespace selectors
│   ├── subscription_types.go              # User-defined data selection and outputs
│   ├── output_types.go                    # Output types (OTLP, file, fluentforward, etc.)
│   ├── bridge_types.go                    # Cross-tenant routing
│   └── otlp_config.go                     # OTLP component configuration models (mainly used for outputs)
├── charts/telemetry-controller/           # Helm chart (CRDs synced via make manifests)
├── cmd/main.go                            # Operator entry point (controller manager setup)
├── controllers/telemetry/
│   ├── collector_controller.go            # Manages Collector CR and OTEL configuration
│   └── route_controller.go                # Manages Tenants and watches Subscriptions/Outputs
├── e2e/                                   # KIND-based bash e2e test suites
└── pkg/
    ├── resources/
    │   ├── manager/                       # CR manager abstractions (extends BaseManager)
    │   │   ├── bridge_manager.go
    │   │   ├── collector_manager.go
    │   │   ├── manager.go                 # CRUD operations and logging
    │   │   └── tenant_resource_manager.go # Collector-specific orchestration
    │   ├── otel_conf_gen/                 # OpenTelemetry Collector config generator
    │   │   ├── pipeline/
    │   │   │   └── components/            # Receivers, processors, connectors, exporters
    │   │   ├── otel_conf_gen.go           # OTEL config generation entry point
    │   │   └── validator/                 # Configuration validation
    │   └── problem/                       # Problem/issue tracking for status conditions
    └── sdk/
        ├── model/
        └── utils/                         # Helper functions
```

## Module Structure

The repository contains a single Go module (`go.mod`) for the operator binary, controllers, API types, and resource generators. All types are in `api/telemetry/v1alpha1/`.

## Build & Development Commands

```bash
# Build operator binary
make build

# Verify no uncommitted generated files (useful in CI)
make check-diff

# Full generation cycle after any API type change (codegen + fmt + manifests)
make generate

# Format all code
make fmt

# Run go vet
make vet

# Run all linters (golangci-lint)
make lint
make lint-fix   # auto-fix issues

# Run all tests
make test

# Run a single test
go test -run TestName -v ./controllers/telemetry/...
# or for pkg tests:
go test -run TestName -v ./pkg/resources/...

# Run e2e tests on KIND cluster
make test-e2e

# Install CRDs into cluster
make install

# Remove CRDs from cluster
make uninstall

# Run operator locally (hot-reload during development)
make run

# Build and deploy to cluster
make docker-build IMG=telemetry-controller:latest
kind load docker-image telemetry-controller:latest
make deploy IMG=telemetry-controller:latest

# Remove controller from cluster
make undeploy


# Run with delve debugger (remote debug on :2345)
make run-delve
```

## Architecture

### CRD API (`api/telemetry/v1alpha1/`)

Core resource types:
- **`Collector`** — cluster-scoped root resource; defines global OTEL Collector DaemonSet settings and tenant selection via `tenantSelector`
- **`Tenant`** — cluster-scoped routing rules with namespace selectors:
  - `logSourceNamespaceSelectors` — where logs originate
  - `subscriptionNamespaceSelectors` — where users can create subscriptions
  - `routeConfig` — routing connector configuration (default pipelines, error handling)
  - `persistence` — optional file storage configuration for buffering
- **`Bridge`** — cluster-scoped advanced routing for cross-tenant scenarios
- **`Subscription`** — namespace-scoped data selection rules with output references; users create these in their tenant's allowed namespaces
- **`Output`** — namespace-scoped telemetry destinations; see `api/telemetry/v1alpha1/output_types.go` for supported exporter types

### Controllers (`controllers/telemetry/`)

- **`CollectorReconciler`** — primary reconciler; orchestrates:
  - OTEL Collector DaemonSet creation/update
  - ConfigMap generation from Tenant/Subscription/Output routing rules
  - RBAC (ServiceAccount, ClusterRole, ClusterRoleBinding)
  - Integration with opentelemetry-operator via `OpenTelemetryCollector` CR
- **`RouteController`** — watches Tenants, Subscriptions, Outputs, Bridges, and Collectors to trigger Collector reconciliation when routing rules change

### Resource Generation (`pkg/resources/`)

- `manager/` — Manager pattern abstractions:
  - `BaseManager` — CRUD operations, logging, error handling
  - `CollectorManager` — extends BaseManager with Collector-specific methods; see `pkg/resources/manager/collector_manager.go`
- `otel_conf_gen/` — OTEL Collector configuration generator:
  - `pipeline/components/` — receiver, processor, connector, exporter generators
  - `validator/` — checks component ID format and pipeline wiring of the generated configuration; it does not check the keys or values inside a component
- `problem/` — Problem tracking for status conditions (severity levels, descriptions)

### Key Patterns

**Manager Pattern**: Controllers use manager wrappers that extend `BaseManager` for consistent CRUD operations:
```go
collectorManager := &manager.CollectorManager{
    BaseManager: manager.NewBaseManager(r.Client, log.FromContext(ctx)),
}
```

**Immutability**: CRITICAL — this codebase follows immutable data patterns. Never mutate objects in place:
```go
// WRONG
obj.Spec.Field = value

// CORRECT
newObj := obj.DeepCopy()
newObj.Spec.Field = value
```

**Status Management**: All CRs use structured status with:
- `State` field (`StateReady`, `StateFailed`) from `pkg/sdk/model/state`
- `Problems` array (severity, description) from `pkg/resources/problem`
- Always compare original status before updating to avoid unnecessary API calls

**Multi-tenancy**: Tenants define namespace selectors that create isolation boundaries. Subscriptions must be in a namespace matching the tenant's `subscriptionNamespaceSelectors` and can only access logs from namespaces matching `logSourceNamespaceSelectors`.

**Untrusted tenant input**: `Output` and `Subscription` are written by tenant users and feed one shared collector, so nothing from their spec may reach beyond the tenant:
- Strings going into the collector config (and secret values copied into the auth Secret) must pass through `components.EscapeExpansion` / `EscapeExpansionInConfig`, otherwise the collector expands `${env:...}` / `${file:...}`. New output-derived exporters belong in the `outputExporters` list in `generateExporters`.
- Auth secrets are resolved only in the Output's own namespace (`QueryOutputSecretWithData`); auth extension references are set by the controller, never taken from the spec.
- Volumes, mounts and init container commands are built from namespace and name only. File outputs write under `exporter.FileExporterBaseDirectory/<namespace>/<name>`.
- Component names in the generated config contain Output and Subscription names. Select a component by its Go type, never by a substring of its name.
- Output names repeat across tenants, and transform names repeat across Tenants. A component generated for one Output carries `<namespace>_<name>` in its ID, a component generated for one Tenant carries the tenant name, and the place that defines the component and the place that references it use the same ID function (`processor.OutputBatchProcessorID`, `processor.TenantTransformProcessorID`, `extension.BasicAuthExtensionID`).
- A routing table entry moves a matched record away from the entries after it, unless its action is `copy`. The tenant routing table copies on every entry but the last, so every Subscription whose condition matches gets the record. A copied record also goes to `default_pipelines`, so a Tenant with `routeConfig.defaultPipelines` gets entries that move, and its first matching Subscription takes the record.
- The tenant routing table follows the Subscriptions sorted by namespace and name (`components.SortNamespacedNames`), never map iteration order.
- An exporter that is dropped from the config is still referenced by its pipeline, and the controller then updates no tenant's config. A tenant value must not make an exporter fail to marshal.

**Collector compatibility**: Output API structs are marshalled by JSON tag into the collector config, and the controller does not check component keys or values. A key or value that the collector does not accept makes the shared collector reject its config:
- Translate a removed or renamed key in the exporter wrapper and never emit the old one (see `elasticsearch_exporter.go`, `otlphttp_exporter.go`).
- Where the API documents a default, emit it instead of relying on the collector's default (routing `error_mode`, Elasticsearch retry statuses).
- An empty value is not an unset value for the collector (`context: ""`, `timeout: ""`). Leave the key out.
- Emit a number as a number where the API holds a string, and leave a value outside the collector's range to the collector's default (`factorFromString`). Helm does not update CRDs, so a value that the CRD rejects can still reach the generator.
- Where the collector rejects a value, add a kubebuilder validation marker to the API field and a row to `controllers/telemetry/output_admission_test.go`. A rule over two fields, or over a duration value, is an `XValidation` marker (`QueueBatch`).
- A value that the Output leaves unset takes the collector's default, and that default can conflict with a value that the Output sets (`max_size` below the default `min_size`). Fit the unset value in the generator (`fitUnsetBatchSize`), and measure the default with `validate` on the collector binary. Defaults differ per exporter: Elasticsearch has its own batch sizes.
- The collector reads durations with Go's `time.ParseDuration`. `Format=duration` alone admits `1d` and `5 minutes`, so every Output duration field also carries the Go duration `Pattern`.
- A component ID without a name (`delta_to_cumulative`) also needs an entry in `exceptionComponents` in `validator/hooks.go`.
- Collector feature gates are set in `assembleAdditionalArgs`. Gates from the Collector's `feature-gates` arg win over the generated ones (`mergeFeatureGates`).
- A Subscription condition is checked with the routing connector's own `Config.Validate` (`connector.ValidateCondition`), and a condition that it refuses fails the Subscription. `validateSubscriptionsAndBridges` checks it again, because the collector can render an edited Subscription before its Tenant turns failed. A Bridge condition is checked only there: a refused one fails the reconcile of the Collector, and the Bridge itself stays ready. The checks run only where `isConditionCheckAuthoritative` holds: a Collector with another image or with its own feature gates can accept more, and the controller must never refuse a condition that the collector accepts. The route controller watches Collectors for this: a new or a deleted Collector, or a change of its image, feature gates or tenant selector, changes which Subscriptions fail. Keep the `routingconnector` module at the version of the default collector image.
- When the default collector image changes, check generated config with the real binary: `docker run --rm -v <dir>:/cfg:ro <collector image> validate --config /cfg/<file>.yaml`.

**Configuration Generation**: The reconciliation flow is:
```
Collector CR → BuildConfigInputForCollector() → GetOtelColConfig() 
  → Generate YAML config → **Create**/Update OpenTelemetryCollector CR 
  → opentelemetry-operator manages DaemonSet
```

**Error Handling**: Tenant failures trigger `requeueDelayOnFailedTenant` (20s) to prevent hot loops. Uses `emperror.dev/errors` for rich error context.

**Requeue on Dependency Changes**: `RouteController` watches Tenants, Subscriptions, Outputs, Bridges, and Collectors to trigger Collector reconciliation via `handler.EnqueueRequestsFromMapFunc`.

## Testing

- Unit/integration tests use `envtest` (embedded Kubernetes API server); no cluster needed
- Integration tests in `controllers/telemetry/suite_test.go` use Ginkgo/Gomega BDD framework
- E2E tests in `e2e/e2e_test.sh` use KIND and test full deployment scenarios
- Component tests in `pkg/resources/otel_conf_gen/` validate configuration generation

## Requirements

- Go 1.27.4 (see `.go-version`)
- envtest uses Kubernetes 1.37.0 (set via `ENVTEST_K8S_VERSION` in Makefile)

## Key Configuration

Operator flags (set in Deployment args):
- `--metrics-bind-address` — metrics server address (default: `:8443`)
- `--health-probe-bind-address` — health probe address (default: `:8081`)
- `--leader-elect` — enable leader election for HA
- `--metrics-secure` — serve metrics over HTTPS (default: `true`)
- `--enable-http2` — enable HTTP/2 for metrics and webhook servers (default: `false`)
- `--zap-log-level` — logging verbosity

Environment variables:
- `KUBECONFIG` — path to kubeconfig file

**Note:** Webhook infrastructure is scaffolded in `cmd/main.go` but no validation webhook handlers are registered — webhooks are not yet implemented.
