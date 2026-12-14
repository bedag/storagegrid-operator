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

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// Condition accessors. They let shared helpers (pkg/kube) read and write the conditions of
// any kind, for example to keep LastTransitionTime stable when a status is written.

// GetConditions returns the conditions of the StorageGrid status.
func (in *StorageGrid) GetConditions() []metav1.Condition { return in.Status.Conditions }

// SetConditions replaces the conditions of the StorageGrid status.
func (in *StorageGrid) SetConditions(conditions []metav1.Condition) {
	in.Status.Conditions = conditions
}

// GetConditions returns the conditions of the S3TenantClass status.
func (in *S3TenantClass) GetConditions() []metav1.Condition { return in.Status.Conditions }

// SetConditions replaces the conditions of the S3TenantClass status.
func (in *S3TenantClass) SetConditions(conditions []metav1.Condition) {
	in.Status.Conditions = conditions
}

// GetConditions returns the conditions of the S3TenantAccount status.
func (in *S3TenantAccount) GetConditions() []metav1.Condition { return in.Status.Conditions }

// SetConditions replaces the conditions of the S3TenantAccount status.
func (in *S3TenantAccount) SetConditions(conditions []metav1.Condition) {
	in.Status.Conditions = conditions
}

// GetConditions returns the conditions of the S3Tenant status.
func (in *S3Tenant) GetConditions() []metav1.Condition { return in.Status.Conditions }

// SetConditions replaces the conditions of the S3Tenant status.
func (in *S3Tenant) SetConditions(conditions []metav1.Condition) {
	in.Status.Conditions = conditions
}

// GetConditions returns the conditions of the S3Bucket status.
func (in *S3Bucket) GetConditions() []metav1.Condition { return in.Status.Conditions }

// SetConditions replaces the conditions of the S3Bucket status.
func (in *S3Bucket) SetConditions(conditions []metav1.Condition) {
	in.Status.Conditions = conditions
}

// GetConditions returns the conditions of the S3Access status.
func (in *S3Access) GetConditions() []metav1.Condition { return in.Status.Conditions }

// SetConditions replaces the conditions of the S3Access status.
func (in *S3Access) SetConditions(conditions []metav1.Condition) {
	in.Status.Conditions = conditions
}

// GetConditions returns the conditions of the S3Policy status.
func (in *S3Policy) GetConditions() []metav1.Condition { return in.Status.Conditions }

// SetConditions replaces the conditions of the S3Policy status.
func (in *S3Policy) SetConditions(conditions []metav1.Condition) {
	in.Status.Conditions = conditions
}

// GetConditions returns the conditions of the GlobalS3Policy status.
func (in *GlobalS3Policy) GetConditions() []metav1.Condition { return in.Status.Conditions }

// SetConditions replaces the conditions of the GlobalS3Policy status.
func (in *GlobalS3Policy) SetConditions(conditions []metav1.Condition) {
	in.Status.Conditions = conditions
}
