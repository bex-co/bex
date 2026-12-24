/*
Copyright 2026.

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

package core

import "github.com/bex-co/bex/lego/backend/internal/id"

// Render's server keeps an environment's env groups and the services they link
// together: neither leaves the environment while the other links it there
// (w1/191). Its dashboard matches each refusal by the server's words below, so
// every bex surface answers them verbatim. Render's public API documents 400
// as its only refusal on the environment-resources writes that make these
// moves, so REST answers 400.
const (
	// CodeServiceMoveLinkedEnvGroups refuses a service leaving an environment
	// while a group scoped to that environment links it.
	CodeServiceMoveLinkedEnvGroups = "SERVICE_MOVE_LINKED_ENV_GROUPS"
	// CodeEnvGroupMoveLinkedServices refuses a group leaving its environment
	// while a service in that environment links it.
	CodeEnvGroupMoveLinkedServices = "ENV_GROUP_MOVE_LINKED_SERVICES"
	// CodeEnvGroupMoveIncompatibleServices refuses a group entering an
	// environment while a service outside it links the group.
	CodeEnvGroupMoveIncompatibleServices = "ENV_GROUP_MOVE_INCOMPATIBLE_SERVICES"
)

// NewServiceMoveLinkedEnvGroupsError names the services a move refuses and
// the groups that hold them, by public id.
func NewServiceMoveLinkedEnvGroupsError(serviceIDs, envGroupIDs []string) *CodedError {
	return NewBadRequestError(CodeServiceMoveLinkedEnvGroups,
		"cannot move service out of environment with linked env groups",
		map[string]any{"serviceIds": serviceIDs, "envGroupIds": envGroupIDs})
}

// NewEnvGroupMoveLinkedServicesError names the services in environmentID
// (a storage or public id) that hold the group there.
func NewEnvGroupMoveLinkedServicesError(environmentID string, serviceIDs []string) *CodedError {
	return NewBadRequestError(CodeEnvGroupMoveLinkedServices,
		"cannot move env group out of environment with linked services",
		map[string]any{"serviceIds": serviceIDs, "environmentId": id.EnvironmentPublicID(environmentID)})
}
