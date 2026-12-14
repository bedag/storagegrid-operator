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
)

// Phase is the life cycle phase of an S3TenantAccount or S3Tenant. Like a PersistentVolume's
// phase it tracks the binding, not health: the Ready condition says whether the resource is
// usable right now.
type Phase string

const (
	// PhasePending means the backend tenant does not exist yet (account), or the tenant is
	// not bound yet (S3Tenant).
	PhasePending Phase = "Pending"
	// PhaseAvailable means the account's backend tenant exists and no S3Tenant is bound, so
	// one can claim it, like an Available PersistentVolume.
	PhaseAvailable Phase = "Available"
	// PhaseBound means the account and its S3Tenant are bound.
	PhaseBound Phase = "Bound"
	// PhaseDeleting means the resource is being deleted.
	PhaseDeleting Phase = "Deleting"
)

// TenantPhases lists every phase the S3TenantAccount controller sets; the Phase enum marker on
// S3TenantAccountStatus must allow each one.
var TenantPhases = []Phase{PhasePending, PhaseAvailable, PhaseBound, PhaseDeleting}

// S3TenantPhases lists every phase the S3Tenant controller sets; the Phase enum marker on
// S3TenantStatus must allow each one. Like a PersistentVolumeClaim, an S3Tenant only reports
// whether it is bound - the account's own life cycle is visible on the S3TenantAccount.
var S3TenantPhases = []Phase{PhasePending, PhaseBound, PhaseDeleting}

// TenantMetadataValue is one value written into the tenant description, so it must fit on one line.
// +kubebuilder:validation:MaxLength=256
// +kubebuilder:validation:Pattern=`^[^\r\n]*$`
type TenantMetadataValue string

// CommonTenantSpec defines the common fields for S3Tenant and S3TenantAccount.
type CommonTenantSpec struct {
	// Name to identify the S3 Tenant in the backned.
	// This name will be prefixed with predefined values.
	// to ensure uniqueness across the backend.
	Name string `json:"name,omitempty"`

	// User facing description of the S3 Tenant in Kubernetes.
	// This will be reflected in the backend. It must fit on one line, as the backend description is one key:value pair per line.
	// +optional
	// +kubebuilder:validation:Pattern=`^[^\r\n]*$`
	Description *string `json:"description,omitempty"`

	// As there is no metadata field in the backend, you can use this to add <field>:<value> pairs to the description.
	// Keys the operator writes itself are reserved. Keys use letters, digits, '_', '.' and '-'; values fit on one line.
	// +optional
	// +kubebuilder:validation:XValidation:rule="self.all(k, !(k in ['managed_by', 'cr_uid', 'cluster', 'cr_name', 'kubernetes_namespace', 'last_reconciled', 'user_description']))",message="additionalTenantMetadata must not use a key the operator writes"
	// +kubebuilder:validation:XValidation:rule="self.all(k, k.matches('^[A-Za-z0-9_.-]+$'))",message="additionalTenantMetadata keys may only contain letters, digits, '_', '.' and '-'"
	// +kubebuilder:validation:MaxProperties=32
	AdditionalTenantMetadata map[string]TenantMetadataValue `json:"additionalTenantMetadata,omitempty"`

	// define tenantclassname for s3 endpoint accessibility.
	// if not specified the default tenant class will be used.
	// +optional
	// +kubebuilder:validation:MaxLength=63
	S3TenantClassName string `json:"s3TenantClassName,omitempty"`

	// Configure which namespaces are allowed to create buckets in this tenant (supports wildcards).
	// if unset only the namespace of the tenant is allowed.
	// +optional
	AllowedNamespaces []string `json:"allowedNamespaces,omitempty"`

	// default bucket region to use.
	// if not set, the default region of the StorageGrid will be used.
	// +optional
	DefaultBucketRegion *string `json:"defaultBucketRegion,omitempty"`

	// SecretRef for the admin tenant user.
	// secret will be created and overridden by the operator, defaults to <S3 Tenant>-admin-credentials.
	// the secret must contain the following keys:
	//   data:
	//     username: <base64 encoded username>
	//     password: <base64 encoded password>
	// the admin user is used to manage the tenant and perform administrative tasks.
	// +optional
	// +kubebuilder:default:={}
	AdminSecretRef *corev1.ObjectReference `json:"adminSecretRef"`

	// SecretRef for the admin s3 keys.
	// secret will be created and overridden by the operator, defaults to <S3 Tenant>-s3-admin-keypair.
	// the secret must contain the following keys:
	//   data:
	//     accessKeyId: <base64 encoded access key id>
	//     secretAccessKey: <base64 encoded secret access key>
	// this is the administrative keypair to manage buckets and objects in the tenant.
	// +optional
	// +kubebuilder:default:={}
	S3AdminKeysSecretRef *corev1.ObjectReference `json:"s3AdminKeysSecretRef"`

	// the storage quota for the S3 Tenant.
	// should be specified using a quantity string (e.g., "512Mi", "1Gi").
	// Example:
	//   storageQuota: "1Gi"
	// +kubebuilder:validation:Required
	StorageQuota *resource.Quantity `json:"storageQuota,omitempty"`

	// StorageGrid reference.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="storageGridRef is immutable"
	StorageGridRef corev1.LocalObjectReference `json:"storageGridRef,omitempty"`

	// S3ObjectLock configures the maximum S3 Object Lock capabilities allowed for buckets in this tenant.
	// Mode acts as the ceiling on bucket-level mode (Disabled < Governance < Compliance).
	// Compliance requires the parent StorageGrid to have S3 Object Lock enabled grid-wide.
	// +optional
	S3ObjectLock *S3ObjectLockTenantSpec `json:"s3ObjectLock,omitempty"`
}

// S3ObjectLockTenantSpec configures the per-tenant S3 Object Lock policy.
// +kubebuilder:validation:XValidation:rule="self.mode == 'Disabled' || self.maxRetentionInDays > 0",message="spec.s3ObjectLock.maxRetentionInDays must be greater than 0 when mode is not Disabled"
type S3ObjectLockTenantSpec struct {
	// Mode is the maximum S3 Object Lock mode permitted for buckets owned by this tenant.
	// - Disabled: buckets in this tenant may not enable object lock.
	// - Governance: buckets may use Governance only.
	// - Compliance: buckets may use either Governance or Compliance
	// +kubebuilder:default="Disabled"
	// +kubebuilder:validation:Enum=Disabled;Governance;Compliance
	// +optional
	Mode S3ObjectLockMode `json:"mode,omitempty"`

	// MaxRetentionInDays caps the retentionInDays a bucket in this tenant may request.
	// Mapped to the backend tenant policy MaxRetentionDays.
	// Zero means inherit the grid-wide StorageGrid spec.defaultMaxRetentionInDays; the backend
	// always ends up with a concrete ceiling because StorageGrid does not accept an empty one.
	// +kubebuilder:default=0
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=36500
	// +optional
	MaxRetentionInDays int32 `json:"maxRetentionInDays,omitempty"`
}

// CommonTenantStatus is the observed state of the backend tenant that both the S3Tenant and
// its S3TenantAccount report. It holds only what a tenant user needs to work with the tenant
// (quota, usage, regions, endpoints, where the credentials are); everything that concerns the
// account's life cycle (backend name, deletion policy, root credentials, binding) lives on the
// cluster-scoped S3TenantAccount, which only platform administrators can read.
type CommonTenantStatus struct {
	// Quota is the tenant's storage quota and current usage against it.
	// +optional
	Quota QuotaStatus `json:"quota,omitempty"`

	// Regions lists the regions buckets of this tenant can be created in.
	// +optional
	Regions []string `json:"regions,omitempty"`

	// DefaultBucketRegion is the region new buckets use when they do not set one,
	// inherited from the StorageGrid unless the tenant sets spec.defaultBucketRegion.
	// +optional
	DefaultBucketRegion string `json:"defaultBucketRegion,omitempty"`

	// Usage counts the objects and buckets stored in the tenant.
	// +optional
	TenantUsage TenantUsage `json:"usage,omitempty"`

	// TenantID is the StorageGrid account ID of the tenant, for example to use as the
	// principal in bucket policies.
	// +optional
	TenantID string `json:"tenantID,omitempty"`

	// GridEndpoint is the StorageGrid management API endpoint. Use it, together with
	// TenantID and the admin credentials, to call the tenant management API.
	// +optional
	GridEndpoint string `json:"gridEndpoint,omitempty"`

	// TenantManagerURL opens the StorageGrid Tenant Manager web UI for this tenant.
	// Sign in with the admin credentials.
	// +optional
	TenantManagerURL string `json:"tenantManagerURL,omitempty"`

	// AdminSecretRef is the Secret holding the tenant admin user's username and password.
	// +optional
	// +kubebuilder:default:={}
	AdminSecretRef *corev1.ObjectReference `json:"adminSecretRef"`

	// S3AdminKeysSecretRef is the Secret holding the tenant's administrative S3 keypair
	// (accessKeyId, secretAccessKey), which can manage every bucket and object in the tenant.
	// +optional
	S3AdminKeysSecretRef *corev1.ObjectReference `json:"s3AdminKeysSecretRef"`

	// S3EndpointConfig describes how to reach the tenant's buckets over the S3 API.
	// +kubebuilder:default:={}
	S3EndpointConfig *S3EndpointConfig `json:"s3EndpointConfig,omitempty"`
}

type QuotaStatus struct {
	// Used is the storage currently used by the tenant.
	// +optional
	Used *resource.Quantity `json:"used,omitempty"`

	// Limit is the storage quota configured on the backend.
	// +optional
	Limit *resource.Quantity `json:"limit,omitempty"`
}

// S3EndpointConfig contains S3 endpoint configuration for accessing the tenant's buckets and objects.
// This represents a single gateway/loadbalancer configuration with multiple DNS names or IP addresses.
type S3EndpointConfig struct {
	// S3TenantClassName is the S3TenantClass this endpoint belongs to.
	// +optional
	// +kubebuilder:default=""
	S3TenantClassName string `json:"s3TenantClassName,omitempty"`

	// Addresses is the deduplicated list of DNS names and IP addresses for this S3 endpoint.
	// All addresses point to the same gateway/loadbalancer configuration.
	// Addresses always contains at least the DefaultAddress.
	// +optional
	Addresses []string `json:"addresses,omitempty"`

	// DefaultAddress is the primary address from the Addresses list.
	// This is the recommended address to use for S3 API access.
	// +optional
	DefaultAddress string `json:"defaultAddress,omitempty"`

	// Port is the HTTPS port for S3 API access.
	// +optional
	Port int32 `json:"port,omitempty"`

	// URL is the fully-qualified S3 endpoint URL composed from DefaultAddress and Port,
	// in the form `https://<defaultAddress>:<port>`. Populated by the operator whenever
	// the endpoint config is (re)computed; consumers should prefer this field over
	// re-composing the URL themselves.
	// +optional
	URL string `json:"url,omitempty"`

	// Protocol indicates the protocol to use for S3 API access (e.g., "https").
	// +optional
	// +kubebuilder:default="https"
	Protocol string `json:"protocol,omitempty"`

	// PathStyleAccess indicates if path-style S3 access is required.
	// When true, use path-style URLs (https://endpoint/bucket/key).
	// When false, use virtual-hosted-style URLs (https://bucket.endpoint/key).
	// Defaults to false if not set.
	// +optional
	// +kubebuilder:default=false
	PathStyleAccess *bool `json:"pathStyleAccess,omitempty"`
}

// TenantUsage counts what a tenant stores.
type TenantUsage struct {
	// ObjectCount is the number of objects stored in the tenant.
	// +optional
	ObjectCount int64 `json:"objectCount,omitempty"`

	// BucketCount is the number of buckets in the tenant, including buckets created outside
	// the operator.
	// +optional
	BucketCount int `json:"bucketCount,omitempty"`
}
