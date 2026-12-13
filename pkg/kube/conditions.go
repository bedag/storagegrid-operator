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
	"unicode/utf8"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	// ReasonReconciling is reported for a condition that is missing or was set for an older
	// generation: the controller has not caught up with the latest spec yet.
	ReasonReconciling = "Reconciling"

	// ReasonNotReady is the fallback reason of a summary whose blocking condition has none.
	ReasonNotReady = "NotReady"

	// MaxConditionMessageLength bounds condition messages. metav1.Condition accepts at most
	// 32768 characters, and one message above that makes the API server reject the whole
	// status update. Messages often embed backend errors, which can be long (an HTML error
	// page from a proxy, say), so they are cut well below the limit.
	MaxConditionMessageLength = 10240

	truncationMarker = " ... [truncated]"
)

// ConditionsAccessor is implemented by API types that report conditions in their status.
type ConditionsAccessor interface {
	GetConditions() []metav1.Condition
	SetConditions(conditions []metav1.Condition)
}

// SetCondition adds or updates a condition, stamping it with the object's generation and
// bounding its message. It returns true when the condition changed.
func SetCondition(conditions *[]metav1.Condition, generation int64, conditionType string,
	status metav1.ConditionStatus, reason, message string) bool {
	return meta.SetStatusCondition(conditions, metav1.Condition{
		Type:               conditionType,
		Status:             status,
		Reason:             reason,
		Message:            TruncateConditionMessage(message),
		ObservedGeneration: generation,
	})
}

// TruncateConditionMessage cuts a message to MaxConditionMessageLength characters, marking
// the cut. Shorter messages are returned unchanged.
func TruncateConditionMessage(message string) string {
	if utf8.RuneCountInString(message) <= MaxConditionMessageLength {
		return message
	}

	runes := []rune(message)
	return string(runes[:MaxConditionMessageLength-utf8.RuneCountInString(truncationMarker)]) + truncationMarker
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

// MigrateCondition carries a condition type an older operator version set over to its new
// type: when the new type is not set yet, the old condition is copied under the new type with
// its status, reason, message, generation and transition time, so phases and event gates that
// read the new type see the same state across the upgrade. The old type is removed either
// way. It returns true when anything changed.
func MigrateCondition(conditions *[]metav1.Condition, from, to string) bool {
	old := meta.FindStatusCondition(*conditions, from)
	if old == nil {
		return false
	}

	if meta.FindStatusCondition(*conditions, to) == nil {
		renamed := *old
		renamed.Type = to
		*conditions = append(*conditions, renamed)
	}
	meta.RemoveStatusCondition(conditions, from)

	return true
}

// ConditionRename maps a condition type an older operator version set onto its replacement.
type ConditionRename struct {
	From string
	To   string
}

// MigrateConditions applies MigrateCondition for every rename, in order, and then removes
// the given legacy types that have no replacement. It returns true when anything changed.
func MigrateConditions(conditions *[]metav1.Condition, renames []ConditionRename, legacy ...string) bool {
	changed := false
	for _, rename := range renames {
		if MigrateCondition(conditions, rename.From, rename.To) {
			changed = true
		}
	}
	if RemoveConditions(conditions, legacy...) {
		changed = true
	}

	return changed
}

// PreserveTransitionTimes keeps the LastTransitionTime from previous for every condition
// whose status is the same as there. A reconcile can set a condition False and later True
// again (or the other way round); meta.SetStatusCondition stamps every flip with the current
// time, which would make an unchanged condition look as if it had just transitioned.
func PreserveTransitionTimes(previous []metav1.Condition, conditions []metav1.Condition) {
	for i := range conditions {
		before := meta.FindStatusCondition(previous, conditions[i].Type)
		if before != nil && before.Status == conditions[i].Status && !before.LastTransitionTime.IsZero() {
			conditions[i].LastTransitionTime = before.LastTransitionTime
		}
	}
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

// Summary is a summary condition derived from other conditions, in the style of Cluster
// API's summary conditions.
type Summary struct {
	// Status is True when every check is met, False when at least one checked condition is
	// False, and Unknown when nothing is False but a checked condition is Unknown, missing
	// or was reported for an older generation - the controller cannot tell yet.
	Status metav1.ConditionStatus
	// Reason is the reason of the first False condition or, when there is none, of the
	// first unmet one, so it can be shown in a kubectl printer column. Empty when True.
	Reason string
	// Message lists every unmet condition as "<Type>: <message>", joined by "; ".
	// Empty when True.
	Message string
}

// Summarize derives a summary from the checked conditions.
func Summarize(conditions []metav1.Condition, generation int64, checks ...ReadinessCheck) Summary {
	var (
		parts                    []string
		falseReason, otherReason string
		foundFalse, foundUnmet   bool
	)

	for _, check := range checks {
		if IsConditionMet(conditions, generation, check) {
			continue
		}

		status, reason, message := describeUnmet(meta.FindStatusCondition(conditions, check.Type), generation, check)
		parts = append(parts, fmt.Sprintf("%s: %s", check.Type, message))

		switch {
		case status == metav1.ConditionFalse && !foundFalse:
			foundFalse, falseReason = true, reason
		case status != metav1.ConditionFalse && !foundUnmet:
			foundUnmet, otherReason = true, reason
		}
	}

	switch {
	case foundFalse:
		return Summary{Status: metav1.ConditionFalse, Reason: falseReason, Message: strings.Join(parts, "; ")}
	case foundUnmet:
		return Summary{Status: metav1.ConditionUnknown, Reason: otherReason, Message: strings.Join(parts, "; ")}
	default:
		return Summary{Status: metav1.ConditionTrue}
	}
}

// describeUnmet returns how an unmet check contributes to a summary: False only for a
// condition that is False and counts for this generation, Unknown otherwise.
func describeUnmet(condition *metav1.Condition, generation int64, check ReadinessCheck) (metav1.ConditionStatus, string, string) {
	switch {
	case condition == nil:
		return metav1.ConditionUnknown, ReasonReconciling, "not reported yet"
	case !check.AllowStale && condition.ObservedGeneration != generation:
		return metav1.ConditionUnknown, ReasonReconciling, fmt.Sprintf("not yet reported for generation %d", generation)
	}

	status := metav1.ConditionUnknown
	reason := condition.Reason
	if condition.Status == metav1.ConditionFalse {
		status = metav1.ConditionFalse
	}
	if reason == "" {
		reason = ReasonNotReady
		if status == metav1.ConditionUnknown {
			reason = ReasonReconciling
		}
	}

	message := condition.Message
	if message == "" {
		message = reason
	}

	return status, reason, message
}
