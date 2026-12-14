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
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestSummarizeFalseWinsOverUnknown(t *testing.T) {
	conditions := []metav1.Condition{
		{Type: "Synced", Status: metav1.ConditionTrue, Reason: "ReconcileSucceeded", ObservedGeneration: 2},
		{Type: "StorageGridReady", Status: metav1.ConditionFalse, Reason: "StorageGridNotReady", Message: "StorageGrid sg is not ready", ObservedGeneration: 2},
		{Type: "QuotaSufficient", Status: metav1.ConditionTrue, Reason: "QuotaSufficient", ObservedGeneration: 1},
		{Type: "Created", Status: metav1.ConditionTrue, Reason: "TenantCreated", ObservedGeneration: 1},
	}

	// Bound is missing and QuotaSufficient is stale, but StorageGridReady is known to be
	// False, so the summary is False with its reason.
	summary := Summarize(conditions, 2,
		ReadinessCheck{Type: "Synced"},
		ReadinessCheck{Type: "QuotaSufficient"},
		ReadinessCheck{Type: "StorageGridReady"},
		ReadinessCheck{Type: "Created", AllowStale: true},
		ReadinessCheck{Type: "Bound"},
	)

	if summary.Status != metav1.ConditionFalse {
		t.Errorf("status = %q, want False", summary.Status)
	}
	if summary.Reason != "StorageGridNotReady" {
		t.Errorf("reason = %q, want the reason of the first False condition", summary.Reason)
	}
	// The message is that of the condition the reason comes from, not a list of every blocker.
	want := "StorageGrid sg is not ready"
	if summary.Message != want {
		t.Errorf("message = %q, want %q", summary.Message, want)
	}
}

func TestSummarizeUnknownWhenNothingIsFalse(t *testing.T) {
	conditions := []metav1.Condition{
		{Type: "Synced", Status: metav1.ConditionTrue, Reason: "ReconcileSucceeded", ObservedGeneration: 1},
		{Type: "Probe", Status: metav1.ConditionUnknown, Reason: "ProbeFailed", Message: "timeout", ObservedGeneration: 2},
	}

	stale := Summarize(conditions, 2, ReadinessCheck{Type: "Synced"})
	if stale.Status != metav1.ConditionUnknown || stale.Reason != ReasonReconciling || stale.Message != "Reconciling generation 2" {
		t.Errorf("stale condition: got %+v, want Unknown/%s for generation 2", stale, ReasonReconciling)
	}

	unknown := Summarize(conditions, 2, ReadinessCheck{Type: "Probe"})
	if unknown.Status != metav1.ConditionUnknown || unknown.Reason != "ProbeFailed" || unknown.Message != "timeout" {
		t.Errorf("unknown condition: got %+v", unknown)
	}

	met := Summarize(conditions, 1, ReadinessCheck{Type: "Synced"})
	if met.Status != metav1.ConditionTrue || met.Reason != "" || met.Message != "" {
		t.Errorf("all checks met: got %+v, want True with no reason or message", met)
	}
}

func TestSummarizeAllowStaleFalseIsFalse(t *testing.T) {
	conditions := []metav1.Condition{
		{Type: "Created", Status: metav1.ConditionFalse, Reason: "BucketNameConflict", Message: "taken", ObservedGeneration: 1},
	}

	summary := Summarize(conditions, 3, ReadinessCheck{Type: "Created", AllowStale: true})
	if summary.Status != metav1.ConditionFalse || summary.Reason != "BucketNameConflict" {
		t.Errorf("got %+v, want False/BucketNameConflict for a fact that is False", summary)
	}
}

func TestSummarizeNeverReturnsAnEmptyReason(t *testing.T) {
	conditions := []metav1.Condition{{Type: "Synced", Status: metav1.ConditionFalse, ObservedGeneration: 1}}

	summary := Summarize(conditions, 1, ReadinessCheck{Type: "Synced"})
	if summary.Reason != ReasonNotReady {
		t.Errorf("reason = %q, want %q: the API server rejects an empty reason", summary.Reason, ReasonNotReady)
	}
}

func TestSetConditionTruncatesLongMessages(t *testing.T) {
	var conditions []metav1.Condition
	long := strings.Repeat("ä", MaxConditionMessageLength+100)

	SetCondition(&conditions, 4, "Synced", metav1.ConditionFalse, "CreateFailed", long)

	got := conditions[0]
	if n := utf8.RuneCountInString(got.Message); n != MaxConditionMessageLength {
		t.Errorf("message has %d characters, want %d", n, MaxConditionMessageLength)
	}
	if !strings.HasSuffix(got.Message, truncationMarker) {
		t.Error("a truncated message must say so")
	}
	if !utf8.ValidString(got.Message) {
		t.Error("truncation must not split a character")
	}
	if got.ObservedGeneration != 4 {
		t.Errorf("observedGeneration = %d, want 4", got.ObservedGeneration)
	}

	if short := TruncateConditionMessage("fine"); short != "fine" {
		t.Errorf("a short message must stay unchanged, got %q", short)
	}
}

func TestPreserveTransitionTimes(t *testing.T) {
	earlier := metav1.NewTime(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	now := metav1.NewTime(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
	previous := []metav1.Condition{
		{Type: "Synced", Status: metav1.ConditionTrue, LastTransitionTime: earlier},
		{Type: "Ready", Status: metav1.ConditionTrue, LastTransitionTime: earlier},
		{Type: "Unstamped", Status: metav1.ConditionTrue},
	}
	conditions := []metav1.Condition{
		// Flipped False and back to True within the reconcile: still True since earlier.
		{Type: "Synced", Status: metav1.ConditionTrue, LastTransitionTime: now},
		// Really transitioned.
		{Type: "Ready", Status: metav1.ConditionFalse, LastTransitionTime: now},
		// New condition.
		{Type: "Bound", Status: metav1.ConditionTrue, LastTransitionTime: now},
		// A previous condition without a time must not blank the current one.
		{Type: "Unstamped", Status: metav1.ConditionTrue, LastTransitionTime: now},
	}

	PreserveTransitionTimes(previous, conditions)

	want := map[string]metav1.Time{"Synced": earlier, "Ready": now, "Bound": now, "Unstamped": now}
	for _, c := range conditions {
		if !c.LastTransitionTime.Equal(&metav1.Time{Time: want[c.Type].Time}) {
			t.Errorf("%s: lastTransitionTime = %v, want %v", c.Type, c.LastTransitionTime, want[c.Type])
		}
	}
}

func TestMigrateCondition(t *testing.T) {
	stamp := metav1.NewTime(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	conditions := []metav1.Condition{
		{Type: "ReconcileSucceeded", Status: metav1.ConditionTrue, Reason: "ReconcileSucceeded", Message: "ok", ObservedGeneration: 3, LastTransitionTime: stamp},
		{Type: "BackingResourceReady", Status: metav1.ConditionFalse, Reason: "Old"},
		{Type: "TenantReady", Status: metav1.ConditionTrue, Reason: "New"},
	}

	if !MigrateCondition(&conditions, "ReconcileSucceeded", "Synced") {
		t.Fatal("expected the migration to be reported")
	}
	synced := conditions[len(conditions)-1]
	if synced.Type != "Synced" || synced.Status != metav1.ConditionTrue || synced.Reason != "ReconcileSucceeded" ||
		synced.Message != "ok" || synced.ObservedGeneration != 3 || !synced.LastTransitionTime.Equal(&stamp) {
		t.Errorf("migrated condition = %+v, want the old one under the new type", synced)
	}

	// The new type is already set: it wins and the old one is just removed.
	MigrateCondition(&conditions, "BackingResourceReady", "TenantReady")
	for _, c := range conditions {
		if c.Type == "ReconcileSucceeded" || c.Type == "BackingResourceReady" {
			t.Errorf("legacy condition %s was not removed", c.Type)
		}
		if c.Type == "TenantReady" && c.Reason != "New" {
			t.Errorf("an existing condition must not be overwritten, got reason %q", c.Reason)
		}
	}

	if MigrateCondition(&conditions, "Missing", "Other") {
		t.Error("expected nothing to be reported for a missing condition")
	}
}

func TestRemoveConditions(t *testing.T) {
	conditions := []metav1.Condition{{Type: "ReconcileSucceeded"}, {Type: "Ready"}}

	if !RemoveConditions(&conditions, "ReconcileSucceeded", "Pending") {
		t.Fatal("expected a removal to be reported")
	}
	if len(conditions) != 1 || conditions[0].Type != "Ready" {
		t.Errorf("conditions = %v, want only Ready", conditions)
	}
	if RemoveConditions(&conditions, "Pending") {
		t.Error("expected no removal to be reported")
	}
}
