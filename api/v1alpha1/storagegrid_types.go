/*
Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	DefaultRetentionDuration       = "168h"                     // 7 days
	DefaultTenantDeletionProcedure = TenantDeletionPolicyRetain // Default policy for tenant deletion

	// DefaultMaxRetentionInDays is the fallback S3 Object Lock retention ceiling applied when
	// neither the tenant nor the StorageGrid specifies one. StorageGrid itself would default to
	// 100 years, so the operator pins one year instead, matching what the Tenant Manager writes.
	DefaultMaxRetentionInDays int32 = 365

	// Default bucket drain operation intervals.
	DefaultDrainInitialPollInterval     = 3 * time.Minute
	DefaultDrainLongRunningPollInterval = 30 * time.Minute
	DefaultDrainStuckThreshold          = 3 * time.Hour

	// Default deletion wait intervals. These bound how often a blocked deletion
	// re-checks its precondition, so that waiting never falls back to the
	// workqueue's exponential backoff (which saturates at 16m40s).
	DefaultDeletionPollInterval                = 30 * time.Second
	DefaultDeletionBackendConfirmationInterval = 1 * time.Minute
)

type TenantDeletionPolicyType string
type TenantPrefix string

// TenantDeletionPolicyType defines the type of deletion policy for tenants.
const (
	TenantDeletionPolicyDelete           TenantDeletionPolicyType = "Delete"
	TenantDeletionPolicyRetain           TenantDeletionPolicyType = "Retain"
	TenantDeletionPolicyRetainThenDelete TenantDeletionPolicyType = "RetainThenDelete"
)

// TenantPrefix defines the type of prefixing for tenant names.
const (
	TenantPrefixDisabled  TenantPrefix = "Disabled"
	TenantPrefixNamespace TenantPrefix = "Namespace"
	TenantPrefixCluster   TenantPrefix = "Cluster"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!.
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// StorageGridSpec defines the desired state of StorageGrid.
// +kubebuilder:validation:XValidation:rule="!has(self.tenantPrefix) || self.tenantPrefix != 'Cluster' || has(self.clusterName)",message="clusterName is required when tenantPrefix is Cluster"
type StorageGridSpec struct {
	// The secret containing the credentials for the StorageGrid.
	SecretRef corev1.ObjectReference `json:"secretRef"`

	// ManagementEndpoint is the StorageGrid admin API endpoint for tenant management,
	// user creation, quota configuration, and administrative operations.
	// Example: https://grid-admin.internal.example.com
	ManagementEndpoint string `json:"managementEndpoint,omitempty"`

	// S3OperationsTenantClass optionally specifies which S3TenantClass the operator uses.
	// for S3 API operations (eg. bucket policies).
	// If not set, S3 operations use each bucket's tenant-specific S3TenantClass endpoint.
	// Use this when operator pods cannot reach all tenant-specific endpoints but can.
	// access a specific gateway endpoint (e.g., internal management network).
	// +optional
	S3OperationsTenantClass string `json:"s3OperationsTenantClass,omitempty"`

	// Default region for buckets created in the StorageGrid, defaults to the first region in the list.
	// +optional
	DefaultBucketRegion string `json:"defaultBucketRegion,omitempty"`

	// Controls whether tenant names should be prefixed in the backend.
	// Possible values:
	// - "Disabled": (default) No prefixing.
	// - "Namespace": Namespace is added as a prefix (e.g., "namespace-tenant").
	// - "Cluster": clusterName is added as a prefix (e.g., "my-cluster-tenant"). Requires clusterName.
	// Names longer than 64 characters are cut to 55 and suffixed with a hash of the full name.
	// +kubebuilder:validation:Enum=Disabled;Namespace;Cluster
	// +kubebuilder:default="Disabled"
	TenantPrefix TenantPrefix `json:"tenantPrefix,omitempty"`

	// ClusterName names this Kubernetes cluster on a grid that several clusters share.
	// It is written into the description of every tenant, and prefixes tenant names when tenantPrefix is Cluster.
	// If unset, the description carries the UID of the kube-system namespace instead.
	// +optional
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	ClusterName string `json:"clusterName,omitempty"`

	// DefaultDeletionPolicy specifies how associated resources (e.g., Tenants) should be handled.
	// when the Tenant resource is deleted.
	// A tenant will always be able to override this policy if specified in the Tenant resource.
	// By default this is set to Retain with a retention duration of 7 days.
	// The maximum retention duration is 30 days.
	// +optional
	// +kubebuilder:default={retentionDuration: "168h"}
	DefaultTenantDeletionPolicy *TenantDeletionPolicy `json:"defaultTenantDeletionPolicy,omitempty"`

	// DefaultMaxRetentionInDays is the S3 Object Lock retention ceiling applied to tenants on this
	// grid that do not set spec.s3ObjectLock.maxRetentionInDays themselves.
	// StorageGrid requires a value between 1 day and 100 years once S3 Object Lock is enabled
	// grid-wide, and silently applies 100 years when no value is sent, so the operator always
	// writes this field explicitly.
	// +kubebuilder:default=365
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=36500
	// +optional
	DefaultMaxRetentionInDays int32 `json:"defaultMaxRetentionInDays,omitempty"`

	// Amount of nodes (default: 1) that can be unavailable before the StorageGrid is considered not ready.
	// This is a safeguard to prevent operations when the StorageGrid is not fully available.
	// +kubebuilder:default=1
	// +optional
	MaxUnavailableNodes int `json:"maxUnavailableNodes,omitempty"`

	// Operations configures execution parameters for long-running StorageGrid operations.
	// These settings tune how operations execute, not what operations to perform.
	// +optional
	Operations *OperationsConfig `json:"operations,omitempty"`

	// Metrics configures the Prometheus metrics the operator exposes for this grid.
	// +optional
	Metrics *StorageGridMetrics `json:"metrics,omitempty"`
}

// StorageGridMetrics configures optional metrics collection for a StorageGrid.
type StorageGridMetrics struct {
	// BucketUsage enables per-bucket usage metrics (object count and bytes).
	// +optional
	BucketUsage bool `json:"bucketUsage,omitempty"`

	// Grid configures metrics sourced from the StorageGrid Prometheus query API.
	// +optional
	Grid *GridMetrics `json:"grid,omitempty"`
}

// GridMetrics configures grid-wide metrics sourced from StorageGrid Prometheus queries.
type GridMetrics struct {
	// Enabled turns on grid metric collection.
	// +optional
	Enabled bool `json:"enabled,omitempty"`

	// AllowedLabels lists the StorageGrid Prometheus labels that are copied onto the exported series.
	// Labels the operator sets itself are reserved and cannot be listed.
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:Pattern=^[a-zA-Z_][a-zA-Z0-9_]*$
	// +optional
	AllowedLabels []string `json:"allowedLabels,omitempty"`

	// Queries lists additional named Prometheus queries evaluated against the grid.
	// +kubebuilder:validation:MaxItems=50
	// +optional
	Queries []GridMetricQuery `json:"queries,omitempty"`
}

// GridMetricQuery is a named Prometheus query evaluated against the grid.
type GridMetricQuery struct {
	// Name is the metric name the query result is exported under.
	// +kubebuilder:validation:Pattern="^[a-zA-Z_:][a-zA-Z0-9_:]*$"
	Name string `json:"name"`

	// Query is the Prometheus expression to evaluate.
	// +kubebuilder:validation:MinLength=1
	Query string `json:"query"`
}

// OperationsConfig defines operational parameters for StorageGrid operations.
type OperationsConfig struct {
	// Drain configures bucket drain operation execution parameters.
	// Used by all bucket drain operations unless overridden at bucket level.
	// +optional
	Drain *DrainConfig `json:"drain,omitempty"`

	// Deletion configures how often blocked deletions re-check their preconditions.
	// Used by all resources of this grid unless overridden at resource level.
	// +optional
	Deletion *DeletionConfig `json:"deletion,omitempty"`

	// TODO: Future expansion:
	// - RateLimit for API throttling.
	// - Retry policies.
	// - Observability/metrics configuration.
}

// DrainConfig defines parameters for bucket drain operations.
type DrainConfig struct {
	// InitialPollInterval defines how often to check drain progress during.
	// the first hour of operation (when StorageGrid typically makes faster progress).
	// +kubebuilder:validation:XValidation:rule="duration(self) >= duration('5s')",message="initialPollInterval must be at least 5s"
	// +kubebuilder:default="3m"
	// +optional
	InitialPollInterval *metav1.Duration `json:"initialPollInterval,omitempty"`

	// LongRunningPollInterval defines how often to check drain progress after
	// the first hour (when operations typically slow down for large buckets).
	// +kubebuilder:validation:XValidation:rule="duration(self) >= duration('5s')",message="longRunningPollInterval must be at least 5s"
	// +kubebuilder:default="30m"
	// +optional
	LongRunningPollInterval *metav1.Duration `json:"longRunningPollInterval,omitempty"`

	// StuckThreshold defines how long without progress before considering a drain stuck.
	// If object count doesn't decrease within this duration, a warning event is emitted.
	// +kubebuilder:validation:XValidation:rule="duration(self) >= duration('5s')",message="stuckThreshold must be at least 5s"
	// +kubebuilder:default="3h"
	// +optional
	StuckThreshold *metav1.Duration `json:"stuckThreshold,omitempty"`
}

// DeletionConfig defines parameters for deletion waits.
//
// A blocked deletion (for example an S3Tenant waiting for its linked S3Buckets to
// disappear) is requeued on a bounded schedule rather
// than through the controller-runtime error backoff. These values set that schedule.
type DeletionConfig struct {
	// PollInterval defines how often to re-check whether a blocked deletion can proceed,
	// e.g. an S3Tenant waiting for its linked S3Buckets to be deleted. This is a backstop:
	// the tenant is also woken directly by its watch on S3Bucket.
	// +kubebuilder:validation:XValidation:rule="duration(self) >= duration('5s')",message="pollInterval must be at least 5s"
	// +kubebuilder:default="30s"
	// +optional
	PollInterval *metav1.Duration `json:"pollInterval,omitempty"`

	// BackendConfirmationInterval defines how often to poll StorageGrid for confirmation
	// that a tenant deletion has completed on the backend.
	// +kubebuilder:validation:XValidation:rule="duration(self) >= duration('5s')",message="backendConfirmationInterval must be at least 5s"
	// +kubebuilder:default="1m"
	// +optional
	BackendConfirmationInterval *metav1.Duration `json:"backendConfirmationInterval,omitempty"`
}

type TenantDeletionPolicy struct {
	// RetentionDuration specifies the duration to retain resources after deletion is requested.
	// Accepts values like "60m", "24h", etc., using the standard Kubernetes duration format.
	// set this to 0 to disable retention.
	// Defaults to "168h" (7 days).
	// +optional
	// +kubebuilder:default="168h"
	// +kubebuilder:validation:XValidation:rule="duration(self) <= duration('720h')",message="retentionDuration must not exceed 30 days"
	RetentionDuration *metav1.Duration `json:"retentionDuration,omitempty"`

	// Policy specifies the deletion policy for tenants.
	// Possible values:
	// - "Delete": Tenants are deleted on the backend immediately.
	// - "Retain": (default) Tenants are retained and need to be manually deleted later.
	// - "RetainThenDelete": Tenants are retained for the duration specified in RetentionDuration, then deleted.
	// +kubebuilder:validation:Enum=Delete;Retain;RetainThenDelete
	// +kubebuilder:default="Retain"
	// +optional
	Policy TenantDeletionPolicyType `json:"policy,omitempty"`
}

// StorageGridStatus defines the observed state of StorageGrid.
type StorageGridStatus struct {
	// INSERT ADDITIONAL STATUS FIELD - define observed state of cluster.
	// Important: Run "make" to regenerate code after modifying this file.

	// list of available regions for tenants.
	Regions []string `json:"regions,omitempty"`

	// DefaultRegion for buckets created in the StorageGrid.
	// +optional
	DefaultBucketRegion string `json:"defaultBucketRegion,omitempty"`

	// Currently active tenant deletion policy.
	// +optional
	// +kubebuilder:default={}
	DefaultTenantDeletionPolicy *TenantDeletionPolicy `json:"defaultTenantDeletionPolicy,omitempty"`

	// Currently active default S3 Object Lock retention ceiling in days, applied to tenants
	// that do not set spec.s3ObjectLock.maxRetentionInDays themselves.
	// +optional
	DefaultMaxRetentionInDays int32 `json:"defaultMaxRetentionInDays,omitempty"`

	// Usage of the StorageGrid summarizes the usage of all tenants.
	// +optional
	StorageGridUsage StorageGridUsage `json:"usage,omitempty"`

	// Ready mirrors the status of the Ready condition, which tools should prefer.
	// +kubebuilder:default=false
	Ready bool `json:"ready,omitempty"`

	// S3ObjectLockAvailable indicates whether S3 Object Lock is enabled grid-wide.
	// nil means the capability has not yet been probed (or last probe failed and no prior value exists).
	// Derived from /grid/compliance-global complianceEnabled.
	// +optional
	// +kubebuilder:default=false
	S3ObjectLockAvailable *bool `json:"s3ObjectLockAvailable,omitempty"`

	// ObservedGeneration is the metadata.generation the controller last reconciled.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Conditions describe the current state of the grid. Ready summarizes Synced and Reachable; S3ObjectLockSupported reports
	// the grid-wide S3 Object Lock capability.
	// +optional
	// +patchStrategy=merge
	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty" patchStrategy:"merge" patchMergeKey:"type" protobuf:"bytes,1,rep,name=conditions"`
}

type StorageGridUsage struct {
	// currently removed anything but the tenantCound because it's too hard to deal with due to potential duplicates.

	// total objects stored by the StorageGrid from the linked tenants.
	// +optional
	// ObjectCount int64 `json:"objectCount,omitempty"`.

	// total buckets created by the StorageGrid from the linked tenants.
	// +optional
	// BucketCount int `json:"bucketCount,omitempty"`.

	// total bytes stored by the StorageGrid from the linked tenants.
	// +optional
	// UsedBytes *resource.Quantity `json:"bytes,omitempty"`.

	// total tenants linked to the StorageGrid.
	// +optional
	TenantCount int `json:"tenantCount,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName={"sg","sgs"}
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status",description="Whether the StorageGrid is ready"
// +kubebuilder:printcolumn:name="Reason",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].reason",description="Why the StorageGrid is (not) ready"
// +kubebuilder:printcolumn:name="Tenants",type="integer",JSONPath=".status.usage.tenantCount",description="Number of tenants on the grid"
// +kubebuilder:printcolumn:name="ObjectLock",type="boolean",JSONPath=".status.s3ObjectLockAvailable",description="Whether S3 Object Lock is enabled grid-wide"
// +kubebuilder:printcolumn:name="DeletionPolicy",type="string",JSONPath=".status.defaultTenantDeletionPolicy.policy",description="Deletion policy by default for tenants"
// +kubebuilder:printcolumn:name="Endpoint",type="string",JSONPath=".spec.managementEndpoint",description="Management API endpoint",priority=1
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"

// StorageGrid is the Schema for the storagegrids API.
type StorageGrid struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   StorageGridSpec   `json:"spec,omitempty"`
	Status StorageGridStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// StorageGridList contains a list of StorageGrid.
type StorageGridList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []StorageGrid `json:"items"`
}

func init() {
	SchemeBuilder.Register(&StorageGrid{}, &StorageGridList{})
}
