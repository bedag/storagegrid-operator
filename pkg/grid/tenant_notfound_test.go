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
	"errors"
	"testing"
)

// Finalization treats a not-found tenant as deleted, so only the grid's 404 may count. Tenant IDs
// are long digit strings and turn up in other errors' details, where "404" appears by chance.
func TestIsTenantNotFound(t *testing.T) {
	cases := map[string]bool{
		"API error: 404 Not Found (code: 404)":                                        true,
		"API error: 404 Not Found (code: 404): account not found":                     true,
		"API error: 503 Service Unavailable (code: 503): account 40412345678901 busy": false,
		"dial tcp: connection refused":                                                false,
	}
	for msg, want := range cases {
		if got := IsTenantNotFound(errors.New(msg)); got != want {
			t.Errorf("%q: got %v, want %v", msg, got, want)
		}
	}
	if IsTenantNotFound(nil) {
		t.Error("nil error must not count as not found")
	}
}
