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
	"fmt"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	s3v1alpha1 "github.com/bedag/storagegrid-operator/api/v1alpha1"
)

// The controllers write every phase constant into status; the CRD enum must accept each one,
// or the status patch is rejected and the phase never reaches the API server.
var _ = Describe("Tenant phase CRD enum", func() {
	ctx := context.Background()

	for _, phase := range s3v1alpha1.TenantPhases {
		It(fmt.Sprintf("accepts status.phase %q on an S3TenantAccount", phase), func() {
			quota := resource.MustParse("1Gi")
			account := &s3v1alpha1.S3TenantAccount{
				ObjectMeta: metav1.ObjectMeta{Name: "phase-enum-" + strings.ToLower(string(phase))},
				Spec: s3v1alpha1.S3TenantAccountSpec{
					CommonTenantSpec: s3v1alpha1.CommonTenantSpec{
						StorageGridRef: corev1.LocalObjectReference{Name: "phase-enum-grid"},
						StorageQuota:   &quota,
					},
				},
			}
			Expect(k8sClient.Create(ctx, account)).To(Succeed())
			DeferCleanup(func() { Expect(k8sClient.Delete(ctx, account)).To(Succeed()) })

			account.Status.Phase = phase
			Expect(k8sClient.Status().Update(ctx, account)).To(Succeed())
		})
	}
})

// The S3Tenant reports its own, smaller set of phases; the CRD enum must accept each one.
var _ = Describe("S3Tenant phase CRD enum", func() {
	ctx := context.Background()

	for _, phase := range s3v1alpha1.S3TenantPhases {
		It(fmt.Sprintf("accepts status.phase %q on an S3Tenant", phase), func() {
			quota := resource.MustParse("1Gi")
			tenant := &s3v1alpha1.S3Tenant{
				ObjectMeta: metav1.ObjectMeta{Name: "phase-enum-" + strings.ToLower(string(phase)), Namespace: "default"},
				Spec: s3v1alpha1.S3TenantSpec{
					CommonTenantSpec: s3v1alpha1.CommonTenantSpec{
						StorageGridRef: corev1.LocalObjectReference{Name: "phase-enum-grid"},
						StorageQuota:   &quota,
					},
				},
			}
			Expect(k8sClient.Create(ctx, tenant)).To(Succeed())
			DeferCleanup(func() { Expect(k8sClient.Delete(ctx, tenant)).To(Succeed()) })

			tenant.Status.Phase = phase
			Expect(k8sClient.Status().Update(ctx, tenant)).To(Succeed())
		})
	}
})
