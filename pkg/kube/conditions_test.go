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
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestSummarizeNotReady(t *testing.T) {
	conditions := []metav1.Condition{
		{Type: "Synced", Status: metav1.ConditionTrue, Reason: "ReconcileSucceeded", ObservedGeneration: 2},
		{Type: "StorageGridReady", Status: metav1.ConditionFalse, Reason: "StorageGridNotReady", Message: "StorageGrid sg is not ready", ObservedGeneration: 2},
		{Type: "QuotaSufficient", Status: metav1.ConditionTrue, Reason: "QuotaSufficient", ObservedGeneration: 1},
		{Type: "Created", Status: metav1.ConditionTrue, Reason: "TenantCreated", ObservedGeneration: 1},
	}

	reason, message := SummarizeNotReady(conditions, 2,
		ReadinessCheck{Type: "Synced"},
		ReadinessCheck{Type: "StorageGridReady"},
		ReadinessCheck{Type: "QuotaSufficient"},
		ReadinessCheck{Type: "Created", AllowStale: true},
		ReadinessCheck{Type: "Bound"},
	)

	if reason != "StorageGridNotReady" {
		t.Errorf("reason = %q, want the reason of the first unmet condition", reason)
	}
	want := "StorageGridReady: StorageGrid sg is not ready; QuotaSufficient: not yet reported for generation 2; Bound: not reported yet"
	if message != want {
		t.Errorf("message = %q, want %q", message, want)
	}

	if reason, message := SummarizeNotReady(conditions, 2, ReadinessCheck{Type: "Synced"}); reason != "" || message != "" {
		t.Errorf("all checks met, got reason %q message %q", reason, message)
	}
}

func TestSummarizeNotReadyStaleFirst(t *testing.T) {
	conditions := []metav1.Condition{
		{Type: "Synced", Status: metav1.ConditionTrue, Reason: "ReconcileSucceeded", ObservedGeneration: 1},
	}

	reason, _ := SummarizeNotReady(conditions, 2, ReadinessCheck{Type: "Synced"})
	if reason != ReasonReconciling {
		t.Errorf("reason = %q, want %q for a stale condition", reason, ReasonReconciling)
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
