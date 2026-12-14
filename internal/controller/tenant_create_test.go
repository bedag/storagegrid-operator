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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bedag/storagegrid-sdk-go/models"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/record"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	s3v1alpha1 "github.com/bedag/storagegrid-operator/api/v1alpha1"
	"github.com/bedag/storagegrid-operator/pkg/grid"
)

// fakeGrid serves the few StorageGrid endpoints tenant creation touches: login, tenant list and
// create, and a tenant-side call. A tenant login succeeds only with the password it was created with.
type fakeGrid struct {
	mu       sync.Mutex
	tenants  []models.Tenant
	creates  int
	requests int
	// updates holds every tenant the operator sent with a PUT.
	updates []models.Tenant
	// unavailable makes every tenant lookup by ID answer 503, as a grid in trouble would.
	unavailable bool
}

func (f *fakeGrid) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests++

	reply := func(data any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": data})
	}

	switch {
	case r.URL.Path == "/api/v4/authorize":
		var creds models.Credentials
		_ = json.NewDecoder(r.Body).Decode(&creds)
		if creds.AccountId != nil && !f.acceptsPassword(*creds.AccountId, creds.Password) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Expires", time.Now().Add(time.Hour).UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT"))
		reply("token")
	case r.URL.Path == "/api/v4/grid/accounts" && r.Method == http.MethodGet:
		// Pages like StorageGrid: 25 tenants without a limit, starting after the exclusive marker.
		limit := 25
		if l, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil {
			limit = l
		}
		start := 0
		if marker := r.URL.Query().Get("marker"); marker != "" {
			for i, t := range f.tenants {
				if t.Id == marker {
					start = i + 1
				}
			}
		}
		listed := []models.Tenant{}
		for _, t := range f.tenants[start:] {
			if len(listed) == limit {
				break
			}
			t.Password = nil
			listed = append(listed, t)
		}
		reply(listed)
	case r.URL.Path == "/api/v4/grid/accounts" && r.Method == http.MethodPost:
		var t models.Tenant
		_ = json.NewDecoder(r.Body).Decode(&t)
		t.Id = fmt.Sprintf("%020d", len(f.tenants)+1)
		f.tenants = append(f.tenants, t)
		f.creates++
		reply(t)
	case strings.HasPrefix(r.URL.Path, "/api/v4/grid/accounts/") && r.Method == http.MethodGet:
		if f.unavailable {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	case strings.HasPrefix(r.URL.Path, "/api/v4/grid/accounts/") && r.Method == http.MethodPut:
		var t models.Tenant
		_ = json.NewDecoder(r.Body).Decode(&t)
		f.updates = append(f.updates, t)
		reply(t)
	case r.URL.Path == "/api/v4/org/users":
		reply([]models.User{})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeGrid) acceptsPassword(id, password string) bool {
	for _, t := range f.tenants {
		if t.Id == id {
			return t.Password != nil && *t.Password == password
		}
	}
	return false
}

var _ = Describe("Backend tenants are neither duplicated nor leaked", func() {
	ctx := context.Background()
	const accountUID = types.UID("acct-uid-1")

	var (
		backend *fakeGrid
		server  *httptest.Server
		k8s     client.Client
		r       *S3TenantAccountReconciler
	)

	BeforeEach(func() {
		backend = &fakeGrid{}
		server = httptest.NewServer(backend)
		DeferCleanup(server.Close)

		account := &s3v1alpha1.S3TenantAccount{
			TypeMeta:   metav1.TypeMeta{Kind: "S3TenantAccount", APIVersion: s3v1alpha1.GroupVersion.String()},
			ObjectMeta: metav1.ObjectMeta{Name: "acct", UID: accountUID},
		}
		k8s = fake.NewClientBuilder().
			WithScheme(scheme.Scheme).
			WithObjects(account).
			WithStatusSubresource(&s3v1alpha1.S3TenantAccount{}).
			Build()
		r = &S3TenantAccountReconciler{Client: k8s, APIReader: k8s, Scheme: scheme.Scheme, Recorder: record.NewFakeRecorder(50), ClusterUID: "kube-system-uid"}
	})

	// newRctx returns the account as a reconcile would see it before its tenant exists. Calling it
	// again after a create mimics a stale cache read or a status patch that never landed.
	newRctx := func() *accountReconcileContext {
		gc, err := grid.InitGridClient("sg", "admin", "pw", server.URL)
		Expect(err).NotTo(HaveOccurred())
		account := &s3v1alpha1.S3TenantAccount{}
		Expect(k8s.Get(ctx, client.ObjectKey{Name: "acct"}, account)).To(Succeed())
		account.Status.Conditions = nil
		account.Status.TenantID = ""
		account.Spec.StorageQuota = ptr.To(resource.MustParse("1Gi"))
		account.Spec.StorageGridRef.Name = "sg"
		account.Status.DesiredTenantBackendName = ptr.To("team-a")
		account.Status.RootSecretRef = &corev1.ObjectReference{Name: "acct-root-credentials", Namespace: "default"}
		account.Status.GridEndpoint = server.URL
		return &accountReconcileContext{Account: account, SG: &s3v1alpha1.StorageGrid{}, GridClient: gc}
	}

	rootPassword := func() string {
		secret := &corev1.Secret{}
		Expect(k8s.Get(ctx, client.ObjectKey{Name: "acct-root-credentials", Namespace: "default"}, secret)).To(Succeed())
		return string(secret.Data["password"])
	}

	seedTenant := func(name, password string) {
		description := grid.FormatTenantMetadata(map[string]string{"cr_uid": string(accountUID)})
		backend.tenants = append(backend.tenants, models.Tenant{
			Id: fmt.Sprintf("9%019d", len(backend.tenants)+1), Name: ptr.To(name), Description: &description, Password: ptr.To(password),
		})
	}

	It("stores the root password and the owner UID with the new tenant", func() {
		rctx := newRctx()
		Expect(r.reconcileCreate(ctx, rctx)).To(Succeed())

		Expect(backend.creates).To(Equal(1))
		created := backend.tenants[0]
		Expect(*created.Password).To(Equal(rootPassword()))
		Expect(*created.Description).To(ContainSubstring("cr_uid:" + string(accountUID)))
		Expect(*created.Description).To(ContainSubstring("cluster:kube-system-uid"))
		Expect(rctx.Account.Status.TenantID).To(Equal(created.Id))
		Expect(meta.FindStatusCondition(rctx.Account.Status.Conditions, s3v1alpha1.ConditionTypeCreated).Reason).To(Equal("TenantCreated"))
	})

	It("names the cluster from the StorageGrid's clusterName in the prefix and the description", func() {
		rctx := newRctx()
		rctx.SG.Spec.ClusterName = "my-cluster"
		rctx.SG.Spec.TenantPrefix = s3v1alpha1.TenantPrefixCluster
		rctx.S3Tenant = &s3v1alpha1.S3Tenant{}
		r.reconcileTenantName(ctx, rctx)
		Expect(*rctx.Account.Status.DesiredTenantBackendName).To(Equal("my-cluster-acct"))
		Expect(r.buildTenantDescription(rctx)).To(ContainSubstring("cluster:my-cluster"))
	})

	It("adopts the tenant of an interrupted create instead of creating a second one", func() {
		Expect(r.reconcileCreate(ctx, newRctx())).To(Succeed())

		rctx := newRctx()
		Expect(r.reconcileCreate(ctx, rctx)).To(Succeed())

		Expect(backend.creates).To(Equal(1))
		Expect(rctx.Account.Status.TenantID).To(Equal(backend.tenants[0].Id))
		Expect(meta.FindStatusCondition(rctx.Account.Status.Conditions, s3v1alpha1.ConditionTypeCreated).Reason).To(Equal("TenantAdopted"))
	})

	It("adopts its tenant when other tenants fill the first pages of the grid's list", func() {
		for i := 0; i < 120; i++ {
			description := grid.FormatTenantMetadata(map[string]string{"cr_uid": fmt.Sprintf("other-%d", i)})
			backend.tenants = append(backend.tenants, models.Tenant{
				Id: fmt.Sprintf("8%019d", i), Name: ptr.To(fmt.Sprintf("other-%d", i)), Description: &description,
			})
		}
		rctx := newRctx()
		Expect(r.reconcileCreate(ctx, rctx)).To(Succeed())
		Expect(backend.creates).To(Equal(1))

		rctx = newRctx()
		Expect(r.reconcileCreate(ctx, rctx)).To(Succeed())
		Expect(backend.creates).To(Equal(1))
		Expect(meta.FindStatusCondition(rctx.Account.Status.Conditions, s3v1alpha1.ConditionTypeCreated).Reason).To(Equal("TenantAdopted"))
	})

	It("refuses a tenant carrying its UID that rejects the stored root password", func() {
		seedTenant("team-a", "someone-elses-password")

		err := r.reconcileCreate(ctx, newRctx())
		Expect(err).To(MatchError(ContainSubstring("does not accept the root password")))
		Expect(backend.creates).To(BeZero())
	})

	It("refuses to pick when the UID matches a tenant under another name", func() {
		seedTenant("renamed", "irrelevant")

		err := r.reconcileCreate(ctx, newRctx())
		Expect(err).To(MatchError(ContainSubstring("neither creating nor adopting")))
		Expect(backend.creates).To(BeZero())
	})

	It("refuses to pick when several tenants carry its UID", func() {
		seedTenant("team-a", "a")
		seedTenant("team-a", "b")

		err := r.reconcileCreate(ctx, newRctx())
		Expect(err).To(MatchError(ContainSubstring("neither creating nor adopting")))
		Expect(strings.Count(err.Error(), "team-a")).To(Equal(3))
		Expect(backend.creates).To(BeZero())
	})

	It("keeps the finalizer while the grid cannot say whether the tenant still exists", func() {
		backend.unavailable = true
		rctx := newRctx()
		rctx.Account.Status.TenantID = "12345678901234567890"

		err := r.finalize(ctx, rctx)
		Expect(err).To(MatchError(ContainSubstring("failed to check whether tenant")))
	})

	It("finishes without asking the grid when the account never got a tenant", func() {
		rctx := newRctx()

		Expect(r.finalize(ctx, rctx)).To(Succeed())
		Expect(backend.requests).To(BeZero())
	})
})
