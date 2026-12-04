// Copyright © 2023 Kube logging authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package v1alpha1

import (
	"go.opentelemetry.io/collector/component"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kube-logging/telemetry-controller/pkg/resources/problem"
	"github.com/kube-logging/telemetry-controller/pkg/sdk/model"
	"github.com/kube-logging/telemetry-controller/pkg/sdk/model/state"
)

// Batch processor configuration.
// +kubebuilder:validation:XValidation:rule="!has(self.send_batch_size) || !has(self.send_batch_max_size) || self.send_batch_max_size == 0 || self.send_batch_size <= self.send_batch_max_size",message="send_batch_max_size must not be below send_batch_size"
type Batch struct {
	// From 	go.opentelemetry.io/collector/processor/batchprocessor

	// +kubebuilder:validation:Format=duration
	// +kubebuilder:validation:Pattern=`^(0|([0-9]+(\.[0-9]+)?(ns|us|ms|s|m|h))+)$`

	// Timeout sets the time after which a batch will be sent regardless of size.
	// When this is set to zero, batched data will be sent immediately.
	Timeout string `json:"timeout,omitempty"`

	// SendBatchSize is the size of a batch which after hit, will trigger it to be sent.
	// When it is not set and SendBatchMaxSize is below the collector's default of 8192,
	// SendBatchSize takes the value of SendBatchMaxSize.
	SendBatchSize uint32 `json:"send_batch_size,omitempty"`

	// SendBatchMaxSize is the maximum size of a batch. It must not be smaller than SendBatchSize.
	// Larger batches are split into smaller units.
	// Default value is 0, that means no maximum size.
	SendBatchMaxSize uint32 `json:"send_batch_max_size,omitempty"`

	// MetadataKeys is a list of client.Metadata keys that will be
	// used to form distinct batchers.  If this setting is empty,
	// a single batcher instance will be used.  When this setting
	// is not empty, one batcher will be used per distinct
	// combination of values for the listed metadata keys.
	//
	// Empty value and unset metadata are treated as distinct cases.
	//
	// Entries are case-insensitive.  Duplicated entries will
	// trigger a validation error.
	MetadataKeys []string `json:"metadata_keys,omitempty"`

	// MetadataCardinalityLimit indicates the maximum number of
	// batcher instances that will be created through a distinct
	// combination of MetadataKeys.
	MetadataCardinalityLimit uint32 `json:"metadata_cardinality_limit,omitempty"`
}

// OutputSpec defines the desired state of Output
type OutputSpec struct {
	OTLPGRPC       *OTLPGRPC      `json:"otlp,omitempty"`
	Fluentforward  *Fluentforward `json:"fluentforward,omitempty"`
	OTLPHTTP       *OTLPHTTP      `json:"otlphttp,omitempty"`
	File           *File          `json:"file,omitempty"`
	Elasticsearch  *Elasticsearch `json:"elasticsearch,omitempty"`
	AWSS3          *AWSS3         `json:"awss3,omitempty"`
	Authentication *OutputAuth    `json:"authentication,omitempty"`
	Batch          *Batch         `json:"batch,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="(has(self.basicAuth) && has(self.bearerAuth)) == false",message="Only one authentication method can be specified: either basicAuth or bearerAuth, not both"

// Output Authentication configuration.
type OutputAuth struct {
	BasicAuth  *BasicAuthConfig  `json:"basicAuth,omitempty"`
	BearerAuth *BearerAuthConfig `json:"bearerAuth,omitempty"`
}

type BasicAuthConfig struct {
	// SecretRef must point to a secret in the output's own namespace; namespace may be omitted.
	SecretRef     *corev1.SecretReference `json:"secretRef,omitempty"`
	UsernameField string                  `json:"usernameField,omitempty"`
	PasswordField string                  `json:"passwordField,omitempty"`
}

type BearerAuthConfig struct {
	// SecretRef must point to a secret in the output's own namespace; namespace may be omitted.
	SecretRef  *corev1.SecretReference `json:"secretRef,omitempty"`
	TokenField string                  `json:"tokenField,omitempty"`
}

// Configuration for the OTLP gRPC exporter.
// ref: https://github.com/open-telemetry/opentelemetry-collector/blob/main/exporter/otlpexporter/config.go
type OTLPGRPC struct {
	QueueConfig      *QueueSettings `json:"sending_queue,omitempty"`
	RetryConfig      *BackOffConfig `json:"retry_on_failure,omitempty"`
	TimeoutSettings  `json:",inline"`
	GRPCClientConfig `json:",inline"`
}

// Configuration for the OTLP HTTP exporter.
type OTLPHTTP struct {
	QueueConfig      *QueueSettings `json:"sending_queue,omitempty"`
	RetryConfig      *BackOffConfig `json:"retry_on_failure,omitempty"`
	HTTPClientConfig `json:",inline"`

	// +kubebuilder:validation:Enum:=proto;json

	// The encoding to export telemetry (default: "proto")
	Encoding *string `json:"encoding,omitempty"`
}

type formatType string

const (
	FormatTypeJSON  formatType = "json"
	FormatTypeProto formatType = "proto"
)

type compression string

const (
	CompressionZstd compression = "zstd"
)

// File defines configuration for the file exporter.
type File struct {
	// Path names the file to write. It is always placed in the output's own node directory,
	// /var/lib/otelcol/file_exporter/<namespace>/<name>, with "/" in the path replaced by "_".
	Path string `json:"path,omitempty"`

	// Mode defines whether the exporter should append to the file.
	// Options:
	// - false[default]:  truncates the file
	// - true:  appends to the file.
	Append bool `json:"append,omitempty"`

	// Rotation defines an option about rotation of telemetry files. Ignored
	// when GroupByAttribute is used.
	Rotation *Rotation `json:"rotation,omitempty"`

	// +kubebuilder:validation:Enum:=proto;json

	// FormatType define the data format of encoded telemetry data
	// Options:
	// - json[default]:  OTLP json bytes.
	// - proto:  OTLP binary protobuf bytes.

	FormatType formatType `json:"format,omitempty"`

	// Encoding defines the encoding of the telemetry data.
	// If specified, it overrides `FormatType` and applies an encoding extension.
	Encoding *component.ID `json:"encoding,omitempty"`

	// +kubebuilder:validation:Enum:=zstd

	// Compression Codec used to export telemetry data
	// Supported compression algorithms:`zstd`
	Compression compression `json:"compression,omitempty"`

	// +kubebuilder:validation:Format=duration
	// +kubebuilder:validation:Pattern=`^(0|([0-9]+(\.[0-9]+)?(ns|us|ms|s|m|h))+)$`

	// FlushInterval is the duration between flushes.
	// See time.ParseDuration for valid values.
	FlushInterval *string `json:"flush_interval,omitempty"`

	// GroupBy enables writing to separate files based on a resource attribute.
	GroupBy *GroupBy `json:"group_by,omitempty"`
}

// Rotation an option to rolling log files
type Rotation struct {
	// +kubebuilder:validation:Minimum=0

	// MaxMegabytes is the maximum size in megabytes of the file before it gets
	// rotated. It defaults to 100 megabytes.
	MaxMegabytes int `json:"max_megabytes,omitempty"`

	// +kubebuilder:validation:Minimum=0

	// MaxDays is the maximum number of days to retain old log files based on the
	// timestamp encoded in their filename.  Note that a day is defined as 24
	// hours and may not exactly correspond to calendar days due to daylight
	// savings, leap seconds, etc. The default is not to remove old log files
	// based on age.
	MaxDays int `json:"max_days,omitempty"`

	// +kubebuilder:validation:Minimum=0

	// MaxBackups is the maximum number of old log files to retain. The default
	// is to 100 files.
	MaxBackups int `json:"max_backups,omitempty"`

	// LocalTime determines if the time used for formatting the timestamps in
	// backup files is the computer's local time.  The default is to use UTC
	// time.
	LocalTime *bool `json:"localtime,omitempty"`
}

type GroupBy struct {
	// Enables group_by. When group_by is enabled, rotation setting is ignored.  Default is false.
	Enabled bool `json:"enabled,omitempty"`

	// ResourceAttribute specifies the name of the resource attribute that
	// contains the path segment of the file to write to. The final path will be
	// the Path config value, with the * replaced with the value of this resource
	// attribute. Default is "fileexporter.path_segment".
	ResourceAttribute string `json:"resource_attribute,omitempty"`

	// +kubebuilder:validation:Minimum=0

	// MaxOpenFiles specifies the maximum number of open file descriptors for the output files.
	// The default is 100.
	MaxOpenFiles int `json:"max_open_files,omitempty"`
}

type Elasticsearch struct {
	// Endpoint is the Elasticsearch URL (e.g. https://elasticsearch:9200).
	// Mutually exclusive with Endpoints and CloudID.
	Endpoint *string `json:"endpoint,omitempty"`

	// Endpoints is a list of Elasticsearch URLs for round-robin.
	// Mutually exclusive with Endpoint and CloudID.
	Endpoints []string `json:"endpoints,omitempty"`

	// CloudID is the Elastic Cloud ID.
	// Mutually exclusive with Endpoint and Endpoints.
	CloudID *string `json:"cloudid,omitempty"`

	// User for HTTP Basic Authentication.
	User *string `json:"user,omitempty"`

	// Password for HTTP Basic Authentication.
	Password *string `json:"password,omitempty"`

	// APIKey for Elasticsearch API Key authentication (encoded format).
	APIKey *string `json:"api_key,omitempty"`

	// LogsIndex is the static index/data stream for logs.
	LogsIndex *string `json:"logs_index,omitempty"`

	// MetricsIndex is the static index/data stream for metrics.
	MetricsIndex *string `json:"metrics_index,omitempty"`

	// TracesIndex is the static index/data stream for traces.
	TracesIndex *string `json:"traces_index,omitempty"`

	// Mapping is ignored. The collector dropped mapping::mode and writes documents in the otel mapping mode.
	Mapping *ElasticsearchMapping `json:"mapping,omitempty"`

	// Retry settings for bulk indexing.
	Retry *ElasticsearchRetry `json:"retry,omitempty"`

	// Flush is applied as sending_queue.batch: interval as flush_timeout, bytes as max_size. Explicit batch settings win.
	Flush *ElasticsearchFlush `json:"flush,omitempty"`

	// QueueConfig for the sending queue.
	QueueConfig *QueueSettings `json:"sending_queue,omitempty"`

	// +kubebuilder:validation:Minimum=1

	// NumWorkers is applied as sending_queue.num_consumers unless that is set.
	NumWorkers *int `json:"num_workers,omitempty"`

	// TLSSetting for TLS configuration.
	TLSSetting *TLSClientSetting `json:"tls,omitempty"`

	// Pipeline is the Elasticsearch ingest pipeline ID.
	Pipeline *string `json:"pipeline,omitempty"`

	// Discover configures node discovery.
	Discover *ElasticsearchDiscover `json:"discover,omitempty"`
}

// ElasticsearchMapping configures document mapping for the Elasticsearch exporter.
type ElasticsearchMapping struct {
	// +kubebuilder:validation:Enum:=none;ecs;otel;raw;bodymap

	// Mode is ignored, see Elasticsearch.Mapping.
	Mode *string `json:"mode,omitempty"`
}

// ElasticsearchRetry defines retry settings for the Elasticsearch exporter.
type ElasticsearchRetry struct {
	// Enabled enables/disables retry on error. Default: true.
	Enabled *bool `json:"enabled,omitempty"`

	// +kubebuilder:validation:Minimum=0

	// MaxRetries is the number of retries. Default: 2.
	MaxRetries *int `json:"max_retries,omitempty"`

	// +kubebuilder:validation:Format=duration
	// +kubebuilder:validation:Pattern=`^(0|([0-9]+(\.[0-9]+)?(ns|us|ms|s|m|h))+)$`

	// InitialInterval before first retry. Default: 100ms.
	InitialInterval *string `json:"initial_interval,omitempty"`

	// +kubebuilder:validation:Format=duration
	// +kubebuilder:validation:Pattern=`^(0|([0-9]+(\.[0-9]+)?(ns|us|ms|s|m|h))+)$`

	// MaxInterval upper bound on retry delay. Default: 1m.
	MaxInterval *string `json:"max_interval,omitempty"`

	// RetryOnStatus are HTTP status codes that trigger retries. Default: [429].
	RetryOnStatus []int `json:"retry_on_status,omitempty"`
}

// ElasticsearchFlush defines flush settings for the Elasticsearch exporter.
type ElasticsearchFlush struct {
	// +kubebuilder:validation:Minimum=0

	// Bytes threshold to trigger a flush.
	Bytes *int `json:"bytes,omitempty"`

	// +kubebuilder:validation:Format=duration
	// +kubebuilder:validation:Pattern=`^(0|([0-9]+(\.[0-9]+)?(ns|us|ms|s|m|h))+)$`
	// +kubebuilder:validation:XValidation:rule="self > duration('0s')",message="must be greater than 0"

	// Interval between flushes.
	Interval *string `json:"interval,omitempty"`
}

// ElasticsearchDiscover configures node discovery for the Elasticsearch exporter.
type ElasticsearchDiscover struct {
	// OnStart queries ES for nodes on startup.
	OnStart *bool `json:"on_start,omitempty"`

	// +kubebuilder:validation:Format=duration
	// +kubebuilder:validation:Pattern=`^(0|([0-9]+(\.[0-9]+)?(ns|us|ms|s|m|h))+)$`

	// Interval to refresh node list. Set to 0 to disable.
	Interval *string `json:"interval,omitempty"`
}

type Endpoint struct {
	// TCPAddr is the address of the server to connect to.
	TCPAddr *string `json:"tcp_addr"`
	// Controls whether to validate the tcp address.
	// Turning this ON may result in the collector failing to start if it came up faster then the endpoint.
	// default is false.
	ValidateTCPResolution bool `json:"validate_tcp_resolution,omitempty"`
}

type KubernetesMetadata struct {
	Key              string `json:"key"`
	IncludePodLabels bool   `json:"include_pod_labels"`
}

// TCPClientSettings defines common settings for a TCP client.
type TCPClientSettings struct {
	// +kubebuilder:validation:Required

	// Endpoint to send logs to.
	*Endpoint `json:"endpoint"`

	// +kubebuilder:validation:Format=duration
	// +kubebuilder:validation:Pattern=`^(0|([0-9]+(\.[0-9]+)?(ns|us|ms|s|m|h))+)$`

	// Connection Timeout parameter configures `net.Dialer`.
	ConnectionTimeout *string `json:"connection_timeout,omitempty"`

	// TLSSetting struct exposes TLS client configuration.
	TLSSetting *TLSClientSetting `json:"tls,omitempty"`

	// SharedKey is used for authorization with the server that knows it.
	SharedKey *string `json:"shared_key,omitempty"`
}

// Configuration for the fluentforward exporter.
type Fluentforward struct {
	TCPClientSettings `json:",inline"`

	// RequireAck enables the acknowledgement feature.
	RequireAck *bool `json:"require_ack,omitempty"`

	// The Fluent tag parameter used for routing
	Tag *string `json:"tag,omitempty"`

	// CompressGzip enables gzip compression for the payload.
	CompressGzip *bool `json:"compress_gzip,omitempty"`

	// DefaultLabelsEnabled is a map of default attributes to be added to each log record.
	DefaultLabelsEnabled *map[string]bool `json:"default_labels_enabled,omitempty"`

	QueueConfig *QueueSettings      `json:"sending_queue,omitempty"`
	RetryConfig *BackOffConfig      `json:"retry_on_failure,omitempty"`
	Kubernetes  *KubernetesMetadata `json:"kubernetes_metadata,omitempty"`
}

// AWSS3 defines configuration for the AWS S3 exporter.
// ref: https://github.com/open-telemetry/opentelemetry-collector-contrib/tree/main/exporter/awss3exporter
type AWSS3 struct {
	// S3Uploader configures the S3 upload behavior (bucket, prefix, region, etc.).
	S3Uploader *S3UploaderConfig `json:"s3uploader,omitempty"`

	// +kubebuilder:validation:Enum:=otlp_proto;otlp_json;sumo_ic;body

	// MarshalerName specifies how telemetry is serialized before upload.
	// Supported values: `otlp_proto`, `otlp_json`, `sumo_ic`, `body`. Default: `otlp_json`.
	MarshalerName *string `json:"marshaler,omitempty"`

	// Encoding extension ID. When set, overrides the marshaler.
	Encoding *component.ID `json:"encoding,omitempty"`

	// EncodingFileExtension is appended to the uploaded file when an Encoding is configured.
	EncodingFileExtension string `json:"encoding_file_extension,omitempty"`

	// ResourceAttrsToS3 allows S3 uploader fields to be sourced from resource attributes.
	ResourceAttrsToS3 *ResourceAttrsToS3 `json:"resource_attrs_to_s3,omitempty"`

	// TimeoutSettings configures the request timeout.
	TimeoutSettings `json:",inline"`

	// QueueConfig configures the sending queue.
	QueueConfig *QueueSettings `json:"sending_queue,omitempty"`

	// RetryConfig configures the retry behavior on export failure.
	RetryConfig *BackOffConfig `json:"retry_on_failure,omitempty"`
}

// S3UploaderConfig contains S3 uploader related configuration: bucket, prefix,
// region, retries, etc.
type S3UploaderConfig struct {
	// Region is the AWS region the bucket lives in. Default: `us-east-1`.
	Region string `json:"region,omitempty"`

	// S3Bucket is the name of the destination bucket.
	// Either S3Bucket or Endpoint must be set.
	S3Bucket string `json:"s3_bucket,omitempty"`

	// S3BasePrefix is the root key (directory) prefix used to write the file.
	S3BasePrefix string `json:"s3_base_prefix,omitempty"`

	// S3Prefix is the key (directory) prefix used inside the bucket; appended to S3BasePrefix.
	S3Prefix string `json:"s3_prefix,omitempty"`

	// S3PartitionFormat controls the time-based rollup of object keys using strftime
	// formatting. Default: `year=%Y/month=%m/day=%d/hour=%H/minute=%M`.
	S3PartitionFormat string `json:"s3_partition_format,omitempty"`

	// S3PartitionTimezone is the timezone used for partition time. Defaults to local time.
	S3PartitionTimezone string `json:"s3_partition_timezone,omitempty"`

	// FilePrefix is prepended to the file name to avoid potential collisions.
	FilePrefix string `json:"file_prefix,omitempty"`

	// Endpoint is the URL used to communicate with S3 (useful for S3-compatible stores).
	// Either S3Bucket or Endpoint must be set.
	Endpoint string `json:"endpoint,omitempty"`

	// RoleArn is the role policy to assume when interacting with S3.
	RoleArn string `json:"role_arn,omitempty"`

	// S3ForcePathStyle forces path-style addressing of S3 objects.
	S3ForcePathStyle bool `json:"s3_force_path_style,omitempty"`

	// DisableSSL forces communication via HTTP instead of HTTPS.
	DisableSSL bool `json:"disable_ssl,omitempty"`

	// ACL is the canned ACL to apply to uploaded objects (e.g. `private`, `public-read`).
	ACL string `json:"acl,omitempty"`

	// StorageClass is the S3 storage class for uploaded objects (e.g. `STANDARD`,
	// `STANDARD_IA`, `GLACIER`). Default: `STANDARD`.
	StorageClass string `json:"storage_class,omitempty"`

	// +kubebuilder:validation:Enum:=gzip;zstd

	// Compression algorithm applied to the payload before upload.
	// Supported values: `gzip`, `zstd`.
	Compression string `json:"compression,omitempty"`

	// +kubebuilder:validation:Enum:=standard;adaptive;nop

	// RetryMode for the S3 client. Supported values: `standard`, `adaptive`, `nop`.
	// Default: `standard`.
	RetryMode string `json:"retry_mode,omitempty"`

	// RetryMaxAttempts is the maximum number of retry attempts for the S3 client. Default: 3.
	RetryMaxAttempts int `json:"retry_max_attempts,omitempty"`

	// +kubebuilder:validation:Format=duration
	// +kubebuilder:validation:Pattern=`^(0|([0-9]+(\.[0-9]+)?(ns|us|ms|s|m|h))+)$`

	// RetryMaxBackoff is the maximum backoff delay for the S3 client.
	// See time.ParseDuration for valid values. Default: 20s.
	RetryMaxBackoff *string `json:"retry_max_backoff,omitempty"`

	// +kubebuilder:validation:Enum:=uuidv7

	// UniqueKeyFuncName specifies which function to use for generating a unique
	// component of the S3 key. Supported values: `uuidv7`.
	UniqueKeyFuncName string `json:"unique_key_func_name,omitempty"`
}

// ResourceAttrsToS3 maps S3 uploader fields onto resource attribute values, allowing
// the bucket name or key prefix to be derived from telemetry data at runtime.
type ResourceAttrsToS3 struct {
	// S3Bucket is the resource attribute key whose value is used as the bucket name.
	S3Bucket string `json:"s3_bucket,omitempty"`

	// S3Prefix is the resource attribute key whose value is used as the object key prefix.
	S3Prefix string `json:"s3_prefix,omitempty"`
}

// OutputStatus defines the observed state of Output
type OutputStatus struct {
	Tenant        string      `json:"tenant,omitempty"`
	State         state.State `json:"state,omitempty"`
	Problems      []string    `json:"problems,omitempty"`
	ProblemsCount int         `json:"problemsCount,omitempty"`
}

func (o *Output) GetTenant() string {
	return o.Status.Tenant
}

func (o *Output) SetTenant(tenant string) {
	o.Status.Tenant = tenant
}

func (o *Output) GetState() state.State {
	return o.Status.State
}

func (o *Output) SetState(state state.State) {
	o.Status.State = state
}

func (o *Output) GetProblems() []string {
	return o.Status.Problems
}

func (o *Output) SetProblems(problems []string) {
	o.Status.Problems = problems
	o.Status.ProblemsCount = len(problems)
}

func (o *Output) AddProblem(probs ...string) {
	problem.Add(o, probs...)
}

func (o *Output) ClearProblems() {
	o.SetProblems([]string{})
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Tenant",type=string,JSONPath=`.status.tenant`
// +kubebuilder:printcolumn:name="State",type=string,JSONPath=`.status.state`
// +kubebuilder:resource:categories=telemetry-all

// Output is the Schema for the outputs API
type Output struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   OutputSpec   `json:"spec,omitempty"`
	Status OutputStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// OutputList contains a list of Output
type OutputList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Output `json:"items"`
}

func (l *OutputList) GetItems() []model.ResourceOwnedByTenant {
	items := make([]model.ResourceOwnedByTenant, len(l.Items))
	for i := range l.Items {
		items[i] = &l.Items[i]
	}
	return items
}

func (o *Output) NamespacedName() NamespacedName {
	return NamespacedName{Namespace: o.Namespace, Name: o.Name}
}
