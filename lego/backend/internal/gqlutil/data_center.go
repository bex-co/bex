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

package gqlutil

import (
	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/types/datacenters"
)

// DataCenterType is where a resource runs (datacenters.DataCenter,
// docs/ADR128-regions-and-data-centers.md): bex's own field beside the Render
// region a resource reads back, served on services, Postgres, Key Value, Build
// Sources and sandbox groups (w10/m1020).
var DataCenterType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "DataCenter",
	Description: "The data center a resource runs in. A Render region is accepted and read back for compatibility; every region maps to a data center.",
	Fields: graphql.Fields{
		"id":       ReqStrField(func(d datacenters.DataCenter) any { return d.ID }),
		"name":     ReqStrField(func(d datacenters.DataCenter) any { return d.Name }),
		"city":     ReqStrField(func(d datacenters.DataCenter) any { return d.City }),
		"country":  ReqStrField(func(d datacenters.DataCenter) any { return d.Country }),
		"provider": ReqStrField(func(d datacenters.DataCenter) any { return d.Provider }),
	},
})

// DataCenterField is the non-null `dataCenter` field of a view T.
func DataCenterField[T any](dataCenter func(T) datacenters.DataCenter) *graphql.Field {
	return Typed(graphql.NewNonNull(DataCenterType), func(v T) any { return dataCenter(v) })
}
