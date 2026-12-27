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

// Package objectstorage is bex's object store (ADR112): workspace buckets that
// are rows in Postgres over one shared Wasabi bucket per region, served to the
// Render CLI (Contract A, /v1/objects) and to S3 clients (internal/s3gw).
//
// Everything that decides what a region, a name, a key or a cap is lives here
// as a constant. An environment variable carries a credential and nothing else
// (ADR112 D9), so this package reads none.
package objectstorage

import (
	"errors"
	"fmt"
	"strings"
)

// Region is a bex object storage region: where a bucket's objects live.
type Region string

const (
	Oregon    Region = "oregon"
	Frankfurt Region = "frankfurt"
)

// DefaultRegion is where a bucket created without a LocationConstraint goes.
const DefaultRegion = Oregon

// Regions lists every region bex offers, in the order the docs name them.
var Regions = []Region{Oregon, Frankfurt}

// ErrRegionNotOffered is the error behind every region or location constraint bex
// does not serve; callers answer it with HTTP 400 (ADR112 D1).
var ErrRegionNotOffered = errors.New("region is not offered")

// RegionNotOfferedError is a region or location constraint bex does not
// serve. Value is what was asked for, for the code that handles the error;
// Error names the regions bex has and never repeats Value, which a caller may
// have pasted anything into, on REST and in an S3 error alike
// (w34-routine/464).
type RegionNotOfferedError struct{ Value string }

func (e *RegionNotOfferedError) Error() string {
	return fmt.Sprintf("region is not offered; bex object storage has %s", joinRegions())
}

func (e *RegionNotOfferedError) Unwrap() error { return ErrRegionNotOffered }

func joinRegions() string {
	names := make([]string, len(Regions))
	for i, r := range Regions {
		names[i] = string(r)
	}
	return strings.Join(names, " and ")
}

// wasabiRegions maps each region to the Wasabi region that holds it.
var wasabiRegions = map[Region]string{
	Oregon:    "us-west-1",
	Frankfurt: "eu-central-2",
}

// WasabiRegion is the Wasabi region (S3 signing region) of r.
func (r Region) WasabiRegion() string { return wasabiRegions[r] }

// Bucket is the shared Wasabi bucket every workspace's objects of region r
// live in. Wasabi bucket names are global, so provisioning may find the name
// taken; the committed IAM policies name these buckets literally.
func (r Region) Bucket() string { return "bex-objects-" + string(r) }

// AccessLogBucket is the Wasabi bucket, in the same region, that Wasabi writes
// the request log of Bucket to and DownloadMeter reads it from. Nothing is in it,
// and no presigned download is billed, until
// scripts/object-storage-s3-credentials.sh access-logs has turned the log on.
func (r Region) AccessLogBucket() string { return r.Bucket() + "-logs" }

// Endpoint is the Wasabi S3 service URL of r.
func (r Region) Endpoint() string {
	return "https://s3." + r.WasabiRegion() + ".wasabisys.com"
}

// ParseRegion reads a region as Render's object routes carry it in the path.
func ParseRegion(value string) (Region, error) {
	for _, r := range Regions {
		if string(r) == value {
			return r, nil
		}
	}
	return "", &RegionNotOfferedError{Value: value}
}

// RegionFromLocationConstraint is the region an S3 CreateBucket's LocationConstraint
// names (ADR112 D1): oregon, us-west-1 and us-west-2 are Oregon, frankfurt,
// eu-central-1 and eu-central-2 are Frankfurt, and an absent one is DefaultRegion.
// Anything else, Render's other regions included, is a RegionNotOfferedError.
func RegionFromLocationConstraint(value string) (Region, error) {
	switch value {
	case "":
		return DefaultRegion, nil
	case "oregon", "us-west-1", "us-west-2":
		return Oregon, nil
	case "frankfurt", "eu-central-1", "eu-central-2":
		return Frankfurt, nil
	}
	return "", &RegionNotOfferedError{Value: value}
}
