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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	s3v1alpha1 "github.com/bedag/storagegrid-operator/api/v1alpha1"
)

// The tenant description is one key:value pair per line, so the API must keep users from
// writing lines that look like the operator's own ownership metadata.
var _ = Describe("Tenant description input is validated by the API server", func() {
	tenant := func(description string, metadata map[string]s3v1alpha1.TenantMetadataValue) *s3v1alpha1.S3Tenant {
		t := &s3v1alpha1.S3Tenant{ObjectMeta: metav1.ObjectMeta{Name: "validation", Namespace: "default"}}
		t.Spec.StorageGridRef.Name = "sg"
		t.Spec.StorageQuota = ptr.To(resource.MustParse("1Gi"))
		t.Spec.Description = ptr.To(description)
		t.Spec.AdditionalTenantMetadata = metadata
		return t
	}

	DescribeTable("rejects metadata that could fake or break ownership lines",
		func(description string, metadata map[string]s3v1alpha1.TenantMetadataValue, message string) {
			err := k8sClient.Create(context.Background(), tenant(description, metadata), client.DryRunAll)
			Expect(err).To(MatchError(ContainSubstring(message)))
		},
		Entry("reserved key", "ok", map[string]s3v1alpha1.TenantMetadataValue{"cr_uid": "x"}, "must not use a key the operator writes"),
		Entry("colon in key", "ok", map[string]s3v1alpha1.TenantMetadataValue{"a:b": "x"}, "keys may only contain"),
		Entry("line break in value", "ok", map[string]s3v1alpha1.TenantMetadataValue{"team": "a\ncr_uid:x"}, "additionalTenantMetadata.team"),
		Entry("line break in description", "a\ncr_uid:x", nil, "spec.description"),
	)

	It("accepts ordinary metadata", func() {
		Expect(k8sClient.Create(context.Background(), tenant("My tenant", map[string]s3v1alpha1.TenantMetadataValue{"team": "alpha", "cost.center": "42"}), client.DryRunAll)).To(Succeed())
	})

	It("requires clusterName for the Cluster tenant prefix", func() {
		sg := &s3v1alpha1.StorageGrid{ObjectMeta: metav1.ObjectMeta{Name: "validation"}}
		sg.Spec.TenantPrefix = s3v1alpha1.TenantPrefixCluster
		Expect(k8sClient.Create(context.Background(), sg, client.DryRunAll)).To(MatchError(ContainSubstring("clusterName is required")))

		sg.Spec.ClusterName = "my-cluster"
		Expect(k8sClient.Create(context.Background(), sg, client.DryRunAll)).To(Succeed())
	})
})
