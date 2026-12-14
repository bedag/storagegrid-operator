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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!.
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// S3TenantAccountSpec defines the desired state of S3TenantAccount.
// There's no field for the S3 Tenant Account name as the name specified in metadata.name will be used as the account name in the backend.
type S3TenantAccountSpec struct {
	// Features of the S3 Tenant.
	// Currently only maintained by admins.
	// +optional
	Features *S3TenantFeatures `json:"features,omitempty"`

	// Reference to the S3Tenant this account should be bounded by.
	// +optional
	S3TenantRef *corev1.ObjectReference `json:"s3TenantRef,omitempty"`

	// SecretRef for the root tenant user.
	// secret will be created and overridden by the operator, defaults to <S3 Tenant>-admin-credentials.
	// the secret must contain the following keys:
	//   data:
	//     username: <base64 encoded username>
	//     password: <base64 encoded password>
	// the root user is used to manage the tenant and perform administrative tasks.
	// the root user is only for the platform team and should not be used by end users.
	// +optional
	// +kubebuilder:default:={}
	RootSecretRef *corev1.ObjectReference `json:"rootSecretRef"`

	// Override where to store the secrets created for this account.
	// If not set, the secrets will be created in the same namespace as the S3Tenant.
	// If no tenant is specified, the secrets will be created in the operator namespace.
	// This will just create the secrets in the specified namespace, but not go back and delete old ones.
	// +optional
	SecretNamespace string `json:"secretNamespace,omitempty"`

	// Set tenantdeletionpolicy for this account.
	// this overrides the policy set in the StorageGrid CRD.
	// +optional
	TenantDeletionPolicy *TenantDeletionPolicy `json:"tenantDeletionPolicy,omitempty"`

	// Include the common tenant spec.
	CommonTenantSpec `json:",inline"`
}

// currently only maintained by admins.
type S3TenantFeatures struct {
	// Allow users to use CustomIdentitySource.
	// +optional
	CustomIdentitySource *bool `json:"customIdentitySource,omitempty"`

	// Enable PlatformServices like CloudMirror.
	// +optional
	PlatformServices *bool `json:"platformServices,omitempty"`

	// Enable SelectObjectContent API to filter and retrieve object data.
	// +optional
	SelectObjectContent *bool `json:"selectObjectContent,omitempty"`
}

// S3TenantAccountStatus defines the observed state of S3TenantAccount.
type S3TenantAccountStatus struct {
	// Phase is a short summary of the account's life cycle, for kubectl output, like a
	// PersistentVolume's. It does not say whether the account is usable: the Ready
	// condition does. Tools should rely on conditions.
	// - "Pending": the backend tenant is not created or imported yet.
	// - "Available": the backend tenant exists and no S3Tenant is bound, so one can claim it.
	//   A retained account is Available until status.deletionTimestamp, if that is set.
	// - "Bound": an S3Tenant is bound to the account.
	// - "Deleting": the account is being deleted; the Deleting condition says what it waits for.
	// Ready, Failed, RetainThenDelete and InProgress are no longer set; they stay allowed so
	// an older operator version can still write the status.
	// +optional
	// +kubebuilder:default="Pending"
	// +kubebuilder:validation:Enum=Pending;Available;Bound;Deleting;Ready;Failed;RetainThenDelete;InProgress
	Phase Phase `json:"phase,omitempty"`

	// ObservedGeneration is the metadata.generation the controller last reconciled.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Conditions describe the current state of the account. Ready summarizes Synced,
	// StorageGridReady and QuotaSufficient. Bound, Created, Retained,
	// DeletionTimestampReached and Deleting describe the binding and deletion life cycle.
	// +optional
	// +patchStrategy=merge
	// +listType=map
	// +listMapKey=type
	// +kubebuilder:validation:MaxItems=32
	Conditions []metav1.Condition `json:"conditions,omitempty" patchStrategy:"merge" patchMergeKey:"type" protobuf:"bytes,1,rep,name=conditions"`

	// The backend tenant's quota, usage, regions, endpoints and credential Secrets. The bound
	// S3Tenant mirrors exactly these fields.
	CommonTenantStatus `json:",inline"`

	// S3AdminAccessKeyId is the ID of the tenant's administrative S3 access key.
	// +optional
	S3AdminAccessKeyId string `json:"s3AdminAccessKeyId,omitempty"`

	// Description is the compiled backend tenant description, including the ownership
	// metadata, the user description and additional metadata. Used to detect drift.
	// +optional
	Description string `json:"description,omitempty"`

	// S3TenantRef references the S3Tenant bound to this account.
	// +optional
	S3TenantRef *corev1.ObjectReference `json:"s3TenantRef,omitempty"`

	// BoundTenant is the namespace/name of the S3Tenant bound to this account (display field).
	// +optional
	BoundTenant string `json:"boundTenant,omitempty"`

	// ObservedTenantBackendName is the tenant's current name on the backend.
	// +optional
	// +kubebuilder:default=""
	ObservedTenantBackendName *string `json:"observedTenantBackendName,omitempty"`

	// DesiredTenantBackendName is the name the tenant should have on the backend.
	// +optional
	DesiredTenantBackendName *string `json:"desiredTenantBackendName,omitempty"`

	// DeletionTimestamp is when a retained account is due for deletion (kubectl get -o wide
	// shows it as Retain Until). Once reached, the account is deleted both in Kubernetes and on the backend.
	// +optional
	DeletionTimestamp *metav1.Time `json:"deletionTimestamp,omitempty"`

	// RootSecretRef is the Secret holding the tenant root user's credentials.
	// The root user is for the platform team only and must not be handed to end users.
	// +optional
	// +kubebuilder:default:={}
	RootSecretRef *corev1.ObjectReference `json:"rootSecretRef"`

	// TenantDeletionPolicy is the deletion policy in effect: the account's
	// spec.tenantDeletionPolicy, or else the StorageGrid default.
	// +optional
	TenantDeletionPolicy *TenantDeletionPolicy `json:"tenantDeletionPolicy,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName={"s3accs","s3acc"}
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status",description="Whether the account is ready"
// +kubebuilder:printcolumn:name="Phase",type="string",JSONPath=".status.phase",description="Life cycle phase of the account"
// +kubebuilder:printcolumn:name="S3Tenant",type="string",JSONPath=".status.boundTenant",description="The S3Tenant bound to this account"
// +kubebuilder:printcolumn:name="Backend Name",type="string",JSONPath=".status.observedTenantBackendName",description="Name of the tenant on the backend"
// +kubebuilder:printcolumn:name="Capacity",type="string",JSONPath=".status.quota.limit",description="Storage quota of the tenant"
// +kubebuilder:printcolumn:name="Deletion Policy",type="string",JSONPath=".status.tenantDeletionPolicy.policy",description="What happens to the backend tenant when its S3Tenant is deleted"
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:printcolumn:name="Retain Until",type="string",JSONPath=".status.deletionTimestamp",description="When a retained account is deleted",priority=1
// +kubebuilder:printcolumn:name="StorageGrid",type="string",JSONPath=".spec.storageGridRef.name",description="The StorageGrid this account belongs to",priority=1
// +kubebuilder:printcolumn:name="Tenant ID",type="string",JSONPath=".status.tenantID",description="StorageGrid account ID",priority=1
// +kubebuilder:printcolumn:name="Class",type="string",JSONPath=".status.s3EndpointConfig.s3TenantClassName",description="The S3TenantClass of the account",priority=1
// +kubebuilder:printcolumn:name="Endpoint",type="string",JSONPath=".status.s3EndpointConfig.url",description="S3 endpoint URL",priority=1
// +kubebuilder:printcolumn:name="Reason",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].reason",description="Why the account is (not) ready",priority=1
// +kubebuilder:printcolumn:name="Message",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].message",description="Details of the Ready condition",priority=1

// S3TenantAccount is the Schema for the s3tenantaccounts API.
type S3TenantAccount struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec S3TenantAccountSpec `json:"spec,omitempty"`
	// +kubebuilder:default={}
	Status S3TenantAccountStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// S3TenantAccountList contains a list of S3TenantAccount.
type S3TenantAccountList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []S3TenantAccount `json:"items"`
}

func init() {
	SchemeBuilder.Register(&S3TenantAccount{}, &S3TenantAccountList{})
}
