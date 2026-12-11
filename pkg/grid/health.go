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
	"context"
	"fmt"

	"github.com/bedag/storagegrid-sdk-go/models"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// GetOperativeReason lists what keeps the grid from taking operations; an empty list means it can take them.
func GetOperativeReason(ctx context.Context, gridClient *GridClient, maxUnavailableNodes int) ([]string, error) {
	log := log.FromContext(ctx).WithValues("func", "GetHealthIssues")
	log.V(1).Info("Fetching grid health issues")

	// Get the health issues from the Grid.
	health, err := gridClient.Health().Get(ctx)
	if err != nil {
		log.Error(err, "Failed to get grid health")
		return []string{}, err
	}

	return healthIssues(health, maxUnavailableNodes), nil
}

// healthIssues lists what keeps the grid from taking operations. Alerts are left out on
// purpose: the grid keeps accepting requests during a major alert, and refusing them would
// stall every CR until someone clears an alert that may have nothing to do with S3.
func healthIssues(health *models.Health, maxUnavailableNodes int) []string {
	issues := make([]string, 0)
	if health.Nodes == nil {
		return issues
	}

	notConnected := 0
	if health.Nodes.AdministrativelyDown != nil {
		notConnected += *health.Nodes.AdministrativelyDown
	}
	if health.Nodes.Unknown != nil {
		notConnected += *health.Nodes.Unknown
	}
	if notConnected > maxUnavailableNodes {
		issues = append(issues, fmt.Sprintf("Too many nodes not connected: %d", notConnected))
	}

	return issues
}
