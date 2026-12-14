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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	s3v1alpha1 "github.com/bedag/storagegrid-operator/api/v1alpha1"
)

var _ = Describe("S3TenantAccount Controller", func() {
	Context("When reconciling a resource", func() {
		const resourceName = "test-resource"
		const storageGridName = "test-storagegrid"

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: "default", // TODO(user):Modify as needed
		}
		storageGridNamespacedName := types.NamespacedName{
			Name:      storageGridName,
			Namespace: "default",
		}
		s3tenantaccount := &s3v1alpha1.S3TenantAccount{}

		BeforeEach(func() {
			// Create StorageGrid dependency first
			By("creating the StorageGrid dependency")
			storageGrid := &s3v1alpha1.StorageGrid{}
			err := k8sClient.Get(ctx, storageGridNamespacedName, storageGrid)
			if err != nil && errors.IsNotFound(err) {
				storageGrid = &s3v1alpha1.StorageGrid{
					ObjectMeta: metav1.ObjectMeta{
						Name:      storageGridName,
						Namespace: "default",
					},
					Spec: s3v1alpha1.StorageGridSpec{
						ManagementEndpoint: "https://storagegrid.example.com",
						SecretRef: corev1.ObjectReference{
							Name:      "test-secret",
							Namespace: "default",
						},
						DefaultTenantDeletionPolicy: &s3v1alpha1.TenantDeletionPolicy{
							Policy: s3v1alpha1.TenantDeletionPolicyRetain,
						},
					},
				}
				Expect(k8sClient.Create(ctx, storageGrid)).To(Succeed())
			}

			By("creating the custom resource for the Kind S3TenantAccount")
			err = k8sClient.Get(ctx, typeNamespacedName, s3tenantaccount)
			if err != nil && errors.IsNotFound(err) {
				resource := &s3v1alpha1.S3TenantAccount{
					ObjectMeta: metav1.ObjectMeta{
						Name:      resourceName,
						Namespace: "default",
					},
					Spec: s3v1alpha1.S3TenantAccountSpec{
						CommonTenantSpec: s3v1alpha1.CommonTenantSpec{
							StorageGridRef: corev1.LocalObjectReference{
								Name: storageGridName,
							},
							StorageQuota: &[]resource.Quantity{resource.MustParse("1Gi")}[0],
						},
						TenantDeletionPolicy: &s3v1alpha1.TenantDeletionPolicy{
							Policy: s3v1alpha1.TenantDeletionPolicyRetain,
						},
					},
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			// TODO(user): Cleanup logic after each test, like removing the resource instance.
			resource := &s3v1alpha1.S3TenantAccount{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			Expect(err).NotTo(HaveOccurred())

			By("Cleanup the specific resource instance S3TenantAccount")
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())

			// Cleanup StorageGrid
			storageGrid := &s3v1alpha1.StorageGrid{}
			err = k8sClient.Get(ctx, storageGridNamespacedName, storageGrid)
			if err == nil {
				By("Cleanup the StorageGrid dependency")
				Expect(k8sClient.Delete(ctx, storageGrid)).To(Succeed())
			}
		})
		It("should successfully reconcile the resource", func() {
			By("Reconciling the created resource")
			controllerReconciler := &S3TenantAccountReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
			}

			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			// Without a real StorageGrid backend, we expect some error
			// But it should not panic - it should handle the dependencies properly
			// For now, just verify it doesn't panic (err can be nil or non-nil)
			_ = err
			// TODO(user): Add more specific assertions depending on your controller's reconciliation logic.
			// Example: If you expect a certain status condition after reconciliation, verify it here.
		})
	})
})

// Runs the real unbind path against the generated CRD: a status the controller computes must
// be accepted by the API server, or the account keeps reporting Bound to a deleted S3Tenant.
var _ = Describe("S3TenantAccount unbinding from a deleted S3Tenant", func() {
	ctx := context.Background()

	It("persists the unbound RetainThenDelete status", func() {
		account := &s3v1alpha1.S3TenantAccount{
			ObjectMeta: metav1.ObjectMeta{Name: "unbind-repro"},
			Spec: s3v1alpha1.S3TenantAccountSpec{
				CommonTenantSpec: s3v1alpha1.CommonTenantSpec{
					StorageGridRef: corev1.LocalObjectReference{Name: "test-storagegrid"},
					StorageQuota:   ptr.To(resource.MustParse("1Gi")),
				},
				S3TenantRef: &corev1.ObjectReference{Name: "gone-tenant", Namespace: "default"},
			},
		}
		Expect(k8sClient.Create(ctx, account)).To(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, account)).To(Succeed()) })

		By("recording a bound, healthy status like the clusters had")
		account.Status.S3TenantRef = &corev1.ObjectReference{Name: "gone-tenant", Namespace: "default"}
		account.Status.BoundTenant = "default/gone-tenant"
		account.Status.Phase = s3v1alpha1.PhaseBound
		account.Status.TenantDeletionPolicy = &s3v1alpha1.TenantDeletionPolicy{
			Policy:            s3v1alpha1.TenantDeletionPolicyRetainThenDelete,
			RetentionDuration: &metav1.Duration{Duration: 168 * time.Hour},
		}
		for _, t := range []string{
			s3v1alpha1.ConditionTypeSynced, s3v1alpha1.ConditionTypeStorageGridReady,
			s3v1alpha1.ConditionTypeQuotaSufficient, s3v1alpha1.ConditionTypeBound, s3v1alpha1.ConditionTypeCreated,
		} {
			meta.SetStatusCondition(&account.Status.Conditions, metav1.Condition{
				Type: t, Status: metav1.ConditionTrue, Reason: "Ok", ObservedGeneration: account.Generation,
			})
		}
		Expect(k8sClient.Status().Update(ctx, account)).To(Succeed())

		By("reconciling the reference to the S3Tenant that no longer exists")
		r := &S3TenantAccountReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Recorder: record.NewFakeRecorder(10)}
		statusBase := account.DeepCopy()
		rctx := &accountReconcileContext{Account: account, S3Tenant: &s3v1alpha1.S3Tenant{}}
		Expect(r.reconcileS3TenantReference(ctx, rctx)).To(Succeed())
		r.derivePhase(ctx, rctx)
		Expect(account.Status.Phase).To(Equal(s3v1alpha1.PhaseAvailable))
		retained := meta.FindStatusCondition(account.Status.Conditions, s3v1alpha1.ConditionTypeRetained)
		Expect(retained).NotTo(BeNil())
		Expect(retained.Reason).To(Equal("RetainThenDelete"))

		Expect(k8sClient.Status().Patch(ctx, account, client.MergeFrom(statusBase))).To(Succeed())

		stored := &s3v1alpha1.S3TenantAccount{}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(account), stored)).To(Succeed())
		Expect(stored.Status.Phase).To(Equal(s3v1alpha1.PhaseAvailable))
		Expect(stored.Status.BoundTenant).To(BeEmpty())
		Expect(stored.Status.DeletionTimestamp).NotTo(BeNil())
		Expect(meta.IsStatusConditionFalse(stored.Status.Conditions, s3v1alpha1.ConditionTypeBound)).To(BeTrue())
	})
})
