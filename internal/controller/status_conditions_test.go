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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	s3v1alpha1 "github.com/bedag/storagegrid-operator/api/v1alpha1"
	"github.com/bedag/storagegrid-operator/pkg/kube"
)

func statusAccountReconciler() *S3TenantAccountReconciler {
	return &S3TenantAccountReconciler{
		Client:   fake.NewClientBuilder().WithScheme(scheme.Scheme).Build(),
		Scheme:   scheme.Scheme,
		Recorder: record.NewFakeRecorder(50),
	}
}

func statusBucketReconciler() *S3BucketReconciler {
	return &S3BucketReconciler{
		Client:   fake.NewClientBuilder().WithScheme(scheme.Scheme).Build(),
		Scheme:   scheme.Scheme,
		Recorder: record.NewFakeRecorder(50),
	}
}

func condition(t string, status metav1.ConditionStatus, reason, message string, generation int64) metav1.Condition {
	return metav1.Condition{Type: t, Status: status, Reason: reason, Message: message, ObservedGeneration: generation}
}

var _ = Describe("S3Tenant status", func() {
	ctx := context.Background()

	liveTenant := func(conds ...metav1.Condition) *s3v1alpha1.S3Tenant {
		return &s3v1alpha1.S3Tenant{
			ObjectMeta: metav1.ObjectMeta{Name: "t", Namespace: "default", Generation: 2},
			Status:     s3v1alpha1.S3TenantStatus{Conditions: conds},
		}
	}

	It("is Ready once it is Synced and Bound", func() {
		tenant := liveTenant(
			condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionTrue, s3v1alpha1.ReasonReconcileSucceeded, "", 2),
			condition(s3v1alpha1.ConditionTypeBound, metav1.ConditionTrue, "AccountBound", "Bound to S3TenantAccount a", 2),
		)
		newTenantReconciler(tenant).deriveReadiness(ctx, tenant)

		ready := meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeReady)
		Expect(ready.Status).To(Equal(metav1.ConditionTrue))
		Expect(ready.Reason).To(Equal(s3v1alpha1.ReasonAvailable))
		Expect(tenant.Status.Phase).To(Equal(s3v1alpha1.PhaseBound))
	})

	It("surfaces the reason and message of the condition that blocks readiness", func() {
		tenant := liveTenant(
			condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionTrue, s3v1alpha1.ReasonReconcileSucceeded, "", 2),
			condition(s3v1alpha1.ConditionTypeBound, metav1.ConditionFalse, "AccountNotReady", "S3TenantAccount a is not bound yet (phase Failed)", 2),
		)
		newTenantReconciler(tenant).deriveReadiness(ctx, tenant)

		ready := meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeReady)
		Expect(ready.Status).To(Equal(metav1.ConditionFalse))
		Expect(ready.Reason).To(Equal("AccountNotReady"))
		Expect(ready.Message).To(Equal("Bound: S3TenantAccount a is not bound yet (phase Failed)"))
	})

	It("reports Unknown, not False, while a condition was reported for an older generation", func() {
		tenant := liveTenant(
			condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionTrue, s3v1alpha1.ReasonReconcileSucceeded, "", 1),
			condition(s3v1alpha1.ConditionTypeBound, metav1.ConditionTrue, "AccountBound", "", 2),
		)
		newTenantReconciler(tenant).deriveReadiness(ctx, tenant)

		ready := meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeReady)
		Expect(ready.Status).To(Equal(metav1.ConditionUnknown))
		Expect(ready.Reason).To(Equal("Reconciling"))
	})

	Context("upgrades and hand-offs (AccountNotReady is emitted only on entry)", func() {
		failedAccount := &s3v1alpha1.S3TenantAccount{
			ObjectMeta: metav1.ObjectMeta{Name: "acct"},
			Status:     s3v1alpha1.S3TenantAccountStatus{Phase: s3v1alpha1.PhaseFailed},
		}

		It("carries a legacy AccountReady over to Bound, so the first reconcile after an upgrade stays quiet", func() {
			tenant := liveTenant(
				condition(s3v1alpha1.LegacyConditionTypeAccountReady, metav1.ConditionFalse, "AccountNotReady", "S3TenantAccount acct is in phase Failed", 1),
				condition(s3v1alpha1.LegacyConditionTypeReconcileSucceeded, metav1.ConditionTrue, "ReconcileSucceeded", "", 1),
				condition(s3v1alpha1.LegacyConditionTypePending, metav1.ConditionTrue, "TenantAccountNotPhaseBound", "", 1),
			)
			kube.MigrateConditions(&tenant.Status.Conditions, tenantConditionRenames, s3v1alpha1.LegacyConditionTypes...)

			Expect(meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.LegacyConditionTypeAccountReady)).To(BeNil())
			Expect(meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.LegacyConditionTypePending)).To(BeNil())
			Expect(meta.IsStatusConditionTrue(tenant.Status.Conditions, s3v1alpha1.ConditionTypeSynced)).To(BeTrue())

			r := newTenantReconciler(tenant)
			recorder := r.Recorder.(*record.FakeRecorder)
			rctx := &tenantReconcileContext{S3Tenant: tenant, Account: failedAccount}
			rctx.previousBound = meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeBound).DeepCopy()

			r.reconcileTenantAccountStatus(ctx, rctx)
			Expect(recorder.Events).To(BeEmpty(), "the old controller had already reported this account as not ready")
		})

		It("keeps a False Bound reason through a spec hand-off", func() {
			tenant := liveTenant()
			r := newTenantReconciler(tenant)
			recorder := r.Recorder.(*record.FakeRecorder)
			rctx := &tenantReconcileContext{S3Tenant: tenant, Account: failedAccount}

			// The account is not ready and the tenant has said so.
			r.reconcileTenantAccountStatus(ctx, rctx)
			Expect(recorder.Events).To(HaveLen(1))
			<-recorder.Events

			// The user edits the spec: the hand-off loop keeps the reason ...
			rctx.previousBound = meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeBound).DeepCopy()
			r.reportBindingPending(rctx, "ConfigurationPending", "Waiting for S3TenantAccount acct to pick up the updated spec")
			bound := meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeBound)
			Expect(bound.Status).To(Equal(metav1.ConditionFalse))
			Expect(bound.Reason).To(Equal("AccountNotReady"))

			// ... so the next loop does not report the same account again.
			rctx.previousBound = bound.DeepCopy()
			r.reconcileTenantAccountStatus(ctx, rctx)
			Expect(recorder.Events).To(BeEmpty())
		})

		It("reports the hand-off when the tenant was bound", func() {
			tenant := liveTenant(condition(s3v1alpha1.ConditionTypeBound, metav1.ConditionTrue, "AccountBound", "", 2))
			r := newTenantReconciler(tenant)
			rctx := &tenantReconcileContext{S3Tenant: tenant, Account: failedAccount}
			rctx.previousBound = meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeBound).DeepCopy()

			r.reportBindingPending(rctx, "ConfigurationPending", "Waiting for S3TenantAccount acct to pick up the updated spec")

			bound := meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeBound)
			Expect(bound.Status).To(Equal(metav1.ConditionFalse))
			Expect(bound.Reason).To(Equal("ConfigurationPending"))
		})
	})

	Context("ConfigurationSynced", func() {
		boundAccount := func(generation, observed int64) *s3v1alpha1.S3TenantAccount {
			return &s3v1alpha1.S3TenantAccount{
				ObjectMeta: metav1.ObjectMeta{Name: "acct", Generation: generation},
				Status:     s3v1alpha1.S3TenantAccountStatus{Phase: s3v1alpha1.PhaseBound, ObservedGeneration: observed},
			}
		}
		configurationSynced := func(account *s3v1alpha1.S3TenantAccount, specHandedOver bool) *metav1.Condition {
			tenant := liveTenant()
			newTenantReconciler(tenant).reportConfigurationSynced(&tenantReconcileContext{S3Tenant: tenant, Account: account}, specHandedOver)
			return meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeConfigurationSynced)
		}

		It("is True once the bound account has reconciled its current generation", func() {
			c := configurationSynced(boundAccount(3, 3), true)
			Expect(c.Status).To(Equal(metav1.ConditionTrue))
			Expect(c.Reason).To(Equal("ConfigurationApplied"))
		})

		It("is False while the account has not reconciled the updated spec yet", func() {
			c := configurationSynced(boundAccount(4, 3), true)
			Expect(c.Status).To(Equal(metav1.ConditionFalse))
			Expect(c.Reason).To(Equal("ConfigurationPending"))
		})

		It("is False while the spec has not been handed to the account", func() {
			c := configurationSynced(boundAccount(3, 3), false)
			Expect(c.Status).To(Equal(metav1.ConditionFalse))
			Expect(c.Message).To(ContainSubstring("pick up"))
		})

		It("is Unknown while the account is not bound", func() {
			account := boundAccount(3, 3)
			account.Status.Phase = s3v1alpha1.PhaseFailed
			c := configurationSynced(account, true)
			Expect(c.Status).To(Equal(metav1.ConditionUnknown))
			Expect(c.Reason).To(Equal("AccountNotReady"))
		})
	})

	It("mirrors only the user-facing account status and reports the binding", func() {
		limit := resource.MustParse("1Gi")
		tenant := liveTenant()
		account := &s3v1alpha1.S3TenantAccount{
			ObjectMeta: metav1.ObjectMeta{Name: "acct"},
			Status: s3v1alpha1.S3TenantAccountStatus{
				Phase:                s3v1alpha1.PhaseBound,
				S3AdminAccessKeyId:   "AKIA-ADMIN",
				TenantDeletionPolicy: &s3v1alpha1.TenantDeletionPolicy{Policy: s3v1alpha1.TenantDeletionPolicyRetain},
				CommonTenantStatus: s3v1alpha1.CommonTenantStatus{
					TenantID: "7173",
					Quota:    s3v1alpha1.QuotaStatus{Limit: &limit},
				},
			},
		}
		r := newTenantReconciler(tenant)
		rctx := &tenantReconcileContext{S3Tenant: tenant, Account: account}

		r.reconcileTenantAccountStatus(ctx, rctx)

		Expect(tenant.Status.TenantID).To(Equal("7173"))
		Expect(tenant.Status.Quota.Limit.String()).To(Equal("1Gi"))
		Expect(tenant.Status.Phase).To(BeEmpty(), "the account phase must not leak into the tenant")
		bound := meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeBound)
		Expect(bound.Status).To(Equal(metav1.ConditionTrue))
		Expect(bound.Reason).To(Equal("AccountBound"))
	})

	It("emits AccountNotReady only when entering that state", func() {
		tenant := liveTenant()
		account := &s3v1alpha1.S3TenantAccount{
			ObjectMeta: metav1.ObjectMeta{Name: "acct"},
			Status:     s3v1alpha1.S3TenantAccountStatus{Phase: s3v1alpha1.PhaseFailed},
		}
		r := newTenantReconciler(tenant)
		recorder := r.Recorder.(*record.FakeRecorder)

		rctx := &tenantReconcileContext{S3Tenant: tenant, Account: account}
		r.reconcileTenantAccountStatus(ctx, rctx)
		Expect(recorder.Events).To(HaveLen(1))
		<-recorder.Events

		rctx.previousBound = meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeBound).DeepCopy()
		r.reconcileTenantAccountStatus(ctx, rctx)
		Expect(recorder.Events).To(BeEmpty())
	})
})

var _ = Describe("S3TenantAccount status", func() {
	ctx := context.Background()

	It("names the failing dependency in Ready", func() {
		account := &s3v1alpha1.S3TenantAccount{
			ObjectMeta: metav1.ObjectMeta{Name: "acct", Generation: 1},
			Status: s3v1alpha1.S3TenantAccountStatus{Conditions: []metav1.Condition{
				condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionFalse, "StorageGridNotReady", "Waiting for StorageGrid sg", 1),
				condition(s3v1alpha1.ConditionTypeStorageGridReady, metav1.ConditionFalse, "StorageGridNotReady", "StorageGrid sg is not ready", 1),
				condition(s3v1alpha1.ConditionTypeQuotaSufficient, metav1.ConditionTrue, "QuotaSufficient", "", 1),
			}},
		}
		rctx := &accountReconcileContext{Account: account}
		statusAccountReconciler().derivePhase(ctx, rctx)

		Expect(account.Status.Phase).To(Equal(s3v1alpha1.PhaseFailed))
		ready := meta.FindStatusCondition(account.Status.Conditions, s3v1alpha1.ConditionTypeReady)
		Expect(ready.Status).To(Equal(metav1.ConditionFalse))
		Expect(ready.Reason).To(Equal("StorageGridNotReady"))
		Expect(ready.Message).To(ContainSubstring("StorageGridReady: StorageGrid sg is not ready"))
	})

	It("is Ready and available for claiming when unbound", func() {
		account := &s3v1alpha1.S3TenantAccount{
			ObjectMeta: metav1.ObjectMeta{Name: "acct", Generation: 1},
			Status: s3v1alpha1.S3TenantAccountStatus{Conditions: []metav1.Condition{
				condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionTrue, s3v1alpha1.ReasonReconcileSucceeded, "", 1),
				condition(s3v1alpha1.ConditionTypeStorageGridReady, metav1.ConditionTrue, "StorageGridReady", "", 1),
				condition(s3v1alpha1.ConditionTypeQuotaSufficient, metav1.ConditionTrue, "QuotaSufficient", "", 1),
				condition(s3v1alpha1.ConditionTypeBound, metav1.ConditionFalse, "Unbound", "", 1),
			}},
		}
		rctx := &accountReconcileContext{Account: account}
		statusAccountReconciler().derivePhase(ctx, rctx)

		Expect(account.Status.Phase).To(Equal(s3v1alpha1.PhaseReady))
		ready := meta.FindStatusCondition(account.Status.Conditions, s3v1alpha1.ConditionTypeReady)
		Expect(ready.Status).To(Equal(metav1.ConditionTrue))
		Expect(ready.Reason).To(Equal(s3v1alpha1.ReasonAvailable))
	})
})

var _ = Describe("S3Bucket status", func() {
	ctx := context.Background()

	bucket := func(conds ...metav1.Condition) *s3v1alpha1.S3Bucket {
		return &s3v1alpha1.S3Bucket{
			ObjectMeta: metav1.ObjectMeta{Name: "b", Namespace: "default", Generation: 3},
			Spec:       s3v1alpha1.S3BucketSpec{S3TenantRef: corev1.ObjectReference{Name: "t"}},
			Status:     s3v1alpha1.S3BucketStatus{Conditions: conds},
		}
	}

	It("accepts a Created condition from an older generation", func() {
		b := bucket(
			condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionTrue, s3v1alpha1.ReasonReconcileSucceeded, "", 3),
			condition(s3v1alpha1.ConditionTypeTenantReady, metav1.ConditionTrue, "TenantReady", "", 3),
			condition(s3v1alpha1.ConditionTypeCreated, metav1.ConditionTrue, "BucketCreated", "", 1),
		)
		rctx := &bucketReconcileContext{Bucket: b}
		statusBucketReconciler().deriveReadiness(ctx, rctx)

		Expect(b.Status.Phase).To(Equal(s3v1alpha1.BucketPhaseReady))
		Expect(meta.IsStatusConditionTrue(b.Status.Conditions, s3v1alpha1.ConditionTypeReady)).To(BeTrue())
	})

	It("keeps a waiting bucket Pending across an upgrade by carrying legacy conditions over", func() {
		// Status as the previous version left it: the finalizer loop succeeded, the bucket is
		// not created yet (for example because spec.region is invalid).
		b := bucket(
			condition(s3v1alpha1.LegacyConditionTypeReconcileSucceeded, metav1.ConditionTrue, "ReconcileSucceeded", "", 3),
			condition(s3v1alpha1.LegacyConditionTypeBackingResourceReady, metav1.ConditionTrue, "TenantReady", "", 3),
		)
		kube.MigrateConditions(&b.Status.Conditions, bucketConditionRenames, s3v1alpha1.LegacyConditionTypes...)

		statusBucketReconciler().deriveReadiness(ctx, &bucketReconcileContext{Bucket: b})
		Expect(b.Status.Phase).To(Equal(s3v1alpha1.BucketPhasePending), "dropping ReconcileSucceeded would make this Failed")
	})

	It("resets a Created reason that older versions overwrote with a policy reason", func() {
		b := bucket(condition(s3v1alpha1.ConditionTypeCreated, metav1.ConditionTrue, "BucketPoliciesApplied", "Structured bucket policy applied successfully", 1))

		normalizeLegacyCreatedReason(b.Status.Conditions)

		created := meta.FindStatusCondition(b.Status.Conditions, s3v1alpha1.ConditionTypeCreated)
		Expect(created.Status).To(Equal(metav1.ConditionTrue))
		Expect(created.Reason).To(Equal("BucketCreated"))
	})

	It("is Failed when the reconcile failed and Pending while waiting for the tenant", func() {
		failed := bucket(
			condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionFalse, "CreateFailed", "boom", 3),
		)
		statusBucketReconciler().deriveReadiness(ctx, &bucketReconcileContext{Bucket: failed})
		Expect(failed.Status.Phase).To(Equal(s3v1alpha1.BucketPhaseFailed))
		Expect(meta.FindStatusCondition(failed.Status.Conditions, s3v1alpha1.ConditionTypeReady).Reason).To(Equal("CreateFailed"))

		waiting := bucket(
			condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionTrue, s3v1alpha1.ReasonReconcileSucceeded, "", 3),
			condition(s3v1alpha1.ConditionTypeTenantReady, metav1.ConditionFalse, "TenantNotReady", "tenant t is not ready", 3),
		)
		statusBucketReconciler().deriveReadiness(ctx, &bucketReconcileContext{Bucket: waiting})
		Expect(waiting.Status.Phase).To(Equal(s3v1alpha1.BucketPhasePending))
		Expect(meta.FindStatusCondition(waiting.Status.Conditions, s3v1alpha1.ConditionTypeReady).Reason).To(Equal("TenantNotReady"))
	})
})
