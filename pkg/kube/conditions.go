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

package kube

import (
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ReasonReconciling is reported for a condition that is missing or was set for an older
// generation: the controller has not caught up with the latest spec yet.
const ReasonReconciling = "Reconciling"

// SetCondition adds or updates a condition, stamping it with the object's generation.
// It returns true when the condition changed.
func SetCondition(conditions *[]metav1.Condition, generation int64, conditionType string,
	status metav1.ConditionStatus, reason, message string) bool {
	return meta.SetStatusCondition(conditions, metav1.Condition{
		Type:               conditionType,
		Status:             status,
		Reason:             reason,
		Message:            message,
		ObservedGeneration: generation,
	})
}

// RemoveConditions drops the given condition types, for example legacy types that a
// newer operator version no longer sets. It returns true when anything was removed.
func RemoveConditions(conditions *[]metav1.Condition, conditionTypes ...string) bool {
	removed := false
	for _, t := range conditionTypes {
		if meta.RemoveStatusCondition(conditions, t) {
			removed = true
		}
	}

	return removed
}

// ReadinessCheck names a condition that has to be True for a resource to be Ready.
type ReadinessCheck struct {
	// Type is the condition type.
	Type string
	// AllowStale accepts a condition that was set for an older generation. Use it for
	// conditions that record a fact (such as Created) rather than the outcome of the
	// latest reconcile.
	AllowStale bool
}

// IsConditionMet reports whether the checked condition is present, True and, unless the
// check allows stale conditions, set for the current generation.
func IsConditionMet(conditions []metav1.Condition, generation int64, check ReadinessCheck) bool {
	condition := meta.FindStatusCondition(conditions, check.Type)
	if condition == nil || condition.Status != metav1.ConditionTrue {
		return false
	}

	return check.AllowStale || condition.ObservedGeneration == generation
}

// SummarizeNotReady explains why the checked conditions are not all met, in the style of
// Cluster API's summary conditions. The reason is that of the first unmet condition, so it
// can be shown in a kubectl printer column. The message lists every unmet condition as
// "<Type>: <message>", joined by "; ". Both are empty when every check is met.
func SummarizeNotReady(conditions []metav1.Condition, generation int64, checks ...ReadinessCheck) (reason, message string) {
	parts := make([]string, 0, len(checks))
	for _, check := range checks {
		if IsConditionMet(conditions, generation, check) {
			continue
		}

		partReason, partMessage := describeUnmet(meta.FindStatusCondition(conditions, check.Type), generation, check)
		if reason == "" {
			reason = partReason
		}
		parts = append(parts, fmt.Sprintf("%s: %s", check.Type, partMessage))
	}

	return reason, strings.Join(parts, "; ")
}

func describeUnmet(condition *metav1.Condition, generation int64, check ReadinessCheck) (reason, message string) {
	switch {
	case condition == nil:
		return ReasonReconciling, "not reported yet"
	case !check.AllowStale && condition.ObservedGeneration != generation:
		return ReasonReconciling, fmt.Sprintf("not yet reported for generation %d", generation)
	}

	message = condition.Message
	if message == "" {
		message = condition.Reason
	}

	return condition.Reason, message
}
