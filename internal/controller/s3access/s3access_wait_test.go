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
package controller

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	s3v1alpha1 "github.com/bedag/storagegrid-operator/api/v1alpha1"
)

// An S3Access applied together with its bucket and tenant waits for the tenant to be bound,
// instead of failing on credentials that do not exist yet.
func TestS3AccessWaitsForUnboundTenant(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := s3v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	tenant := &s3v1alpha1.S3Tenant{
		ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "default"},
		Status: s3v1alpha1.S3TenantStatus{
			Phase:      s3v1alpha1.PhasePending,
			Conditions: []metav1.Condition{{Type: s3v1alpha1.ConditionTypeBound, Status: metav1.ConditionFalse, Reason: "AccountBindingPending"}},
		},
	}
	bucket := &s3v1alpha1.S3Bucket{
		ObjectMeta: metav1.ObjectMeta{Name: "data", Namespace: "default"},
		Spec:       s3v1alpha1.S3BucketSpec{S3TenantRef: corev1.ObjectReference{Name: "demo"}},
	}
	access := &s3v1alpha1.S3Access{
		ObjectMeta: metav1.ObjectMeta{Name: "app", Namespace: "default", Generation: 1},
		Spec:       s3v1alpha1.S3AccessSpec{S3BucketRef: corev1.LocalObjectReference{Name: "data"}},
	}

	r := &S3AccessReconciler{
		Client:   fake.NewClientBuilder().WithScheme(scheme).WithObjects(tenant, bucket, access.DeepCopy()).Build(),
		Scheme:   scheme,
		Recorder: record.NewFakeRecorder(10),
	}
	rctx := &s3AccessReconcileContext{S3Access: access, S3Bucket: &s3v1alpha1.S3Bucket{}}

	if err := r.doReconcile(context.Background(), rctx); err != nil {
		t.Fatalf("waiting for the tenant must not be an error, got %v", err)
	}
	r.deriveReadiness(context.Background(), rctx)

	tenantReady := meta.FindStatusCondition(access.Status.Conditions, s3v1alpha1.ConditionTypeTenantReady)
	if tenantReady == nil || tenantReady.Status != metav1.ConditionFalse || tenantReady.Reason != "TenantNotBound" {
		t.Errorf("TenantReady = %+v, want False/TenantNotBound", tenantReady)
	}
	if !meta.IsStatusConditionTrue(access.Status.Conditions, s3v1alpha1.ConditionTypeSynced) {
		t.Error("Synced must stay True while waiting")
	}
	if access.Status.Phase != s3v1alpha1.S3AccessPhasePending {
		t.Errorf("phase = %q, want Pending", access.Status.Phase)
	}
	if rctx.RequeueAfter != s3v1alpha1.TenantWaitPollInterval {
		t.Errorf("RequeueAfter = %v, want %v", rctx.RequeueAfter, s3v1alpha1.TenantWaitPollInterval)
	}
	if len(access.Finalizers) != 0 {
		t.Error("an S3Access that never reached its tenant has nothing to clean up, so it must not hold a finalizer")
	}
}
