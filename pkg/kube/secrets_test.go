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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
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
