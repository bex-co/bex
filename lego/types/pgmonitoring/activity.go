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

package pgmonitoring

import (
	"strings"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// ReservedPostgresRoleSQL expresses ReservedPostgresRole for a fixed SQL
// column expression. Insights and the load exporter use the same exclusions.
func ReservedPostgresRoleSQL(column string) string {
	names := make([]string, len(appv1alpha1.ReservedPostgresRoleNames))
	for i, name := range appv1alpha1.ReservedPostgresRoleNames {
		names[i] = "'" + name + "'"
	}
	clauses := []string{column + " IN (" + strings.Join(names, ", ") + ")"}
	for _, prefix := range appv1alpha1.ReservedPostgresRolePrefixes {
		clauses = append(clauses, "starts_with("+column+", '"+prefix+"')")
	}
	return "(" + strings.Join(clauses, " OR ") + ")"
}

// PostgresInsightsQueryTag tags bex queries that run as a database's owner.
const PostgresInsightsQueryTag = "/* bex:insights */"
