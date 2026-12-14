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
	"context"
	"encoding/json"
	"fmt"

	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// PatchStatus writes obj's status as a JSON merge patch against base, the deep copy taken
// before the reconcile changed anything. It is the single place a reconcile writes status:
//
//   - conditions whose status did not change keep their LastTransitionTime from base, so a
//     condition that flipped and flipped back within one reconcile is not reported as a
//     fresh transition;
//   - nothing is sent when the status did not change, which keeps steady-state reconciles
//     from writing to the API server;
//   - a NotFound answer is not an error: the object is gone (typically its last finalizer
//     was just removed), so there is no status left to write.
//
// Call it after any metadata Update of obj, with obj's status restored from before that
// Update, as described in docs/architecture/controller-patterns.md.
func PatchStatus(ctx context.Context, c client.Client, obj, base client.Object) error {
	if current, ok := obj.(ConditionsAccessor); ok {
		if previous, ok := base.(ConditionsAccessor); ok {
			conditions := current.GetConditions()
			PreserveTransitionTimes(previous.GetConditions(), conditions)
			current.SetConditions(conditions)
		}
	}

	patch := client.MergeFrom(base)
	data, err := patch.Data(obj)
	if err != nil {
		return fmt.Errorf("failed to compute status patch: %w", err)
	}

	var changed map[string]json.RawMessage
	if err := json.Unmarshal(data, &changed); err != nil {
		return fmt.Errorf("failed to read status patch: %w", err)
	}
	status, ok := changed["status"]
	if !ok {
		return nil
	}

	// Send only the status. The full diff also carries metadata.resourceVersion, which the API
	// server treats as a precondition: a reconcile that patched status mid-way and then lost a
	// race with another writer would drop the whole status write.
	body, err := json.Marshal(map[string]json.RawMessage{"status": status})
	if err != nil {
		return fmt.Errorf("failed to build status patch: %w", err)
	}

	return client.IgnoreNotFound(c.Status().Patch(ctx, obj, client.RawPatch(types.MergePatchType, body)))
}
