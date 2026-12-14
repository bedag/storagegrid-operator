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
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	s3v1alpha1 "github.com/bedag/storagegrid-operator/api/v1alpha1"
)

// statusClient returns a fake client holding the given grid and counting status patches.
func statusClient(t *testing.T, patches *int, objs ...client.Object) client.Client {
	t.Helper()

	scheme := runtime.NewScheme()
	if err := s3v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	return fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(objs...).
		WithStatusSubresource(&s3v1alpha1.StorageGrid{}).
		WithInterceptorFuncs(interceptor.Funcs{
			SubResourcePatch: func(ctx context.Context, c client.Client, sub string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
				*patches++
				return c.SubResource(sub).Patch(ctx, obj, patch, opts...)
			},
		}).
		Build()
}

func grid(conditions ...metav1.Condition) *s3v1alpha1.StorageGrid {
	return &s3v1alpha1.StorageGrid{
		ObjectMeta: metav1.ObjectMeta{Name: "sg", Generation: 1},
		Status:     s3v1alpha1.StorageGridStatus{Conditions: conditions},
	}
}

func TestPatchStatusSkipsUnchangedStatus(t *testing.T) {
	ctx := context.Background()
	patches := 0
	c := statusClient(t, &patches, grid())

	obj := &s3v1alpha1.StorageGrid{}
	if err := c.Get(ctx, client.ObjectKey{Name: "sg"}, obj); err != nil {
		t.Fatal(err)
	}
	base := obj.DeepCopy()

	if err := PatchStatus(ctx, c, obj, base); err != nil {
		t.Fatal(err)
	}
	if patches != 0 {
		t.Errorf("sent %d status patches for an unchanged status, want 0", patches)
	}

	obj.Status.Regions = []string{"eu"}
	if err := PatchStatus(ctx, c, obj, base); err != nil {
		t.Fatal(err)
	}
	if patches != 1 {
		t.Errorf("sent %d status patches for a changed status, want 1", patches)
	}
}

func TestPatchStatusKeepsTransitionTimeOfUnchangedConditions(t *testing.T) {
	ctx := context.Background()
	earlier := metav1.NewTime(time.Now().Add(-time.Hour).Truncate(time.Second))
	patches := 0
	c := statusClient(t, &patches, grid(metav1.Condition{
		Type: "Synced", Status: metav1.ConditionTrue, Reason: "ReconcileSucceeded", ObservedGeneration: 1, LastTransitionTime: earlier,
	}))

	obj := &s3v1alpha1.StorageGrid{}
	if err := c.Get(ctx, client.ObjectKey{Name: "sg"}, obj); err != nil {
		t.Fatal(err)
	}
	base := obj.DeepCopy()

	// A step fails and a later step succeeds within the same reconcile.
	SetCondition(&obj.Status.Conditions, 1, "Synced", metav1.ConditionFalse, "RegionsFailed", "boom")
	SetCondition(&obj.Status.Conditions, 1, "Synced", metav1.ConditionTrue, "ReconcileSucceeded", "")

	if err := PatchStatus(ctx, c, obj, base); err != nil {
		t.Fatal(err)
	}
	if patches != 0 {
		t.Errorf("sent %d status patches although nothing observable changed, want 0", patches)
	}
	synced := meta.FindStatusCondition(obj.Status.Conditions, "Synced")
	if !synced.LastTransitionTime.Equal(&earlier) {
		t.Errorf("lastTransitionTime = %v, want the original %v", synced.LastTransitionTime, earlier)
	}
}

func TestPatchStatusIgnoresDeletedObject(t *testing.T) {
	ctx := context.Background()
	patches := 0
	c := statusClient(t, &patches)

	obj := grid()
	base := obj.DeepCopy()
	obj.Status.Regions = []string{"eu"}

	if err := PatchStatus(ctx, c, obj, base); err != nil {
		t.Errorf("a status patch for a deleted object must not fail, got %v", err)
	}
}

// A reconcile that patches status mid-way (as tenant creation does) holds a newer
// resourceVersion than its base. If another controller updates the object in between, the
// final status patch must still land: a lost write dropped values set only once, such as
// the ID of the admin access key.
func TestPatchStatusSurvivesConcurrentUpdate(t *testing.T) {
	ctx := context.Background()
	patches := 0
	c := statusClient(t, &patches, grid())

	obj := &s3v1alpha1.StorageGrid{}
	if err := c.Get(ctx, client.ObjectKey{Name: "sg"}, obj); err != nil {
		t.Fatal(err)
	}
	base := obj.DeepCopy()

	midway := obj.DeepCopy()
	obj.Status.Regions = []string{"eu"}
	if err := c.Status().Patch(ctx, obj, client.MergeFrom(midway)); err != nil {
		t.Fatal(err)
	}

	other := &s3v1alpha1.StorageGrid{}
	if err := c.Get(ctx, client.ObjectKey{Name: "sg"}, other); err != nil {
		t.Fatal(err)
	}
	other.Annotations = map[string]string{"changed": "elsewhere"}
	if err := c.Update(ctx, other); err != nil {
		t.Fatal(err)
	}

	obj.Status.Regions = []string{"eu", "ch"}
	if err := PatchStatus(ctx, c, obj, base); err != nil {
		t.Fatalf("status patch after a concurrent update failed: %v", err)
	}

	stored := &s3v1alpha1.StorageGrid{}
	if err := c.Get(ctx, client.ObjectKey{Name: "sg"}, stored); err != nil {
		t.Fatal(err)
	}
	if len(stored.Status.Regions) != 2 || stored.Annotations["changed"] != "elsewhere" {
		t.Errorf("stored regions %v and annotations %v, want both writes kept", stored.Status.Regions, stored.Annotations)
	}
}
