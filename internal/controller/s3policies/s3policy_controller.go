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

//nolint:dupl // S3Policy and GlobalS3Policy reconcilers are intentionally parallel implementations for different scopes.
package s3policies

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	log "sigs.k8s.io/controller-runtime/pkg/log"

	s3v1alpha1 "github.com/bedag/storagegrid-operator/api/v1alpha1"
	"github.com/bedag/storagegrid-operator/pkg/kube"
)

// S3PolicyReconciler reconciles a S3Policy object.
type S3PolicyReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Recorder record.EventRecorder
}

type policyReconcileContext struct {
	ObjectUpdated bool
	DoRequeue     bool
	Policy        *s3v1alpha1.S3Policy
}

// +kubebuilder:rbac:groups=s3.bedag.ch,resources=s3policies,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=s3.bedag.ch,resources=s3policies/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=s3.bedag.ch,resources=s3policies/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch

// policyConditionRenames carries the condition types older operator versions set over to the
// current ones, so the first reconcile after an upgrade derives phases and event gates from
// the same state.
var policyConditionRenames = []kube.ConditionRename{
	{From: s3v1alpha1.LegacyConditionTypeReconcileSucceeded, To: s3v1alpha1.ConditionTypeSynced},
}

func (r *S3PolicyReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := log.FromContext(ctx).WithValues("s3policy", req.NamespacedName)
	log.V(1).Info("Starting reconciliation")

	// initialize reconcile context
	rctx := &policyReconcileContext{
		Policy:        &s3v1alpha1.S3Policy{},
		ObjectUpdated: false,
		DoRequeue:     false,
	}

	// fetch the S3Policy instance
	if err := r.Get(ctx, req.NamespacedName, rctx.Policy); err != nil {
		log.Error(err, "Failed to get S3Policy")
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	log.V(1).Info("Successfully fetched S3Policy", "name", rctx.Policy.Name)

	statusBase := rctx.Policy.DeepCopy()

	// Carry condition types older operator versions set over to the current ones.
	kube.MigrateConditions(&rctx.Policy.Status.Conditions, policyConditionRenames, s3v1alpha1.LegacyConditionTypes...)

	err := r.doReconcile(ctx, rctx)
	rctx.Policy.Status.ObservedGeneration = rctx.Policy.Generation

	// update the annotations if they were updated.
	// needs to be done before the status is updated because we lose the annotations otherwise.
	if rctx.ObjectUpdated {
		// creating a deep copy of the status to avoid modifying the original object.
		statusCopy := rctx.Policy.DeepCopy()

		log.V(1).Info("Object was updated")
		if updateErr := r.Update(ctx, rctx.Policy); updateErr != nil {
			log.Error(updateErr, "Failed to update annotations")
			if err != nil {
				err = fmt.Errorf("reconciliation failed: %w, failed to update annotations: %w", err, updateErr)
			} else {
				err = fmt.Errorf("failed to update annotations: %w", updateErr)
			}
		} else {
			log.V(1).Info("Annotations updated successfully")
		}

		rctx.Policy.Status = statusCopy.Status // restore the status from the copy
	}

	// Write the status: unchanged status is not sent, unchanged conditions keep their
	// transition time, and an object deleted meanwhile is not an error.
	if updateErr := kube.PatchStatus(ctx, r.Client, rctx.Policy, statusBase); updateErr != nil {
		log.Error(updateErr, "Failed to update status, requeuing")
		if err == nil {
			// no error occurred during reconciliation, but status update failed.
			rctx.DoRequeue = true // we need to requeue to ensure the status is updated
		}
		// if an error already occurred during reconciliation, we just return that error.
	}

	return ctrl.Result{Requeue: rctx.DoRequeue}, err
}

func (r *S3PolicyReconciler) doReconcile(ctx context.Context, rctx *policyReconcileContext) error {
	err := r.reconcileFinalizerAndDelete(ctx, rctx)
	if err != nil {
		r.setCondition(rctx.Policy, s3v1alpha1.ConditionTypeSynced, metav1.ConditionFalse, "FinalizerFailed", fmt.Sprintf("Failed to finalize: %v", err))
		return err
	}
	if rctx.DoRequeue {
		r.setCondition(rctx.Policy, s3v1alpha1.ConditionTypeSynced, metav1.ConditionTrue, s3v1alpha1.ReasonReconcileSucceeded, "Finalizer updated")
		return nil
	}

	if err = r.reconcileRenderedPolicy(ctx, rctx); err != nil {
		r.setCondition(rctx.Policy, s3v1alpha1.ConditionTypeSynced, metav1.ConditionFalse, "RenderFailed", fmt.Sprintf("Failed to render policy: %v", err))
		r.setCondition(rctx.Policy, s3v1alpha1.ConditionTypeReady, metav1.ConditionFalse, "RenderFailed", fmt.Sprintf("Failed to render policy: %v", err))
		rctx.Policy.Status.CommonPolicyStatus.Ready = false
		r.Recorder.Eventf(rctx.Policy, corev1.EventTypeWarning, "PolicyRenderFailed", "Failed to render policy: %v", err)
		return err
	}

	// set ready condition
	r.setCondition(rctx.Policy, s3v1alpha1.ConditionTypeSynced, metav1.ConditionTrue, s3v1alpha1.ReasonReconcileSucceeded, "Policy rendered")
	r.setCondition(rctx.Policy, s3v1alpha1.ConditionTypeReady, metav1.ConditionTrue, s3v1alpha1.ReasonAvailable, "Policy rendered and ready to use")
	rctx.Policy.Status.CommonPolicyStatus.Ready = true

	return nil
}

func (r *S3PolicyReconciler) finalize(ctx context.Context, pol *s3v1alpha1.S3Policy) error {
	log := log.FromContext(ctx)
	log.Info("Finalizing policy", "name", pol.Name)

	// make sure delete is not possible as long as its still used in an access
	inUse, accessList := policyInUse(ctx, r.Client, pol.Name, pol.Namespace, pol.Kind)
	if inUse {
		err := fmt.Errorf("policy %s is still in use by s3accesses: %s; cannot delete. Remove policy from listed s3accesses first", pol.Name, strings.Join(accessList, ", "))
		log.Error(err, "Failed to finalize policy")
		return err
	}

	return nil
}

func (r *S3PolicyReconciler) reconcileFinalizerAndDelete(ctx context.Context, rctx *policyReconcileContext) error {
	log := log.FromContext(ctx)

	// examine DeletionTimestamp to determine if object is under deletion.
	if rctx.Policy.DeletionTimestamp.IsZero() {
		// if the object is not being deleted, add our finalizer if it is not already present.
		if !controllerutil.ContainsFinalizer(rctx.Policy, PolicyFinalizer) {
			controllerutil.AddFinalizer(rctx.Policy, PolicyFinalizer)
			log.V(1).Info("Adding finalizer to policy")
			rctx.DoRequeue = true // requeue to ensure finalizer is added
			rctx.ObjectUpdated = true
			return nil
		}
	} else {
		// the object is being deleted.
		log.V(1).Info("Policy is being deleted, checking for finalizer")
		if controllerutil.ContainsFinalizer(rctx.Policy, PolicyFinalizer) {
			// our finalizer is present, so lets handle any external dependency.
			if err := r.finalize(ctx, rctx.Policy); err != nil {
				log.Error(err, "Failed to finalize policy")
				return err
			}

			// remove our finalizer from the list and update it.
			controllerutil.RemoveFinalizer(rctx.Policy, PolicyFinalizer)
			log.V(1).Info("Removing finalizer from policy")
			rctx.DoRequeue = true // requeue to ensure finalizer is removed
			rctx.ObjectUpdated = true
			return nil
		}
		// Stop reconciliation as the item is being deleted.

		log.V(1).Info("Policy is being deleted, no finalizer present")
		return nil
	}

	return nil
}

func (r *S3PolicyReconciler) reconcileRenderedPolicy(ctx context.Context, rctx *policyReconcileContext) error {
	log := log.FromContext(ctx).WithValues("function", "reconcileRenderedPolicy")

	rendered, err := renderPolicy(rctx.Policy.Spec.CommonPolicySpec)
	if err != nil {
		log.Error(err, "Failed to render policy")
		return err
	}

	log.V(1).Info("Policy rendered successfully")

	rctx.Policy.Status.CommonPolicyStatus.RenderedPolicy = rendered
	return nil
}

func (r *S3PolicyReconciler) setCondition(pol *s3v1alpha1.S3Policy, condType string, status metav1.ConditionStatus, reason string, message string) {
	kube.SetCondition(&pol.Status.Conditions, pol.GetGeneration(), condType, status, reason, message)
}

// SetupWithManager sets up the controller with the Manager.
func (r *S3PolicyReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&s3v1alpha1.S3Policy{}).
		Named("s3policy").
		Complete(r)
}
