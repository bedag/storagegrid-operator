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
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/event"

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

	// account returns an S3TenantAccount in the given phase. A bound account has
	// provisioned its credentials, so it carries the S3 admin key ID.
	account := func(phase s3v1alpha1.Phase, bound bool, ready ...metav1.Condition) *s3v1alpha1.S3TenantAccount {
		a := &s3v1alpha1.S3TenantAccount{
			ObjectMeta: metav1.ObjectMeta{Name: "acct", Generation: 1},
			Status:     s3v1alpha1.S3TenantAccountStatus{Phase: phase, ObservedGeneration: 1, Conditions: ready},
		}
		if bound {
			a.Status.S3AdminAccessKeyId = "AKIA-ADMIN"
			a.Status.Conditions = append(a.Status.Conditions, condition(s3v1alpha1.ConditionTypeBound, metav1.ConditionTrue, "S3TenantBound", "", 1))
		}
		return a
	}
	accountReady := condition(s3v1alpha1.ConditionTypeReady, metav1.ConditionTrue, s3v1alpha1.ReasonReady, "", 1)
	gridDown := condition(s3v1alpha1.ConditionTypeReady, metav1.ConditionFalse, "StorageGridNotReady", "StorageGrid sg is not ready", 1)
	overQuota := condition(s3v1alpha1.ConditionTypeReady, metav1.ConditionFalse, "QuotaExceeded", "Quota exceeded: 2Gi of 1Gi used", 1)

	It("is Ready once it is Synced, Bound and its account is ready", func() {
		tenant := liveTenant(
			condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionTrue, s3v1alpha1.ReasonReconcileSucceeded, "", 2),
			condition(s3v1alpha1.ConditionTypeBound, metav1.ConditionTrue, "AccountBound", "Bound to S3TenantAccount a", 2),
			condition(s3v1alpha1.ConditionTypeAccountReady, metav1.ConditionTrue, "AccountReady", "", 2),
		)
		newTenantReconciler(tenant).deriveReadiness(ctx, tenant)

		ready := meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeReady)
		Expect(ready.Status).To(Equal(metav1.ConditionTrue))
		Expect(ready.Reason).To(Equal(s3v1alpha1.ReasonReady))
		Expect(tenant.Status.Phase).To(Equal(s3v1alpha1.PhaseBound))
	})

	It("is Pending, and says why, while it is not bound", func() {
		tenant := liveTenant(
			condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionTrue, "WaitingForAccount", "", 2),
			condition(s3v1alpha1.ConditionTypeBound, metav1.ConditionFalse, "WaitingForAccount", "Waiting for S3TenantAccount a to be provisioned", 2),
			condition(s3v1alpha1.ConditionTypeAccountReady, metav1.ConditionUnknown, "WaitingForAccount", "", 2),
		)
		newTenantReconciler(tenant).deriveReadiness(ctx, tenant)

		ready := meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeReady)
		Expect(ready.Status).To(Equal(metav1.ConditionFalse))
		Expect(ready.Reason).To(Equal("WaitingForAccount"))
		Expect(ready.Message).To(Equal("Waiting for S3TenantAccount a to be provisioned"))
		Expect(tenant.Status.Phase).To(Equal(s3v1alpha1.PhasePending))
	})

	It("reports Unknown, not False, while a condition was reported for an older generation", func() {
		tenant := liveTenant(
			condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionTrue, s3v1alpha1.ReasonReconcileSucceeded, "", 1),
			condition(s3v1alpha1.ConditionTypeBound, metav1.ConditionTrue, "AccountBound", "", 2),
			condition(s3v1alpha1.ConditionTypeAccountReady, metav1.ConditionTrue, "AccountReady", "", 2),
		)
		newTenantReconciler(tenant).deriveReadiness(ctx, tenant)

		ready := meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeReady)
		Expect(ready.Status).To(Equal(metav1.ConditionUnknown))
		Expect(ready.Reason).To(Equal("Reconciling"))
	})

	Context("binding vs. account readiness", func() {
		report := func(tenant *s3v1alpha1.S3Tenant, a *s3v1alpha1.S3TenantAccount) (*record.FakeRecorder, *metav1.Condition, *metav1.Condition) {
			r := newTenantReconciler(tenant)
			rctx := &tenantReconcileContext{S3Tenant: tenant, Account: a}
			if previous := meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeAccountReady); previous != nil {
				rctx.previousAccountReady = previous.DeepCopy()
			}
			r.reconcileTenantAccountStatus(ctx, rctx)
			return r.Recorder.(*record.FakeRecorder),
				meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeBound),
				meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeAccountReady)
		}

		It("is not bound, and does not warn, while the account is still being provisioned", func() {
			// The account binds before it provisions: Bound=True, but no credentials yet.
			provisioning := account(s3v1alpha1.PhasePending, false,
				condition(s3v1alpha1.ConditionTypeBound, metav1.ConditionTrue, "S3TenantBound", "", 1))
			recorder, bound, accountReadyCond := report(liveTenant(), provisioning)

			Expect(bound.Status).To(Equal(metav1.ConditionFalse))
			Expect(bound.Reason).To(Equal("WaitingForAccount"))
			Expect(accountReadyCond.Status).To(Equal(metav1.ConditionUnknown))
			Expect(recorder.Events).To(BeEmpty())
		})

		It("stays bound when its account is not ready, and names the cause without the account's message", func() {
			recorder, bound, accountReadyCond := report(liveTenant(), account(s3v1alpha1.PhaseBound, true, gridDown))

			Expect(bound.Status).To(Equal(metav1.ConditionTrue))
			Expect(accountReadyCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(accountReadyCond.Reason).To(Equal("StorageGridNotReady"))
			Expect(accountReadyCond.Message).To(Equal("S3TenantAccount acct is not ready"))
			Expect(recorder.Events).To(HaveLen(1))
		})

		It("tells the user how to resolve an exceeded quota", func() {
			_, bound, accountReadyCond := report(liveTenant(), account(s3v1alpha1.PhaseBound, true, overQuota))

			Expect(bound.Status).To(Equal(metav1.ConditionTrue))
			Expect(accountReadyCond.Reason).To(Equal("QuotaExceeded"))
			Expect(accountReadyCond.Message).To(ContainSubstring("spec.storageQuota"))
		})

		It("emits AccountNotReady only when entering that state, an upgrade included", func() {
			// An older operator already reported this account as not ready.
			tenant := liveTenant(
				condition(s3v1alpha1.ConditionTypeAccountReady, metav1.ConditionFalse, "AccountNotReady", "S3TenantAccount acct is in phase Failed", 1),
				condition(s3v1alpha1.LegacyConditionTypeReconcileSucceeded, metav1.ConditionTrue, "ReconcileSucceeded", "", 1),
				condition(s3v1alpha1.LegacyConditionTypePending, metav1.ConditionTrue, "TenantAccountNotPhaseBound", "", 1),
			)
			kube.MigrateConditions(&tenant.Status.Conditions, tenantConditionRenames, s3v1alpha1.LegacyConditionTypes...)
			Expect(meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeAccountReady)).NotTo(BeNil(), "AccountReady keeps its name")
			Expect(meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.LegacyConditionTypePending)).To(BeNil())
			Expect(meta.IsStatusConditionTrue(tenant.Status.Conditions, s3v1alpha1.ConditionTypeSynced)).To(BeTrue())

			recorder, _, _ := report(tenant, account(s3v1alpha1.PhaseBound, true, gridDown))
			Expect(recorder.Events).To(BeEmpty())
		})
	})

	It("keeps Bound and Ready through a spec hand-off and reports the change on ConfigurationSynced", func() {
		oldQuota, newQuota := resource.MustParse("1Gi"), resource.MustParse("2Gi")
		tenant := &s3v1alpha1.S3Tenant{
			ObjectMeta: metav1.ObjectMeta{Name: "t", Namespace: "default", UID: "u1", Generation: 3},
			Spec:       s3v1alpha1.S3TenantSpec{CommonTenantSpec: s3v1alpha1.CommonTenantSpec{StorageQuota: &newQuota}},
		}
		a := account(s3v1alpha1.PhaseBound, true, accountReady)
		a.Name = "s3tenant-u1"
		a.Spec.CommonTenantSpec = s3v1alpha1.CommonTenantSpec{StorageQuota: &oldQuota}
		r := newTenantReconciler(tenant, a)
		rctx := &tenantReconcileContext{S3Tenant: tenant, Account: &s3v1alpha1.S3TenantAccount{}}

		Expect(r.doReconcile(ctx, rctx)).To(Succeed())
		Expect(rctx.DoRequeue).To(BeTrue(), "the spec was handed to the account")
		r.deriveReadiness(ctx, tenant)

		Expect(meta.IsStatusConditionTrue(tenant.Status.Conditions, s3v1alpha1.ConditionTypeBound)).To(BeTrue())
		Expect(meta.IsStatusConditionTrue(tenant.Status.Conditions, s3v1alpha1.ConditionTypeReady)).To(BeTrue())
		configurationSynced := meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeConfigurationSynced)
		Expect(configurationSynced.Status).To(Equal(metav1.ConditionFalse))
		Expect(configurationSynced.Reason).To(Equal("WaitingForAccount"))
		Expect(tenant.Status.Phase).To(Equal(s3v1alpha1.PhaseBound))
	})

	Context("ConfigurationSynced", func() {
		boundAccount := func(generation, observed int64) *s3v1alpha1.S3TenantAccount {
			a := account(s3v1alpha1.PhaseBound, true, accountReady)
			a.Generation, a.Status.ObservedGeneration = generation, observed
			return a
		}
		configurationSynced := func(a *s3v1alpha1.S3TenantAccount, specHandedOver bool) *metav1.Condition {
			tenant := liveTenant()
			newTenantReconciler(tenant).reportConfigurationSynced(&tenantReconcileContext{S3Tenant: tenant, Account: a}, specHandedOver)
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
			Expect(c.Reason).To(Equal("WaitingForAccount"))
		})

		It("is False while the spec has not been handed to the account", func() {
			c := configurationSynced(boundAccount(3, 3), false)
			Expect(c.Status).To(Equal(metav1.ConditionFalse))
			Expect(c.Message).To(Equal("Waiting for S3TenantAccount acct to apply the spec"))
		})

		It("is Unknown while the account is not bound", func() {
			c := configurationSynced(account(s3v1alpha1.PhasePending, false), true)
			Expect(c.Status).To(Equal(metav1.ConditionUnknown))
			Expect(c.Reason).To(Equal("WaitingForAccount"))
		})

		It("is Unknown while the bound account is not ready", func() {
			// The phase only tracks the binding: a bound account can be not ready.
			c := configurationSynced(account(s3v1alpha1.PhaseBound, true, gridDown), true)
			Expect(c.Status).To(Equal(metav1.ConditionUnknown))
			Expect(c.Reason).To(Equal("AccountNotReady"))
		})
	})

	It("mirrors only the user-facing account status and reports the binding", func() {
		limit := resource.MustParse("1Gi")
		tenant := liveTenant()
		a := account(s3v1alpha1.PhaseBound, true, accountReady)
		a.Status.TenantDeletionPolicy = &s3v1alpha1.TenantDeletionPolicy{Policy: s3v1alpha1.TenantDeletionPolicyRetain}
		a.Status.CommonTenantStatus = s3v1alpha1.CommonTenantStatus{
			TenantID: "7173",
			Quota:    s3v1alpha1.QuotaStatus{Limit: &limit},
		}
		r := newTenantReconciler(tenant)
		rctx := &tenantReconcileContext{S3Tenant: tenant, Account: a}

		r.reconcileTenantAccountStatus(ctx, rctx)

		Expect(tenant.Status.TenantID).To(Equal("7173"))
		Expect(tenant.Status.Quota.Limit.String()).To(Equal("1Gi"))
		Expect(tenant.Status.Phase).To(BeEmpty(), "the account phase must not leak into the tenant")
		bound := meta.FindStatusCondition(tenant.Status.Conditions, s3v1alpha1.ConditionTypeBound)
		Expect(bound.Status).To(Equal(metav1.ConditionTrue))
		Expect(bound.Reason).To(Equal("AccountBound"))
		Expect(meta.IsStatusConditionTrue(tenant.Status.Conditions, s3v1alpha1.ConditionTypeAccountReady)).To(BeTrue())
	})
})

var _ = Describe("S3TenantAccount status", func() {
	ctx := context.Background()

	It("stays Bound and names the failing dependency in Ready", func() {
		account := &s3v1alpha1.S3TenantAccount{
			ObjectMeta: metav1.ObjectMeta{Name: "acct", Generation: 1},
			Status: s3v1alpha1.S3TenantAccountStatus{Conditions: []metav1.Condition{
				condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionFalse, "StorageGridNotReady", "StorageGrid sg is not ready", 1),
				condition(s3v1alpha1.ConditionTypeStorageGridReady, metav1.ConditionFalse, "StorageGridNotReady", "StorageGrid sg is not ready", 1),
				condition(s3v1alpha1.ConditionTypeQuotaSufficient, metav1.ConditionTrue, "QuotaSufficient", "", 1),
				condition(s3v1alpha1.ConditionTypeCreated, metav1.ConditionTrue, "TenantCreated", "", 1),
				condition(s3v1alpha1.ConditionTypeBound, metav1.ConditionTrue, "S3TenantBound", "", 1),
			}},
		}
		rctx := &accountReconcileContext{Account: account}
		statusAccountReconciler().derivePhase(ctx, rctx)

		Expect(account.Status.Phase).To(Equal(s3v1alpha1.PhaseBound), "the phase tracks the binding, not health")
		ready := meta.FindStatusCondition(account.Status.Conditions, s3v1alpha1.ConditionTypeReady)
		Expect(ready.Status).To(Equal(metav1.ConditionFalse))
		Expect(ready.Reason).To(Equal("StorageGridNotReady"))
		Expect(ready.Message).To(Equal("StorageGrid sg is not ready"))
	})

	It("is Available to claim when unbound", func() {
		account := &s3v1alpha1.S3TenantAccount{
			ObjectMeta: metav1.ObjectMeta{Name: "acct", Generation: 1},
			Status: s3v1alpha1.S3TenantAccountStatus{Conditions: []metav1.Condition{
				condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionTrue, s3v1alpha1.ReasonReconcileSucceeded, "", 1),
				condition(s3v1alpha1.ConditionTypeStorageGridReady, metav1.ConditionTrue, "StorageGridReady", "", 1),
				condition(s3v1alpha1.ConditionTypeQuotaSufficient, metav1.ConditionTrue, "QuotaSufficient", "", 1),
				condition(s3v1alpha1.ConditionTypeCreated, metav1.ConditionTrue, "TenantCreated", "", 1),
				condition(s3v1alpha1.ConditionTypeBound, metav1.ConditionFalse, "Unbound", "", 1),
			}},
		}
		rctx := &accountReconcileContext{Account: account}
		statusAccountReconciler().derivePhase(ctx, rctx)

		Expect(account.Status.Phase).To(Equal(s3v1alpha1.PhaseAvailable))
		ready := meta.FindStatusCondition(account.Status.Conditions, s3v1alpha1.ConditionTypeReady)
		Expect(ready.Status).To(Equal(metav1.ConditionTrue))
		Expect(ready.Reason).To(Equal(s3v1alpha1.ReasonReady))
		Expect(ready.Message).To(Equal("Available to claim"))
	})

	It("is Pending until the backend tenant exists", func() {
		account := &s3v1alpha1.S3TenantAccount{
			ObjectMeta: metav1.ObjectMeta{Name: "acct", Generation: 1},
			Status: s3v1alpha1.S3TenantAccountStatus{Conditions: []metav1.Condition{
				condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionFalse, "CreateFailed", "Failed to create tenant: boom", 1),
				condition(s3v1alpha1.ConditionTypeBound, metav1.ConditionFalse, "Unbound", "", 1),
			}},
		}
		rctx := &accountReconcileContext{Account: account}
		statusAccountReconciler().derivePhase(ctx, rctx)

		Expect(account.Status.Phase).To(Equal(s3v1alpha1.PhasePending))
		Expect(meta.FindStatusCondition(account.Status.Conditions, s3v1alpha1.ConditionTypeReady).Reason).To(Equal("CreateFailed"))
	})

	It("shows when a retained account is deleted, in RFC 3339, also for a condition an older version wrote", func() {
		deadline := metav1.NewTime(time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC))
		account := &s3v1alpha1.S3TenantAccount{
			ObjectMeta: metav1.ObjectMeta{Name: "acct", Generation: 1},
			Status: s3v1alpha1.S3TenantAccountStatus{
				DeletionTimestamp: &deadline,
				Conditions: []metav1.Condition{
					condition(s3v1alpha1.ConditionTypeSynced, metav1.ConditionTrue, s3v1alpha1.ReasonReconcileSucceeded, "", 1),
					condition(s3v1alpha1.ConditionTypeStorageGridReady, metav1.ConditionTrue, "StorageGridReady", "", 1),
					condition(s3v1alpha1.ConditionTypeQuotaSufficient, metav1.ConditionTrue, "QuotaSufficient", "", 1),
					condition(s3v1alpha1.ConditionTypeCreated, metav1.ConditionTrue, "TenantCreated", "", 1),
					condition(s3v1alpha1.ConditionTypeBound, metav1.ConditionFalse, "S3TenantDeleted", "", 1),
					// What an older version wrote, monotonic clock reading included.
					condition(s3v1alpha1.LegacyConditionTypeRetainThenDelete, metav1.ConditionTrue, "TenantRetainThenDelete",
						"The S3Tenant was deleted; the account is retained until 2030-01-02 03:04:05 +0000 UTC m=+605854.1, then deleted", 1),
				},
			},
		}
		kube.MigrateConditions(&account.Status.Conditions, accountConditionRenames, s3v1alpha1.LegacyConditionTypes...)
		rctx := &accountReconcileContext{Account: account}
		statusAccountReconciler().derivePhase(ctx, rctx)

		Expect(account.Status.Phase).To(Equal(s3v1alpha1.PhaseAvailable), "retention is not a phase")
		Expect(meta.FindStatusCondition(account.Status.Conditions, s3v1alpha1.LegacyConditionTypeRetainThenDelete)).To(BeNil())
		retained := meta.FindStatusCondition(account.Status.Conditions, s3v1alpha1.ConditionTypeRetained)
		Expect(retained.Reason).To(Equal("RetainThenDelete"))
		Expect(retained.Message).To(Equal("Retained until 2030-01-02T03:04:05Z, then deleted"))
		ready := meta.FindStatusCondition(account.Status.Conditions, s3v1alpha1.ConditionTypeReady)
		Expect(ready.Message).To(Equal("Available to claim until 2030-01-02T03:04:05Z"))
		Expect(rctx.RequeAfter.Duration).To(BeNumerically(">", 0), "reconciled again when the deletion is due")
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

var _ = Describe("S3Bucket waits for its S3Tenant", func() {
	ctx := context.Background()

	tenantWithBound := func(status metav1.ConditionStatus) *s3v1alpha1.S3Tenant {
		return &s3v1alpha1.S3Tenant{
			ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "default"},
			Status: s3v1alpha1.S3TenantStatus{
				Phase:      s3v1alpha1.PhasePending,
				Conditions: []metav1.Condition{{Type: s3v1alpha1.ConditionTypeBound, Status: status, Reason: "WaitingForAccount"}},
			},
		}
	}

	It("waits, without an error, until its tenant is bound", func() {
		bucket := &s3v1alpha1.S3Bucket{
			ObjectMeta: metav1.ObjectMeta{Name: "data", Namespace: "default", Generation: 1},
			Spec:       s3v1alpha1.S3BucketSpec{S3TenantRef: corev1.ObjectReference{Name: "demo"}},
		}
		r := &S3BucketReconciler{
			Client: fake.NewClientBuilder().WithScheme(scheme.Scheme).
				WithObjects(tenantWithBound(metav1.ConditionFalse), bucket.DeepCopy()).Build(),
			Scheme:   scheme.Scheme,
			Recorder: record.NewFakeRecorder(10),
		}
		recorder := r.Recorder.(*record.FakeRecorder)

		rctx := &bucketReconcileContext{Bucket: bucket}
		Expect(r.doReconcile(ctx, rctx)).To(Succeed())
		r.deriveReadiness(ctx, rctx)

		Expect(bucket.Status.Phase).To(Equal(s3v1alpha1.BucketPhasePending))
		tenantReady := meta.FindStatusCondition(bucket.Status.Conditions, s3v1alpha1.ConditionTypeTenantReady)
		Expect(tenantReady.Status).To(Equal(metav1.ConditionFalse))
		Expect(tenantReady.Reason).To(Equal("TenantNotBound"))
		Expect(meta.IsStatusConditionTrue(bucket.Status.Conditions, s3v1alpha1.ConditionTypeSynced)).To(BeTrue(), "waiting is not a failure")
		Expect(meta.FindStatusCondition(bucket.Status.Conditions, s3v1alpha1.ConditionTypeReady).Reason).To(Equal("TenantNotBound"))
		Expect(rctx.RequeAfter.Duration).To(Equal(s3v1alpha1.TenantWaitPollInterval))
		Expect(bucket.Finalizers).To(BeEmpty(), "a bucket that never reached its tenant has nothing to clean up")
		Expect(recorder.Events).To(HaveLen(1))
		<-recorder.Events

		// The next poll reports the same wait without another event.
		rctx = &bucketReconcileContext{Bucket: bucket}
		Expect(r.doReconcile(ctx, rctx)).To(Succeed())
		Expect(recorder.Events).To(BeEmpty())
	})

	It("is woken when its tenant gets bound", func() {
		update := event.UpdateEvent{ObjectOld: tenantWithBound(metav1.ConditionFalse), ObjectNew: tenantWithBound(metav1.ConditionTrue)}
		Expect(statusBucketReconciler().tenantEndpointChangePredicate().Update(update)).To(BeTrue())

		unchanged := event.UpdateEvent{ObjectOld: tenantWithBound(metav1.ConditionTrue), ObjectNew: tenantWithBound(metav1.ConditionTrue)}
		Expect(statusBucketReconciler().tenantEndpointChangePredicate().Update(unchanged)).To(BeFalse())
	})
})
