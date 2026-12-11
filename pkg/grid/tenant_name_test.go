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
package grid

import (
	"strings"
	"testing"
)

func TestBackendTenantName(t *testing.T) {
	long := "x0c-opendesk-poc-instance-egovpartner-s3-tenant-egovpartner.od.ci-bedag.ch"

	if got := BackendTenantName("ns-tenant"); got != "ns-tenant" {
		t.Errorf("short name changed: %q", got)
	}
	if exact := strings.Repeat("a", maxTenantNameLength); BackendTenantName(exact) != exact {
		t.Error("name at the limit must stay unchanged")
	}

	got := BackendTenantName(long)
	if want := "x0c-opendesk-poc-instance-egovpartner-s3-tenant-egovpar-755df301"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if other := BackendTenantName(long + "x"); other == got || len(other) != maxTenantNameLength {
		t.Errorf("long names sharing a prefix must differ and fit the limit: %q", other)
	}
}
