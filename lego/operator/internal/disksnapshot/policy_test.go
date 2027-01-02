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

package disksnapshot

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const (
	jobsPolicyPath     = "../../../../infra/wasabi/tenant-backup-jobs-policy.json"
	postgresPolicyPath = "../../../../infra/wasabi/tenant-backup-policy.json"
	policyWorkspace    = "tea-00000000000000000001"
	policyOther        = "tea-00000000000000000002"
	// policyJobsUser is the IAM user of policyWorkspace's jobs key
	// (backupJobsUser in internal/controller).
	policyJobsUser = "ea-00000000000000000001"
	policyBucket   = "bex-disk-snapshots"
	policyPrefix   = "disks"
)

// stringOrList is an IAM policy element that is one string or a list.
type stringOrList []string

func (l *stringOrList) UnmarshalJSON(raw []byte) error {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		*l = stringOrList{one}
		return nil
	}
	return json.Unmarshal(raw, (*[]string)(l))
}

type policyStatement struct {
	Effect    string
	Action    stringOrList
	Resource  stringOrList
	Condition map[string]map[string]stringOrList
}

func readPolicy(t *testing.T, path string) []policyStatement {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var policy struct{ Statement []policyStatement }
	if err := json.Unmarshal(raw, &policy); err != nil {
		t.Fatal(err)
	}
	return policy.Statement
}

// policyAllows evaluates a workspace policy as IAM does for the named user.
// prefix is a ListBucket request's s3:prefix, nil when it has none.
func policyAllows(t *testing.T, statements []policyStatement, user, action, resource string, prefix *string) bool {
	t.Helper()
	matches := func(patterns stringOrList, value string) bool {
		for _, pattern := range patterns {
			if wildcard(strings.ReplaceAll(pattern, "${aws:username}", user), value) {
				return true
			}
		}
		return false
	}
	for _, s := range statements {
		if s.Effect != "Allow" {
			t.Fatalf("the evaluator knows no %q statement", s.Effect)
		}
		if !matches(s.Action, action) || !matches(s.Resource, resource) {
			continue
		}
		met := true
		for operator, keys := range s.Condition {
			for key, patterns := range keys {
				if operator != "StringLike" || key != "s3:prefix" {
					t.Fatalf("the evaluator knows no condition %s on %s", operator, key)
				}
				met = met && prefix != nil && matches(patterns, *prefix)
			}
		}
		if met {
			return true
		}
	}
	return false
}

// wildcard matches value against an IAM pattern, whose * also crosses slashes.
func wildcard(pattern, value string) bool {
	parts := strings.Split(pattern, "*")
	if !strings.HasPrefix(value, parts[0]) {
		return false
	}
	value = value[len(parts[0]):]
	for i, part := range parts[1:] {
		if i == len(parts)-2 {
			return strings.HasSuffix(value, part)
		}
		at := strings.Index(value, part)
		if at < 0 {
			return false
		}
		value = value[at+len(part):]
	}
	return value == ""
}

// A workspace's jobs key does with its disks' snapshots everything their Jobs
// need, and nothing with another workspace's. Its Postgres key does nothing
// with any.
func TestWorkspacePolicyReachesItsOwnSnapshotsAlone(t *testing.T) {
	jobs, postgres := readPolicy(t, jobsPolicyPath), readPolicy(t, postgresPolicyPath)
	allows := func(action, resource string, prefix *string) bool {
		t.Helper()
		if policyAllows(t, postgres, policyWorkspace, action, resource, prefix) {
			t.Errorf("the Postgres key is allowed %s of %s", action, resource)
		}
		return policyAllows(t, jobs, policyJobsUser, action, resource, prefix)
	}
	store := Store{Bucket: policyBucket, Prefix: policyPrefix}
	bucket := "arn:aws:s3:::" + policyBucket
	object := func(workspace string) string {
		return bucket + "/" + store.join(DiskPrefix(workspace, "web")+"2026-12-26T02:00:00Z"+SnapshotSuffix)
	}
	objectActions := []string{"s3:GetObject", "s3:PutObject", "s3:DeleteObject", "s3:AbortMultipartUpload", "s3:ListMultipartUploadParts"}
	for _, action := range objectActions {
		if !allows(action, object(policyWorkspace), nil) {
			t.Errorf("%s of the workspace's own snapshot is refused", action)
		}
		for what, resource := range map[string]string{
			"another workspace's snapshot":        object(policyOther),
			"a workspace with the same start":     object(policyWorkspace + "0"),
			"an object beside the workspaces":     bucket + "/" + policyPrefix + "/x",
			"an object outside the disk prefix":   bucket + "/" + policyWorkspace + "/web/x",
			"a snapshot's key in another bucket":  strings.Replace(object(policyWorkspace), policyBucket, "bex-tfstate", 1),
			"the bucket itself, as if an object":  bucket,
			"every object of the bucket, by name": bucket + "/*",
		} {
			if allows(action, resource, nil) {
				t.Errorf("%s of %s is allowed", action, what)
			}
		}
	}

	own, other := store.join(DiskPrefix(policyWorkspace, "web")), store.join(DiskPrefix(policyOther, "web"))
	if !allows("s3:ListBucket", bucket, &own) {
		t.Error("listing the workspace's own snapshots is refused")
	}
	empty, every := "", policyPrefix+"/"
	for what, prefix := range map[string]*string{
		"no prefix": nil, "an empty prefix": &empty, "every workspace's prefix": &every, "another workspace's prefix": &other,
	} {
		if allows("s3:ListBucket", bucket, prefix) {
			t.Errorf("listing with %s is allowed", what)
		}
	}
	for _, action := range []string{"s3:DeleteBucket", "s3:PutBucketPolicy", "s3:ListBucketVersions", "s3:GetObjectVersion", "s3:PutObjectAcl"} {
		if allows(action, bucket, &own) || allows(action, object(policyWorkspace), nil) {
			t.Errorf("%s is allowed", action)
		}
	}
}
