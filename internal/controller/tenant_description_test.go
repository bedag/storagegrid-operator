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
	"net/http/httptest"
	"slices"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/record"
	"k8s.io/utils/ptr"

	s3v1alpha1 "github.com/bedag/storagegrid-operator/api/v1alpha1"
	"github.com/bedag/storagegrid-operator/pkg/grid"
)

var _ = Describe("Tenant description", func() {
	ctx := context.Background()

	var (
		backend *fakeGrid
		r       *S3TenantAccountReconciler
		rctx    *accountReconcileContext
	)

	BeforeEach(func() {
		backend = &fakeGrid{}
		server := httptest.NewServer(backend)
		DeferCleanup(server.Close)
		gc, err := grid.InitGridClient("sg", "admin", "pw", server.URL)
		Expect(err).NotTo(HaveOccurred())

		r = &S3TenantAccountReconciler{Recorder: record.NewFakeRecorder(10), ClusterUID: "kube-system-uid"}
		rctx = &accountReconcileContext{
			Account:       &s3v1alpha1.S3TenantAccount{ObjectMeta: metav1.ObjectMeta{Name: "acct", UID: "acct-uid"}},
			SG:            &s3v1alpha1.StorageGrid{},
			GridClient:    gc,
			BackendTenant: &grid.Tenant{Id: "00000000000000000001"},
		}
	})

	backendHas := func(lines ...string) {
		rctx.BackendTenant.Description = ptr.To(strings.Join(lines, "\n"))
	}

	It("sends nothing when the tenant already has the metadata, whatever the line order", func() {
		lines := strings.Split(r.buildTenantDescription(rctx), "\n")
		slices.Reverse(lines)
		backendHas(lines...)

		Expect(r.reconcileTenantDescription(ctx, rctx)).To(Succeed())
		Expect(backend.updates).To(BeEmpty())
		Expect(rctx.Account.Status.Description).To(Equal(*rctx.BackendTenant.Description))
	})

	It("rewrites a description that still carries last_reconciled from an older version", func() {
		backendHas(append(strings.Split(r.buildTenantDescription(rctx), "\n"), "last_reconciled:2026-01-01T00:00:00Z ")...)

		Expect(r.reconcileTenantDescription(ctx, rctx)).To(Succeed())
		Expect(backend.updates).To(HaveLen(1))
		Expect(*backend.updates[0].Description).To(ContainSubstring("cr_uid:acct-uid"))
		Expect(*backend.updates[0].Description).NotTo(ContainSubstring("last_reconciled"))
	})
})
