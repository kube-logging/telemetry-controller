# Telemetry Controller

Telemetry Controller collects, routes, and forwards telemetry data (logs, metrics and traces) from Kubernetes clusters
supporting multi-tenancy out of the box.

The Telemetry Controller provides isolation and access control for telemetry data, similar to what Kubernetes provides for pods, secrets, and other resources. It provides an opinionated, convenient, and robust multi-tenant API on top of OpenTelemetry, and introduces new resources that give granular control over the shared data, while hiding the complexity of setting up and maintaining OpenTelemetry Collector manually.

## Description

Telemetry Controller can be configured using Custom Resources to set up an [opinionated Opentelemetry Collector](#under-the-hood) configuration to route log messages based on rules defined as a Tenant -> Subscription relation map. That way:

- Administrators can define a **collector** and **tenants** to provide isolation and access control for telemetry data. These are cluster scoped resources.
- Users can create **subscriptions** to select telemetry data streams that only their tenant can access.
- Users can create or refer the available **outputs** in their **subscriptions** to route and transport data. That way users can configure what they want to collect and where they want to send it - within their tenant’s scope.

![Telemetry Controller flow diagram](docs/overview.svg)

Telemetry Controller can collect container logs that come from stdout/stderr and are written to the host filesystem by the container runtime.

### Collector

Collectors specify global settings for the OTEL Collector DaemonSet, and a `tenantSelector` that lists the Tenants that the collector should pick up. The collector also attaches metadata to the telemetry data sources: for Kubernetes logs, it fetches additional metadata like pod labels and adds those as attributes to log records.

### Tenants

Typically, a tenant is a set of Kubernetes namespaces, which is a best practice for managing multi-tenant workloads inside a single cluster. Tenant resources specify:

- `subscriptionNamespaceSelectors` for namespaces that select subscriptions created by the tenant users, and
- `logSourceNamespaceSelectors` that specify the namespaces where the logs are produced (that are also the concern of the tenant users).

In trivial use cases these two label selectors are the same.

The Tenant is actually a routing rule that helps to make sure that telemetry data is only accessible to a given Subscription if it matches the policies set by the administrator.

### Subscriptions

Tenant users can define their Subscriptions in the namespace(s) of their Tenants. Subscriptions can select from the telemetry data (that is already filtered as part of the Tenant definition) and set Output endpoints where the data is forwarded. Such an endpoint can be:

- an aggregator, for example, [Logging operator](https://kube-logging.dev/),
- a remote telemetry backend, for example, Loki, Jaeger, or Prometheus, or
- a managed service provider, for example, Splunk or Sumo Logic.

![Telemetry Controller CR flow](docs/telemetry-controller-flow.png)

## Getting Started

To get started with the Telemetry Controller, complete the following steps. Alternatively, see our [Telemetry Controller overview and quickstart blog post](https://axoflow.com/reinvent-kubernetes-logging-with-telemetry-controller/).

### Prerequisites

- go version v1.27+
- docker version 24+
- kubectl version v1.26+
- kubernetes v1.26+ with *containerd* as the container runtime

### Optional: create a cluster locally

We recommend using kind or minikube for local experimentation and development.

Kind uses containerd by default, but for minikube you have to start the cluster using the `--container-runtime=containerd` flag.

```sh
kind create cluster
# or
minikube start --container-runtime=containerd
```

### Deployment steps for users

Deploy latest telemetry-controller:

```sh
# Install telemetry-controller, and opentelemetry-operator as a sub-chart
helm upgrade --install --wait --create-namespace --namespace telemetry-controller-system telemetry-controller oci://ghcr.io/kube-logging/helm-charts/telemetry-controller
```

### Deployment steps for devs

#### Install deps, CRDs and RBAC

```sh
# Install dependencies (opentelemtry-operator):
make install-deps

# Install the CRDs and RBAC into the cluster:
make install
```

#### Run

```sh
# Option 1 (faster): Run the operator from you local machine (uses cluster-admin rights)
make run

# Option 2 (safer): Build and run the operator inside the cluster (uses proper RBAC)
make docker-build IMG=telemetry-controller:latest

kind load docker-image telemetry-controller:latest
# or
minikube image load telemetry-controller:latest

make deploy IMG=telemetry-controller:latest
```

### Example setup

You can deploy the example configuration provided as part of the docs. This will deploy a demo pipeline with one tenant, two subscriptions, and an OpenObserve instance.
Deploying OpenObserve is an optional, but recommended step, logs can be forwarded to any OTLP endpoint. OpenObserve provides a UI to visualize the ingested logstream.

```sh
# Deploy OpenObserve
kubectl apply -f docs/examples/simple-demo/openobserve.yaml

# Set up portforwarding for OpenObserve UI
kubectl -n openobserve port-forward svc/openobserve 5080:5080 &
```

Open the UI at `localhost:5080`, navigate to the `Ingestion/OTEL Collector` tab, and copy the authorization token as seen on the screenshot.
![OpenObserve auth](docs/assets/openobserve-auth.png)

Paste this token to the example manifests:

```sh
sed -i '' -e "s/\<TOKEN\>/INSERT YOUR COPIED TOKEN HERE/" docs/examples/simple-demo/one_tenant_two_subscriptions.yaml
```

**Note: Telemetry Controller supports batching. The recommended approach is output batching via `sending_queue.batch` (see below). Batch processor (`spec.batch`) is also available but not recommended for new configurations.**

### Output Batching (recommended)

Output batching configures batching inside the sending queue of the exporter itself.

Batching is disabled by default. To enable with default settings, use `batch: {}`.

#### Low-latency settings

Prioritizes sending small, frequent batches — useful when minimal transmission delay is critical:

```yaml
apiVersion: telemetry.kube-logging.dev/v1alpha1
kind: Output
metadata:
  name: ll-output
  namespace: example
spec:
  otlp:
    endpoint: example
    sending_queue:
      batch:
        flush_timeout: 200ms
        min_size: 8192
```

#### Archival settings

Maximizes throughput by waiting for large batches — useful when efficiency is prioritized over latency:

```yaml
apiVersion: telemetry.kube-logging.dev/v1alpha1
kind: Output
metadata:
  name: archival-output
  namespace: example
spec:
  otlp:
    endpoint: example
    sending_queue:
      batch:
        flush_timeout: 60s
        min_size: 1048576
```

### Batch processor (not recommended for new configurations)

The `spec.batch` field inserts a batch processor into the OTEL pipeline before the exporter. Prefer output batching via `sending_queue.batch` for new configurations.

#### Low-Latency settings

This configuration prioritizes sending small, frequent batches over achieving efficiency through larger batch sizes, it is useful for scenarios where minimal delay in data transmission is critical:

- `send_batch_size`: 8192 (Minimum viable batch size for fast processing.)
- `timeout`: 200ms (Low timeout ensures small batches are sent quickly.)

Example config:

```yaml
apiVersion: telemetry.kube-logging.dev/v1alpha1
kind: Output
metadata:
  name: LL-output
  namespace: example
spec:
  batch:
    send_batch_size: 8192
    timeout: 200ms
  otlp:
    endpoint: example
```

#### Archival settings

This configuration maximizes resource usage, making it ideal for batch processing and data archival purposes, it is useful for scenarios where efficiency and throughput are prioritized over immediate transmission:

- `send_batch_size`: 1048576 (Large batch size for optimal throughput.)
- `timeout`: 60s (Wait for more data to maximize batch size.)

Example config:

```yaml
apiVersion: telemetry.kube-logging.dev/v1alpha1
kind: Output
metadata:
  name: Archival-output
  namespace: example
spec:
  batch:
    send_batch_size: 1048576
    timeout: 60s
  otlp:
    endpoint: example
```

```sh
# Deploy the pipeline definition
kubectl apply -f docs/examples/simple-demo/one_tenant_two_subscriptions.yaml
```

Create a workload, which will generate logs for the pipeline:

```sh
helm install --wait --create-namespace --namespace example-tenant-ns --generate-name oci://ghcr.io/kube-logging/helm-charts/log-generator
```

**NOTE: To exclude logs from a specific pod, add the `telemetry.kube-logging.dev/exclude: "true"` annotation to the pod.**

Open the OpenObserve UI and inspect the generated log messages:

Set up portforwarding for OpenObserve UI

```sh
kubectl -n openobserve port-forward svc/openobserve 5080:5080
```

![OpenObserve logs](docs/assets/openobserve-logs.png)

### Sending logs to logging-operator (example)

(For a more detailed description see our [Sending data to the Logging Operator](https://axoflow.com/kubernetes-logging-telemetry-controller-logging-operator/) blog post.)

Install dependencies (cert-manager and opentelemetry-operator):

```sh
kubectl apply -f https://github.com/cert-manager/cert-manager/releases/download/v1.21.3/cert-manager.yaml
```

```sh
kubectl apply -f https://github.com/open-telemetry/opentelemetry-operator/releases/download/v0.165.0/opentelemetry-operator.yaml
# Wait for the opentelemtry-operator to be running
kubectl wait --namespace opentelemetry-operator-system --for=condition=available deployment/opentelemetry-operator-controller-manager --timeout=300s
```

Deploy latest telemetry-controller:

```sh
kubectl apply -k github.com/kube-logging/telemetry-controller/config/default --server-side
```

Install logging-operator

```sh
helm upgrade --install logging-operator oci://ghcr.io/kube-logging/helm-charts/logging-operator --version=6.9.0 -n logging-operator --create-namespace
```

Install log-generator

```sh
helm upgrade --install --wait log-generator oci://ghcr.io/kube-logging/helm-charts/log-generator -n log-generator --create-namespace
```

Apply the provided example resource for logging-operator: [logging-operator.yaml](./docs/examples/fluent-forward/logging-operator.yaml)

```sh
kubectl apply -f logging-operator.yaml
```

Apply the provided example resource for telemetry-controller: [telemetry-controller.yaml](./docs/examples/fluent-forward/telemetry-controller.yaml)

```sh
kubectl apply -f telemetry-controller.yaml
```

## Collecting Kubernetes events

The Collector can collect Kubernetes events (the objects behind `kubectl get events`) as log records via the [k8s_events receiver](https://github.com/open-telemetry/opentelemetry-collector-contrib/tree/main/receiver/k8seventsreceiver). This is a Collector-level, cluster-admin setting: enabling it turns on event collection for every tenant the collector selects. Tenant users cannot enable it themselves.

Set `eventsToLogs` on the Collector to enable it:

```yaml
apiVersion: telemetry.kube-logging.dev/v1alpha1
kind: Collector
metadata:
  name: example-collector
spec:
  tenantSelector:
    matchLabels:
      example: "true"
  eventsToLogs:
    kube_api_qps: 10        # optional: client-side QPS limit to the API server
    kube_api_burst: 20      # optional: client-side burst limit to the API server
    dedup_interval: 5m      # optional: suppress repeated event updates within this window
```

All three fields are optional; omit `eventsToLogs` entirely to keep the feature off (it is off by default). When set:

- A `k8s_events` receiver is generated per tenant, scoped to that tenant's `logSourceNamespaceSelectors` (or all namespaces if `selectFromAllNamespaces` is set).
- Events are routed through the same tenant pipeline as container logs, so existing subscriptions and outputs pick them up with no extra configuration.
- If the tenant enables persistence (`persistenceConfig.enableFileStorage`), the receiver's `resourceVersion` is checkpointed to the same file storage, so it resumes without re-reading events after a restart.

Requirements and caveats:

- **RBAC:** the operator grants the collector cluster-wide `get;list;watch` on core `events`. Even though each receiver is scoped to a tenant's namespaces, the underlying read permission is cluster-wide.
- **Image:** the collector image must contain the `k8seventsreceiver`. The default distribution includes it; if you override `otelCommonFields.image` with an image that lacks it, the collector will fail to start with an `unknown receiver "k8s_events"` error.
- **Duplication:** the collector runs as a DaemonSet, so each event is read once per node. Expect one log record per event per node until leader election is supported.

## Collecting node logs

A `NodeLogSource` collects the logs of the nodes themselves for one tenant: the systemd journal and log files under `/var/log`. It is cluster-scoped, like a Tenant: it is the cluster admin's to create, tenant users cannot.

```yaml
apiVersion: telemetry.kube-logging.dev/v1alpha1
kind: NodeLogSource
metadata:
  name: node
spec:
  tenant: example-tenant
  journald:
    units:                # optional: every unit when left out
      - kubelet.service
      - containerd.service
    priority: info        # optional: the least severe priority to collect
    startAt: end          # optional: beginning or end, used when there is no saved position
  files:
    - name: audit
      include:
        - /var/log/audit/audit.log
```

When set:

- A `journald` receiver is generated for the source and a `filelog` receiver for each entry of `files`. They feed the pipeline of the tenant that `spec.tenant` names, so its subscriptions and outputs pick the records up. The tenant needs no `logSourceNamespaceSelectors`.
- Each record carries the resource attributes `k8s.node.name`, `node_log_source.name` and `node_log_source.type` (`journald` or `file`); a record of a file also carries `node_log_source.file`.
- The priority of a journal entry becomes the severity of its record.
- An `include` path must stay under `/var/log` and can use `*`, `**` and `?`. A path under the pod log directories (`/var/log/pods`, `/var/log/containers`) is never read through a NodeLogSource; a symbolic link that points into them is (see Symbolic links below).
- If the tenant enables persistence (`persistenceConfig.enableFileStorage`), the read positions are kept in the same file storage.
- `kubectl get nodelogsources` shows the state of a source. It is `failed` when the tenant that it names does not exist.

Requirements and caveats:

- **journalctl comes from the node:** the collector image has no `journalctl`. With a `journald` source, the collector pod mounts the node's `/usr`, `/lib`, `/lib64`, `/etc/machine-id` and `/run/log/journal` read-only and runs the node's own `/usr/bin/journalctl`. On a node without it, or without `/etc/machine-id`, the collector does not start and collects nothing for any tenant.
- **Access to the journal:** the controller adds no capability, and the default image does not run as root. Add the group that owns the journal files on the nodes to the Collector. Until then the receiver keeps retrying and the other logs keep flowing.

  ```yaml
  apiVersion: telemetry.kube-logging.dev/v1alpha1
  kind: Collector
  metadata:
    name: example-collector
  spec:
    otelCommonFields:
      podSecurityContext:
        supplementalGroups: [999]   # the gid differs between distributions; on a node: stat -c %g /var/log/journal/*/system.journal (or /run/log/journal/...)
  ```

- **Access to the files:** the collector reads a file only when its user may. A file that only root can read, as the audit log usually is, needs a Collector that runs as root (`podSecurityContext.runAsUser: 0`).
- **SELinux:** on a node with SELinux enforcing, a container with the default type (`container_t`) can read neither the pod logs, nor the files under `/var/log`, nor the journal. The collector stays running but collects none of these logs, and only a `journald` receiver logs an error. Set the type on the Collector:

  | `seLinuxOptions.type` | Pod logs | Files under `/var/log` | Journal |
  |---|---|---|---|
  | not set (`container_t`) | no | no | no |
  | `container_logreader_t`, no `journald` source | yes | yes | |
  | `container_logreader_t`, a `journald` source | no | no | no: the collector does not start |
  | `spc_t` | yes | yes | yes |

  `container_logreader_t` is the SELinux type that container-selinux provides for log readers. It cannot run the node's `journalctl`, so with a `journald` source the collector does not start and collects nothing for any tenant. Without a policy module, a `journald` source needs `spc_t`. That takes the SELinux confinement off the collector; with the default image it still runs without root, without capabilities and without privilege escalation.

  ```yaml
  spec:
    otelCommonFields:
      podSecurityContext:
        seLinuxOptions:
          type: spc_t
  ```

  To keep the collector confined with a `journald` source, use `container_logreader_t`, save the rules below as `journalctl_logreader.cil` and load them on every node with `semodule -i journalctl_logreader.cil`. The last two rules are for a journal under `/run/log/journal`:

  ```
  (allow container_logreader_t journalctl_exec_t (file (execute execute_no_trans getattr ioctl lock map open read)))
  (allow container_logreader_t var_log_t (dir (watch)))
  (allow container_logreader_t syslogd_var_run_t (dir (getattr ioctl lock open read search watch)))
  (allow container_logreader_t syslogd_var_run_t (file (getattr ioctl lock map open read)))
  ```

  Checked only on AlmaLinux 10 (container-selinux 2.240), k3s with `--selinux` and containerd, with a file under `/var/log` and with the audit log.
- **Privilege escalation:** the node's `/usr` brings its setuid binaries into the pod, so the collector container gets `allowPrivilegeEscalation: false`. A Collector that sets the field itself, runs privileged or adds `CAP_SYS_ADMIN` keeps its own setting: the API server refuses the last two together with `false`.
- **Image:** the node's `/usr`, `/lib` and `/lib64` hide the image's own. The default distribution is one static binary outside these paths; an image that keeps its binary or libraries under them does not work with a `journald` source. The image must contain the `journaldreceiver`.
- **Directories that a node does not have:** a container runtime creates a missing mount source as an empty directory on the node, for example `/lib64` on an arm64 Debian node. To keep a mount out, define a volume of the same name on the Collector (`journalctl-usr`, `journalctl-lib`, `journalctl-lib64`, `journalctl-machine-id`, `journalctl-run-log-journal`): the controller leaves a volume that it finds alone.
- **Symbolic links:** the `filelog` receiver follows symbolic links, also one that leads out of `/var/log` or into the pod log directories. Include only directories in which no one but the node's admin can create files.
- **Dry run:** in `dryRunMode` the node logs are printed to the collector's own output, like every other record.

## Testing and Debugging

### Dry Run Mode

The Telemetry Controller supports a `dryRunMode` flag in the Collector CRD that enables a simplified pipeline configuration for testing and debugging purposes.

To enable dry run mode, set both `debug` and `dryRunMode` in your Collector resource:

```yaml
apiVersion: telemetry.kube-logging.dev/v1alpha1
kind: Collector
metadata:
  name: example-collector
spec:
  debug: true
  dryRunMode: true
  tenantSelector:
    matchLabels:
      example: "true"
```

When `dryRunMode` is enabled, the generated OpenTelemetry Collector pipeline is simplified:

- Only data-modifying components are included (e.g., transform processors, k8s_attributes processor)
- All exporters except the debug exporter are disabled
- Persistence options are disabled

This feature is particularly useful for:

- **Testing new processor configurations in isolation** - Verify that your data transformations work correctly without sending data to production backends
- **Validating data transformations before production deployment** - See exactly how your telemetry data is being modified
- **Inspecting telemetry pipelines** - Examine the data flow without affecting production exporters or generating unnecessary traffic

To view the debug output, check the collector logs:

```sh
kubectl logs -n telemetry-controller-system -l app.kubernetes.io/name=example-collector -f
```

## Under the hood

Telemetry Controller uses a [custom OpenTelemetry Collector distribution](https://github.com/axoflow/axoflow-otel-collector-releases) as its agent. This distribution is and will be compatible with the upstream OpenTelemetry Collector distribution regarding core features, but:

- We reduce the footprint of the final image by removing unnecessary components. This reduces not just the size, but also the vulnerability surface of the collector.
- We include additional components with features not available in the upstream OpenTelemetry Collector, for example, to provide a richer set of metrics.
- We use the OpenTelemetry Operator as the primary controller to implicitly manage the collector.

OpenTelemetry Collector runs as a DaemonSet, mounting and reading the container log files present on the node. During the initial parsing of the log entries, we extract the pod name, pod namespace, and some other metadata. This allows us to associate the log entry to the respective source pod through the Kubernetes API, and to fetch metadata which cannot be extracted from the message alone.

## Support

If you encounter problems while using the Telemetry Controller, [open an issue](https://github.com/kube-logging/telemetry-controller/issues) or talk to us on the [#logging-operator Discord channel](https://discord.gg/eAcqmAVU2u).

## Further info

For further information, use cases, and tutorials, read our [blog posts about Telemetry Controller](https://axoflow.com/tag/telemetry-controller/), for example:

- [Introduction and getting started with Telemetry Controller](https://axoflow.com/reinvent-kubernetes-logging-with-telemetry-controller/)
- [How to send Kubernetes logs to Loki](https://axoflow.com/send-kubernetes-logs-to-loki-with-telemetry-controller/)
- [Sending data to the Logging Operator](https://axoflow.com/kubernetes-logging-telemetry-controller-logging-operator/)

We also give talks about Telemetry Controller at various open source conferences, for example:

- [Multi-tenant Logging with OpenTelemetry Collector talk at Open Source Summit Europe 2024](https://www.youtube.com/watch?v=vz2chMIzrgs):

    [![Multi-tenant Logging with OpenTelemetry Collector at Open Source Summit Europe 2024 by Sandor Guba, Axoflow](docs/opensourcesummit2024.png)](https://www.youtube.com/watch?v=vz2chMIzrgs)

- [Turn the Volume Down on Noisy Neighbors! at KubeCon North America Observability Day 2024](https://www.youtube.com/watch?v=V1OotOCBBj0):

    [![Turn the Volume Down on Noisy Neighbors! at KubeCon North America Observability Day 2024 by Sandor Guba, Axoflow](docs/kubeconna2024.png)](https://www.youtube.com/watch?v=V1OotOCBBj0)

## Contributing

If you find this project useful, help us:

- Support the development of this project and star this repo! :star:
- Help new users with issues they may encounter :muscle:
- Send a pull request with your new features and bug fixes :rocket:

Please read the [Organisation's Code of Conduct](https://github.com/kube-logging/.github/blob/main/CODE_OF_CONDUCT.md)!

*For more information, read our organization's [contribution guidelines](https://github.com/kube-logging/.github/blob/main/CONTRIBUTING.md)*.

## License

The project is licensed under the [Apache 2.0 License](LICENSE).
