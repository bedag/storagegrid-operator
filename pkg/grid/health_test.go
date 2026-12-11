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
	"testing"

	"github.com/bedag/storagegrid-sdk-go/models"
)

func TestHealthIssuesIgnoreAlerts(t *testing.T) {
	n := func(v int) *int { return &v }

	alerting := &models.Health{Alerts: &models.Alerts{Major: n(3), Critical: n(1)}, Nodes: &models.Nodes{Unknown: n(1)}}
	if issues := healthIssues(alerting, 1); len(issues) != 0 {
		t.Errorf("alerts must not block operations, got %v", issues)
	}

	nodesDown := &models.Health{Nodes: &models.Nodes{Unknown: n(1), AdministrativelyDown: n(1)}}
	if issues := healthIssues(nodesDown, 1); len(issues) != 1 {
		t.Errorf("nodes beyond maxUnavailableNodes must block operations, got %v", issues)
	}
}
