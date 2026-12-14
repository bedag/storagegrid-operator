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

// Condition types.
//
// The vocabulary follows the Kubernetes API conventions and the patterns of the large CNCF
// operators (Cluster API v1beta2, Crossplane, Flux/kstatus):
//
//   - every kind carries a summary Ready condition, plus Synced (did the last reconcile
//     apply the desired state without error) and, while terminating, Deleting;
//   - each external dependency gets its own <Dependency>Ready condition instead of one
//     generic "backing resource" condition, so kubectl describe names what is missing;
//   - long-running feature work gets a <Feature>Synced condition;
//   - names are PascalCase adjectives or past participles describing the observed state.
//
// See docs/architecture/status-conditions.md for which kind carries which condition.
const (
	// ConditionTypeReady summarizes whether the resource is fully operational. When False,
	// its reason and message are those of the first condition that blocks readiness.
	ConditionTypeReady = "Ready"

	// ConditionTypeSynced reports whether the last reconciliation applied the desired state
	// without error. Expected waits (for example a deletion blocked on linked buckets) keep
	// it True: they are progress, not failures. Same meaning as Crossplane's Synced.
	ConditionTypeSynced = "Synced"

	// ConditionTypeDeleting is set while a resource is being deleted. It carries the
	// reason the deletion has not completed yet (waiting for linked buckets, waiting
	// for backend confirmation, ...) so that a slow deletion is legible as progress
	// rather than as a failure. Deletion waits deliberately leave ConditionTypeSynced
	// true - they are waits, not errors.
	ConditionTypeDeleting = "Deleting"

	// ConditionTypeStorageGridReady reports whether the referenced StorageGrid is ready
	// and the operator can authenticate against its management API.
	ConditionTypeStorageGridReady = "StorageGridReady"

	// ConditionTypeTenantReady reports whether the referenced S3Tenant can serve backend
	// operations for this resource.
	ConditionTypeTenantReady = "TenantReady"

	// ConditionTypeBound reports the S3Tenant/S3TenantAccount binding, like a
	// PersistentVolumeClaim and its PersistentVolume. On an S3TenantAccount it is True
	// while an S3Tenant claims the account. On an S3Tenant it turns True once its account
	// has provisioned the backend tenant and its credentials, and stays True while the
	// account's binding holds, even while the account is not ready (see AccountReady).
	// S3Buckets and S3Accesses wait for it before they use the tenant.
	ConditionTypeBound = "Bound"

	// ConditionTypeAccountReady reports, on an S3Tenant, whether its bound S3TenantAccount
	// is usable. It carries the account's Ready reason but not its message, which is meant
	// for platform administrators.
	ConditionTypeAccountReady = "AccountReady"

	// ConditionTypeCreated records that the backend object (tenant or bucket) exists and
	// is owned by this resource. The controllers gate creation and import on it, so its
	// name must never change.
	ConditionTypeCreated = "Created"

	// ConditionTypeReachable reports whether the StorageGrid management API answers and
	// the grid is healthy enough to operate on.
	ConditionTypeReachable = "Reachable"

	// ConditionTypeQuotaSufficient reports whether the tenant's usage is below its quota.
	ConditionTypeQuotaSufficient = "QuotaSufficient"

	// ConditionTypeS3ObjectLockSupported reports whether S3 Object Lock is enabled grid-wide.
	ConditionTypeS3ObjectLockSupported = "S3ObjectLockSupported"

	// ConditionTypeConfigurationSynced reports, on an S3Tenant, whether the bound
	// S3TenantAccount has applied the tenant's current spec: False while the change is still
	// on its way, Unknown while the account is not bound.
	ConditionTypeConfigurationSynced = "ConfigurationSynced"

	// ConditionTypeObjectLockSynced reports whether the bucket's S3 Object Lock
	// configuration matches the spec.
	ConditionTypeObjectLockSynced = "ObjectLockSynced"

	// ConditionTypeLifecycleSynced reports whether the bucket's lifecycle configuration
	// matches the spec.
	ConditionTypeLifecycleSynced = "LifecycleSynced"

	// ConditionTypeConsistencySynced reports whether the bucket's consistency level
	// matches the spec.
	ConditionTypeConsistencySynced = "ConsistencySynced"

	// ConditionTypePolicySynced reports whether the bucket policy on the backend matches
	// spec.bucketPolicies (or the deprecated spec.bucketPolicyJson).
	ConditionTypePolicySynced = "PolicySynced"

	// ConditionTypeOwnershipConflict is an abnormal-true condition set when a resource the
	// operator would write (for example a connection-details Secret) is owned by
	// someone else.
	ConditionTypeOwnershipConflict = "OwnershipConflict"

	// ConditionTypeDraining is set while a bucket drain is in progress. The counts and
	// timing live in S3Bucket.status.drainStatus; this condition carries the state.
	ConditionTypeDraining = "Draining"

	// ConditionTypeRetained is set on an S3TenantAccount whose S3Tenant was deleted under the
	// Retain or RetainThenDelete policy; its reason is the policy. Under RetainThenDelete the
	// account is deleted at status.deletionTimestamp unless an S3Tenant claims it first.
	// The controller schedules that deletion from it, so its name must never change.
	ConditionTypeRetained = "Retained"

	// ConditionTypeDeletionTimestampReached is set once an S3TenantAccount whose S3Tenant was
	// deleted is due for deletion. A stuck deletion is retried from it, so its name must
	// never change.
	ConditionTypeDeletionTimestampReached = "DeletionTimestampReached"
)

// Legacy condition types. They were replaced by the vocabulary above. On the first reconcile
// after an upgrade each controller carries them over to their replacement (when that is not
// set yet) and removes them, so phases and event gates see the same state across the upgrade.
const (
	// LegacyConditionTypeReconcileSucceeded was renamed to ConditionTypeSynced.
	LegacyConditionTypeReconcileSucceeded = "ReconcileSucceeded"
	// LegacyConditionTypeBackingResourceReady was replaced by ConditionTypeStorageGridReady,
	// ConditionTypeTenantReady and, on an S3Tenant, ConditionTypeBound.
	LegacyConditionTypeBackingResourceReady = "BackingResourceReady"
	// LegacyConditionTypePending was merged into ConditionTypeBound on an S3Tenant.
	LegacyConditionTypePending = "Pending"
	// LegacyConditionTypeRetainThenDelete was merged into ConditionTypeRetained on an
	// S3TenantAccount: a condition type names a state, the policy is its reason.
	LegacyConditionTypeRetainThenDelete = "RetainThenDelete"
)

// LegacyConditionTypes lists the legacy types every kind drops on reconcile.
var LegacyConditionTypes = []string{
	LegacyConditionTypeReconcileSucceeded,
	LegacyConditionTypeBackingResourceReady,
	LegacyConditionTypePending,
}

// Condition reasons shared by every kind. Kind-specific reasons are written inline at the
// place the condition is set; they are CamelCase and name the cause, not the step.
const (
	// ReasonReady is the reason of a Ready condition that is True.
	ReasonReady = "Ready"
	// ReasonReconcileSucceeded is the reason of a Synced condition that is True.
	ReasonReconcileSucceeded = "ReconcileSucceeded"
	// ReasonDeleting is the fallback reason of Ready while a resource terminates.
	ReasonDeleting = "Deleting"
)
