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
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!.
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// S3BucketSpec defines the desired state of S3Bucket.
type S3BucketSpec struct {
	// INSERT ADDITIONAL SPEC FIELDS - desired state of cluster.
	// Important: Run "make" to regenerate code after modifying this file.

	// If bucketName the operator will try to create the bucket with the name
	// set here instead of using the default metadata.name-<resource-uid> format.
	// Note that bucket names must be globally unique in S3, so this may lead to creation failures
	// if the specified name is already taken.
	// This field is only honored during creation.
	// After successful creation, the effective name is recorded in status.bucketName
	// and further changes to this field are ignored.
	// +optional
	BucketName *string `json:"bucketName,omitempty"`

	// region of the S3 Bucket.
	// +optional
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="region is immutable"
	Region string `json:"region,omitempty"`

	// S3ObjectLock configures S3 Object Lock for this bucket.
	// When omitted, object lock is disabled (Mode=Disabled).
	// Requires the parent StorageGrid to have S3 Object Lock enabled grid-wide.
	// Compliance mode additionally requires the parent tenant's s3ObjectLock.mode to be Compliance.
	// Note: changes to mode/retention apply to NEW objects only; existing objects keep their prior settings.
	// +optional
	S3ObjectLock *S3ObjectLockBucketSpec `json:"s3ObjectLock,omitempty"`

	// Consistency selects the StorageGRID consistency value for this bucket, trading
	// read-after-write guarantees against availability across sites.
	// When omitted the operator does not manage consistency at all: an imported or
	// administrator-tuned bucket keeps whatever value it has. When set, the operator owns the
	// setting and overrides any out-of-band change. When removed after having been set, the
	// bucket is reverted to the grid default (ReadAfterNewWrite) and left unmanaged.
	// A change applies only to objects ingested after it.
	// The enum is declared on the BucketConsistency type.
	// +optional
	Consistency BucketConsistency `json:"consistency,omitempty"`

	// tenant the bucket will be created in.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="s3TenantRef is immutable"
	S3TenantRef corev1.ObjectReference `json:"s3TenantRef,omitempty"`

	// Deprecated: Use bucketPolicies instead for structured, validated, and reusable bucket policy management.
	// Specify a raw S3 bucket policy as JSON to apply to the bucket.
	// Mutually exclusive with bucketPolicies — setting both is rejected by the validating webhook.
	// +optional
	BucketPolicyJson string `json:"bucketPolicyJson,omitempty"`

	// BucketPolicies defines structured S3 bucket policies by referencing S3Policy or GlobalS3Policy
	// resources and specifying the Principal (who) at binding time. All entries are merged into a
	// single S3 bucket policy document applied via PutBucketPolicy.
	// Mutually exclusive with bucketPolicyJson — setting both is rejected by the validating webhook.
	// +optional
	BucketPolicies []BucketPolicyBinding `json:"bucketPolicies,omitempty"`

	// LifecycleManagement controls the operator-managed S3 bucket lifecycle configuration.
	// Defaults to {expirationInDays: 0}, which disables lifecycle management for the bucket
	// (any previously-applied lifecycle configuration will be removed by the operator).
	// Setting expirationInDays > 0 instructs StorageGRID to delete current object versions
	// after that many days from ingestion. Note: on versioned buckets, this only places a
	// delete marker on the current version; previous versions are not removed (an event will be
	// emitted in that case).
	// +kubebuilder:default={expirationInDays: 0}
	// +optional
	LifecycleManagement *LifecycleManagementSpec `json:"lifecycleManagement,omitempty"`

	// DrainPollInterval overrides the StorageGrid drain polling frequency for this bucket.
	// When set, replaces the two-tier polling strategy with this single interval.
	// Use for buckets needing different polling behavior (e.g., huge bucket = 4h+, urgent = 1m).
	// A zero interval would translate to "never requeue" and silently stall the drain,
	// so a lower bound is enforced.
	// +kubebuilder:validation:XValidation:rule="duration(self) >= duration('5s')",message="drainPollInterval must be at least 5s"
	// +optional
	DrainPollInterval *metav1.Duration `json:"drainPollInterval,omitempty"`

	// DrainStuckThreshold overrides when to consider this bucket's drain stuck.
	// Use for buckets with expected slow drain rates (e.g., 24h+ for multi-billion object bucket).
	// +kubebuilder:validation:XValidation:rule="duration(self) >= duration('5s')",message="drainStuckThreshold must be at least 5s"
	// +optional
	DrainStuckThreshold *metav1.Duration `json:"drainStuckThreshold,omitempty"`

	// ConnectionDetails controls whether the operator synthesizes a Kubernetes Secret
	// containing the data needed to connect to this bucket (access key id, secret access key,
	// endpoint URL, region, bucket name) for direct consumption by user workloads.
	// Defaults to {mode: All}.
	// +kubebuilder:default={mode: All}
	// +optional
	ConnectionDetails *ConnectionDetailsSpec `json:"connectionDetails,omitempty"`
}

// S3BucketStatus defines the observed state of S3Bucket.
type S3BucketStatus struct {
	// AccessKeyId is StorageGrid's ID of the bucket's administrative S3 key pair, which the
	// operator needs to replace the keys. It is not the S3 access key: that is in the Secret
	// named by s3AdminKeysSecretRef.
	// +optional
	AccessKeyId string `json:"accessKeyId,omitempty"`

	// Region is the region the bucket was created in.
	// +optional
	Region string `json:"region,omitempty"`

	// BucketName is the bucket's name on the backend: spec.bucketName or, when unset, a
	// generated unique name. Set once the bucket exists.
	// +optional
	BucketName string `json:"bucketName,omitempty"`

	// BucketUsage reports the number of objects and bytes stored in the bucket.
	// +optional
	BucketUsage BucketUsage `json:"bucketUsage,omitempty"`

	// S3AdminKeysSecretRef is the Secret holding the bucket's administrative S3 keypair
	// (accessKeyId, secretAccessKey), which can manage this bucket and its objects. The
	// operator creates it as s3bucket-<name>-s3-admin-keypair and overwrites changes to it.
	// +optional
	S3AdminKeysSecretRef *corev1.LocalObjectReference `json:"s3AdminKeysSecretRef"`

	// S3EndpointConfig describes how to reach the bucket over the S3 API.
	// +optional
	S3EndpointConfig *S3EndpointConfig `json:"s3EndpointConfig,omitempty"`

	// LastAppliedPolicy is the bucket policy last applied from the deprecated
	// spec.bucketPolicyJson. Internal: the operator uses it to detect drift.
	// +optional
	LastAppliedPolicy string `json:"lastAppliedPolicy,omitempty"`

	// LastAppliedBucketPolicies is a fingerprint of the bucket policy last applied from
	// spec.bucketPolicies, empty when no structured bucket policy is managed.
	// Internal: the operator uses it to detect drift.
	// +optional
	LastAppliedBucketPolicies string `json:"lastAppliedBucketPolicies,omitempty"`

	// LastAppliedLifecycle is a fingerprint of the lifecycle configuration last applied,
	// empty when no lifecycle configuration is managed.
	// Internal: the operator uses it to detect drift.
	// +optional
	LastAppliedLifecycle string `json:"lastAppliedLifecycle,omitempty"`

	// LastAppliedConsistency is the consistency value the operator last successfully applied.
	// It decides whether clearing spec.consistency must revert the bucket to the grid default:
	// empty means the operator has never set this bucket's consistency and must not change it.
	// Diagnostic only — drift is always detected by reading the live value from the backend.
	// +optional
	LastAppliedConsistency BucketConsistency `json:"lastAppliedConsistency,omitempty"`

	// ConnectionDetailsSecretRef is set to the user-facing connection-details Secret
	// projected by the operator (when spec.connectionDetails.mode is All). Cleared when
	// mode is Disabled. Tracks the actually-deployed Secret name so a destinationSecret
	// rename or a re-enable after Disabled can clean up the previous Secret.
	// +optional
	ConnectionDetailsSecretRef *corev1.LocalObjectReference `json:"connectionDetailsSecretRef,omitempty"`

	// Phase is a short summary of the bucket's life cycle, for kubectl output.
	// Tools should rely on conditions instead.
	// +kubebuilder:default="Pending"
	Phase BucketPhase `json:"phase,omitempty"`

	// DrainStatus tracks active drain operation progress.
	// Only present during active drain. Cleared when drain completes or is canceled.
	// +optional
	DrainStatus *BucketDrainStatus `json:"drainStatus,omitempty"`

	// ObservedGeneration is the metadata.generation the controller last reconciled.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Conditions describe the current state of the bucket. Ready summarizes Synced,
	// TenantReady and Created. ObjectLockSynced, LifecycleSynced, ConsistencySynced and
	// PolicySynced report the individual bucket settings; Draining and Deleting report
	// long-running operations; OwnershipConflict reports a connection-details Secret owned
	// by someone else.
	// +optional
	// +patchStrategy=merge
	// +listType=map
	// +listMapKey=type
	// +kubebuilder:validation:MaxItems=32
	Conditions []metav1.Condition `json:"conditions,omitempty" patchStrategy:"merge" patchMergeKey:"type" protobuf:"bytes,1,rep,name=conditions"`
}

// BucketUsage reports what a bucket stores.
type BucketUsage struct {
	// ObjectCount is the number of objects stored in the bucket.
	// +default=0
	ObjectCount int `json:"objectCount"`

	// Bytes is the amount of data stored in the bucket.
	// +optional
	Bytes *resource.Quantity `json:"bytes,omitempty"`
}

// BucketPolicyBinding binds an S3Policy or GlobalS3Policy to a bucket with explicit principals.
// The referenced policy defines the rules (actions, effect, scope); the binding adds the
// Principal (who) context. All bindings on a bucket are merged into one S3 bucket policy document.
type BucketPolicyBinding struct {
	// Reference to the S3Policy or GlobalS3Policy that defines the rules.
	// +kubebuilder:validation:Required
	PolicyRef PolicyRef `json:"policyRef"`

	// Principals specifies who the policy applies to.
	// Use "*" for anonymous/public access, a tenant ID for all users in that tenant,
	// or an ARN for specific identities (e.g. "arn:aws:iam::123456789012:user/JohnDoe").
	// When omitted, defaults to the bucket's tenant account ID (all authenticated users in the tenant).
	// +optional
	Principals []string `json:"principals,omitempty"`
}

// BucketConsistency selects the StorageGRID consistency value for a bucket. It controls the
// trade-off between the availability of objects in the bucket and the guarantee that a read
// returns the most recently written data.
// +kubebuilder:validation:Enum=All;StrongGlobal;StrongSite;ReadAfterNewWrite;Available
type BucketConsistency string

const (
	// BucketConsistencyAll requires all nodes to receive the data immediately, or the request fails.
	BucketConsistencyAll BucketConsistency = "All"
	// BucketConsistencyStrongGlobal guarantees read-after-write for all client requests across all sites.
	BucketConsistencyStrongGlobal BucketConsistency = "StrongGlobal"
	// BucketConsistencyStrongSite guarantees read-after-write for all client requests within a site.
	BucketConsistencyStrongSite BucketConsistency = "StrongSite"
	// BucketConsistencyReadAfterNewWrite guarantees read-after-write for new objects and eventual
	// consistency for object updates. This is the grid default and is recommended for most cases.
	BucketConsistencyReadAfterNewWrite BucketConsistency = "ReadAfterNewWrite"
	// BucketConsistencyAvailable provides eventual consistency for both new objects and updates.
	// Not supported for S3 FabricPool buckets.
	BucketConsistencyAvailable BucketConsistency = "Available"
)

// S3ObjectLockMode represents the configured S3 Object Lock retention mode for a bucket
// or the maximum allowed mode for a tenant.
// +kubebuilder:validation:Enum=Disabled;Governance;Compliance
type S3ObjectLockMode string

const (
	// S3ObjectLockModeDisabled means S3 Object Lock is not configured.
	S3ObjectLockModeDisabled S3ObjectLockMode = "Disabled"
	// S3ObjectLockModeGovernance allows objects to be retained but privileged users can override.
	S3ObjectLockModeGovernance S3ObjectLockMode = "Governance"
	// S3ObjectLockModeCompliance enforces strict retention; nobody can override or delete protected objects.
	S3ObjectLockModeCompliance S3ObjectLockMode = "Compliance"
)

// LifecycleManagementSpec configures the operator-managed S3 bucket lifecycle.
// v1 supports a single rule that expires current object versions after a fixed number
// of days from ingestion (maps to S3 Expiration.Days with no filter).
type LifecycleManagementSpec struct {
	// ExpirationInDays is the number of days from object ingestion after which the current
	// version of an object is deleted by StorageGRID. Maps to the S3 lifecycle rule
	// `Expiration.Days`.
	// Set to 0 to explicitly disable lifecycle management for this bucket. Any previously
	// applied lifecycle configuration will be removed by the operator.
	// On versioned buckets, expiration only places a delete marker on the current version;
	// noncurrent versions are NOT removed by this rule (a warning event is emitted).
	// +kubebuilder:validation:Minimum=0
	ExpirationInDays int32 `json:"expirationInDays"`
}

// S3ObjectLockRetentionNoDefault is the retentionInDays sentinel that enables S3 Object Lock on a
// bucket without configuring a default retention. Clients (e.g. Veeam) then set retention per object.
const S3ObjectLockRetentionNoDefault int32 = -1

// S3ObjectLockBucketSpec configures S3 Object Lock for a bucket.
// +kubebuilder:validation:XValidation:rule="!has(self.mode) || self.mode == 'Disabled' || (has(self.retentionInDays) && self.retentionInDays != 0)",message="retentionInDays is required when mode is not Disabled: use a positive number of days, or -1 for no default retention"
type S3ObjectLockBucketSpec struct {
	// Mode is the default retention mode applied to new objects.
	// - Disabled: object lock is not enabled on the bucket.
	// - Governance: privileged users may bypass retention.
	// - Compliance: retention is strictly enforced
	// Cannot be more restrictive than the tenant's s3ObjectLock.mode. When Compliance, the tenant must also have s3ObjectLock.mode=Compliance.
	// +kubebuilder:validation:Enum=Disabled;Governance;Compliance
	// +optional
	Mode S3ObjectLockMode `json:"mode,omitempty"`

	// RetentionInDays is the default retention period applied to new objects when Mode is not Disabled.
	// Required when Mode is not Disabled. Capped by the parent tenant's s3ObjectLock.maxRetentionInDays.
	// Set to -1 to enable Object Lock without a default retention ("Default retention: Disabled"),
	// leaving it to S3 clients to set retention per object; Mode then only acts against the tenant ceiling.
	// +kubebuilder:validation:Minimum=-1
	// +optional
	RetentionInDays int32 `json:"retentionInDays,omitempty"`
}

// BucketPhase represents the lifecycle phase of an S3 bucket.
// Aligned with tenant phases for consistency across the operator.
type BucketPhase string

const (
	// BucketPhasePending indicates the bucket is in initial state, waiting for dependencies.
	BucketPhasePending BucketPhase = "Pending"
	// BucketPhaseReady indicates the bucket is ready for normal operations.
	BucketPhaseReady BucketPhase = "Ready"
	// BucketPhaseFailed indicates the bucket is in a failed state. Check conditions for details.
	BucketPhaseFailed BucketPhase = "Failed"
	// BucketPhaseDraining indicates the bucket is actively being drained of objects.
	BucketPhaseDraining BucketPhase = "Draining"
	// BucketPhaseDeleting indicates the bucket is being deleted (finalization in progress).
	BucketPhaseDeleting BucketPhase = "Deleting"
)

// BucketDrainStatus tracks the progress of an active bucket drain operation.
type BucketDrainStatus struct {
	// StartedAt marks when the drain operation began.
	// If nil while IsDeletingObjects=true, indicates orphaned drain (not initiated by operator).
	// +optional
	StartedAt *metav1.Time `json:"startedAt,omitempty"`

	// IsDeletingObjects indicates if StorageGrid is currently deleting objects.
	IsDeletingObjects bool `json:"isDeletingObjects"`

	// InitialObjectCount is the number of objects when drain started.
	InitialObjectCount int32 `json:"initialObjectCount,omitempty"`

	// InitialObjectBytes is the total bytes when drain started.
	InitialObjectBytes int64 `json:"initialObjectBytes,omitempty"`

	// LastCheckedAt is when the operator last checked the drain progress on the backend.
	// +optional
	LastCheckedAt *metav1.Time `json:"lastCheckedAt,omitempty"`

	// LastProgressAt is when object count last decreased (for stuck detection).
	// +optional
	LastProgressAt *metav1.Time `json:"lastProgressAt,omitempty"`

	// PreviousObjectCount is the object count from last check (to detect progress).
	PreviousObjectCount int64 `json:"previousObjectCount,omitempty"`

	// Message provides human-readable status information.
	Message string `json:"message,omitempty"`

	// NextPollInterval is how long the operator waits before it checks the drain progress
	// again. It is recomputed on every check from the current configuration and the elapsed
	// time, so configuration changes take effect immediately.
	NextPollInterval metav1.Duration `json:"nextPollInterval"`

	// TODO: Future enhancement - add ProgressPercentage for better UX:
	// ProgressPercentage int `json:"progressPercentage,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName={"s3bus","s3bu"}
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status",description="Whether the bucket is ready"
// +kubebuilder:printcolumn:name="Tenant",type="string",JSONPath=".spec.s3TenantRef.name",description="The S3Tenant the bucket belongs to"
// +kubebuilder:printcolumn:name="Bucket Name",type="string",JSONPath=".status.bucketName",description="Name of the bucket on the backend, for S3 clients"
// +kubebuilder:printcolumn:name="Objects",type="integer",JSONPath=".status.bucketUsage.objectCount",description="Number of objects in the bucket"
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:printcolumn:name="Size",type="string",JSONPath=".status.bucketUsage.bytes",description="Data stored in the bucket",priority=1
// +kubebuilder:printcolumn:name="Region",type="string",JSONPath=".status.region",description="Region of the bucket",priority=1
// +kubebuilder:printcolumn:name="Endpoint",type="string",JSONPath=".status.s3EndpointConfig.url",description="S3 endpoint URL",priority=1
// +kubebuilder:printcolumn:name="Reason",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].reason",description="Why the bucket is (not) ready",priority=1
// +kubebuilder:printcolumn:name="Message",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].message",description="Details of the Ready condition",priority=1

// S3Bucket is the Schema for the s3buckets API.
type S3Bucket struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   S3BucketSpec   `json:"spec,omitempty"`
	Status S3BucketStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// S3BucketList contains a list of S3Bucket.
type S3BucketList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []S3Bucket `json:"items"`
}

func init() {
	SchemeBuilder.Register(&S3Bucket{}, &S3BucketList{})
}
