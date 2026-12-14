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

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

func TestFetchSecretsRejectMissingKeys(t *testing.T) {
	ctx := context.Background()
	// Keys a hand-made root secret used instead of username/password.
	wrongKeys := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "root", Namespace: "ns"},
		Data:       map[string][]byte{"accessKeyID": []byte("x"), "secretAccessKey": []byte("y")},
	}
	good := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "good", Namespace: "ns"},
		Data: map[string][]byte{
			"username": []byte("root"), "password": []byte("pw"),
			"accessKey": []byte("ak"), "secretKey": []byte("sk"),
		},
	}
	c := fake.NewClientBuilder().WithObjects(wrongKeys, good).Build()

	if _, _, err := FetchCredentialsFromSecret(ctx, c, "ns", "root"); err == nil {
		t.Error("expected an error for a secret without username/password")
	}
	if _, _, err := FetchKeyPairFromSecret(ctx, c, "ns", "root"); err == nil {
		t.Error("expected an error for a secret without accessKey/secretKey")
	}
	if u, p, err := FetchCredentialsFromSecret(ctx, c, "ns", "good"); err != nil || u != "root" || p != "pw" {
		t.Errorf("got %q %q %v", u, p, err)
	}
	if a, s, err := FetchKeyPairFromSecret(ctx, c, "ns", "good"); err != nil || a != "ak" || s != "sk" {
		t.Errorf("got %q %q %v", a, s, err)
	}
}

// Right after a Secret is created, the manager's cache may not know it yet. Adding the
// finalizer must not depend on reading it back, and must keep finalizers set by others.
func TestAddSecretFinalizerDoesNotReadTheCache(t *testing.T) {
	ctx := context.Background()
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "keys", Namespace: "ns", Finalizers: []string{"other/finalizer"}}}
	c := fake.NewClientBuilder().WithObjects(secret).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			return apierrors.NewNotFound(corev1.Resource("secrets"), key.Name)
		},
	}).Build()

	for range 2 {
		if err := AddSecretFinalizer(ctx, c, "ns", "keys"); err != nil {
			t.Fatalf("AddSecretFinalizer: %v", err)
		}
	}

	list := &corev1.SecretList{}
	if err := c.List(ctx, list); err != nil || len(list.Items) != 1 {
		t.Fatalf("listing secrets: %v, %d items", err, len(list.Items))
	}
	stored := &list.Items[0]
	if !controllerutil.ContainsFinalizer(stored, SecretFinalizer) || !controllerutil.ContainsFinalizer(stored, "other/finalizer") || len(stored.Finalizers) != 2 {
		t.Errorf("finalizers %v, want the other finalizer and %s once", stored.Finalizers, SecretFinalizer)
	}
}
