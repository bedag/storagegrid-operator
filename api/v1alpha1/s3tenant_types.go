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
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!.
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// S3TenantSpec defines the desired state of S3Tenant.
type S3TenantSpec struct {
	// embed the common tenant spec.
	CommonTenantSpec `json:",inline"`

	// S3TenantAccountRef is an optional reference to an existing S3TenantAccount to claim.
	// When specified, the S3Tenant will claim the referenced S3TenantAccount instead of creating a new one.
	// This field is immutable once set.
	// Similar to PersistentVolumeClaim's volumeName, this allows claiming existing accounts.
	// +optional
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="s3TenantAccountRef is immutable"
	S3TenantAccountRef *corev1.LocalObjectReference `json:"s3TenantAccountRef,omitempty"`

	// DeletionPollInterval overrides how often this tenant re-checks whether its blocked
	// deletion can proceed (for example while waiting for linked S3Buckets to be deleted).
	// Falls back to the StorageGrid spec.operations.deletion.pollInterval, then to 30s.
	// This is only a backstop: the tenant is also woken directly by its watch on S3Bucket.
	// +kubebuilder:validation:XValidation:rule="duration(self) >= duration('5s')",message="deletionPollInterval must be at least 5s"
	// +optional
	DeletionPollInterval *metav1.Duration `json:"deletionPollInterval,omitempty"`
}

// S3TenantStatus defines the observed state of S3Tenant.
//
// It is deliberately a subset of the S3TenantAccount status: it shows what a namespace user
// needs to work with the tenant, and leaves the account's life cycle details (backend name,
// deletion policy, retention, root credentials) on the cluster-scoped S3TenantAccount.
type S3TenantStatus struct {
	// Phase is a short summary of the tenant's binding, for kubectl output.
	// Tools should rely on conditions instead.
	// - "Pending": the tenant is not bound yet; the Bound condition says what it waits for.
	//   S3Buckets and S3Accesses wait until it is bound.
	// - "Bound": the tenant is bound to its S3TenantAccount. Check the Ready condition to
	//   see whether the account is usable.
	// - "Deleting": the tenant is being deleted; the Deleting condition says what it waits for.
	// +optional
	// +kubebuilder:default="Pending"
	// +kubebuilder:validation:Enum=Pending;Bound;Deleting
	Phase Phase `json:"phase,omitempty"`

	// ObservedGeneration is the metadata.generation the controller last reconciled.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Conditions describe the current state of the tenant. Ready summarizes Synced, Bound
	// and AccountReady, and while the tenant terminates carries the reason of Deleting.
	// ConfigurationSynced reports whether the account has applied the latest spec.
	// +optional
	// +patchStrategy=merge
	// +listType=map
	// +listMapKey=type
	// +kubebuilder:validation:MaxItems=32
	Conditions []metav1.Condition `json:"conditions,omitempty" patchStrategy:"merge" patchMergeKey:"type" protobuf:"bytes,1,rep,name=conditions"`

	// S3TenantAccountRef references the S3TenantAccount this tenant is bound to.
	// +optional
	S3TenantAccountRef *corev1.ObjectReference `json:"s3TenantAccountRef,omitempty"`

	// LinkedBuckets lists the S3Buckets that reference this tenant. Buckets created outside
	// the operator are not listed.
	// +optional
	LinkedBuckets []string `json:"linkedBuckets,omitempty"`

	// The backend tenant's quota, usage, regions, endpoints and credential Secrets,
	// mirrored from the bound S3TenantAccount.
	CommonTenantStatus `json:",inline"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName={"s3tnts","s3tnt"}
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status",description="Whether the tenant is ready"
// +kubebuilder:printcolumn:name="Phase",type="string",JSONPath=".status.phase",description="Binding phase of the tenant"
// +kubebuilder:printcolumn:name="Capacity",type="string",JSONPath=".status.quota.limit",description="Storage quota of the tenant"
// +kubebuilder:printcolumn:name="Used",type="string",JSONPath=".status.quota.used",description="Storage used by the tenant"
// +kubebuilder:printcolumn:name="Endpoint",type="string",JSONPath=".status.s3EndpointConfig.url",description="S3 endpoint URL"
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:printcolumn:name="Class",type="string",JSONPath=".status.s3EndpointConfig.s3TenantClassName",description="The S3TenantClass of the tenant",priority=1
// +kubebuilder:printcolumn:name="StorageGrid",type="string",JSONPath=".spec.storageGridRef.name",description="The StorageGrid this tenant belongs to",priority=1
// +kubebuilder:printcolumn:name="Account",type="string",JSONPath=".status.s3TenantAccountRef.name",description="The S3TenantAccount bound to this tenant",priority=1
// +kubebuilder:printcolumn:name="Reason",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].reason",description="Why the tenant is (not) ready",priority=1
// +kubebuilder:printcolumn:name="Message",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].message",description="Details of the Ready condition",priority=1

// S3Tenant is the Schema for the s3tenants API.
type S3Tenant struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec S3TenantSpec `json:"spec,omitempty"`
	// +kubebuilder:default={}
	Status S3TenantStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// S3TenantList contains a list of S3Tenant.
type S3TenantList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []S3Tenant `json:"items"`
}

// CanServeBackendOperations reports whether a dependent resource (S3Bucket, S3Access) may
// use this tenant to reach the StorageGrid backend. Pass dependentTerminating=true when the
// caller is itself being deleted.
//
// The tenant must be Bound: its backend tenant and admin credentials exist. Whether the
// account is ready does not matter here - a grid outage fails the dependent's own backend
// calls, and a tenant over its quota must still let users delete data and buckets.
//
// A terminating tenant still serves cleanup. Its backend tenant and admin credentials live
// until the S3TenantAccount finalizes, and the tenant blocks its own deletion on exactly
// these dependents - so refusing them while it terminates would deadlock the pair: the
// bucket could never finalize, and the tenant would wait on it forever. A dependent that is
// not being deleted is still refused, since there is no point starting new work against a
// tenant that is going away.
func (t *S3Tenant) CanServeBackendOperations(dependentTerminating bool) bool {
	// An operator older than the Bound condition reported the binding through the phase only.
	bound := t.Status.Phase == PhaseBound || t.Status.Phase == PhaseDeleting
	if c := meta.FindStatusCondition(t.Status.Conditions, ConditionTypeBound); c != nil {
		bound = c.Status == metav1.ConditionTrue
	}

	if t.Status.Phase == PhaseDeleting || !t.DeletionTimestamp.IsZero() {
		return bound && dependentTerminating
	}

	return bound
}

func init() {
	SchemeBuilder.Register(&S3Tenant{}, &S3TenantList{})
}
