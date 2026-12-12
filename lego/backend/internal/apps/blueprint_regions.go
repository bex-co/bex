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

package apps

import (
	"slices"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/types/datacenters"
)

// A Blueprint file's regions (w10/m1021, docs/ADR128-regions-and-data-centers.md):
// every Render region a file names is accepted as before and maps to a data
// center. bex's own GraphQL lists them on a plan, each with its data center, so
// the dashboard says once where the file's resources run. Render's REST and MCP
// shapes carry no such list, so the Go fields holding them are kept out of JSON.

// blueprintFileRegions is each distinct Render region the file's resources
// name, sorted: a service's, a Postgres's or a Key Value's `region`, and a
// Build Source's `git.region`. Empty when the file names none.
func blueprintFileRegions(ir BlueprintIR) []string {
	regions := []string{}
	for _, resource := range ir.Resources {
		region, _ := resource.Fields["region"].Value.(string)
		if resource.Kind == BlueprintResourceBuildSource {
			git, _ := resource.Fields["git"].Value.(map[string]any)
			region, _ = git["region"].(string)
		}
		if region != "" {
			regions = append(regions, region)
		}
	}
	slices.Sort(regions)
	return slices.Compact(regions)
}

// blueprintRegion is one Render region a Blueprint file names and the data
// center it maps to, as a plan's `regions` lists it.
type blueprintRegion struct {
	Region     string
	DataCenter datacenters.DataCenter
}

var blueprintRegionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "BlueprintRegion",
	Description: "A Render region a Blueprint file's resources name, accepted for compatibility, and the data center the resources that name it run in.",
	Fields: graphql.Fields{
		"region":     gqlutil.ReqStrField(func(r blueprintRegion) any { return r.Region }),
		"dataCenter": gqlutil.DataCenterField(func(r blueprintRegion) datacenters.DataCenter { return r.DataCenter }),
	},
})

// blueprintRegionsField is a plan's `regions`: each Render region its file's
// resources name, sorted, with the data center it maps to; empty when the file
// names none.
func blueprintRegionsField[T any](regions func(T) []string) *graphql.Field {
	field := gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(blueprintRegionGQLType))), func(v T) any {
		out := []blueprintRegion{}
		for _, region := range regions(v) {
			out = append(out, blueprintRegion{Region: region, DataCenter: datacenters.ForRegion(region)})
		}
		return out
	})
	field.Description = "Each Render region the file's resources name, sorted, with the data center it maps to; empty when the file names none."
	return field
}
