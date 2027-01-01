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

package dbrole

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/twofactor"
)

// notTheS3Gateways are the methods of the gateway's store interfaces that only
// bex-api calls: Render's routes, the dashboard's key page and the sweeper.
var notTheS3Gateways = map[string]bool{
	"SetObjectBucketPublic": true, "GetObjectBucketByID": true, "ListObjectStorageUsage": true,
	"CreateObjectAccessKey": true, "ListObjectAccessKeys": true, "RevokeObjectAccessKey": true, "DeleteObjectAccessKey": true,
	"DeleteObjectAccessKeysOf": true, "DeleteObjectAccessKeysOfWorkspace": true, "DeleteEndedObjectAccessKeys": true,
}

// The S3 gateway's login runs every query the gateway makes, holds no privilege
// that none of them needs, and is refused the rest by Postgres (ADR112 D3).
func TestTheS3GatewaysLoginHoldsWhatItNeedsAndNothingMore(t *testing.T) {
	ctx := context.Background()
	role, admin, scoped := login(t, S3Gateway)
	owner, st := store.NewPGStore(admin), store.NewPGStore(scoped)
	tenant, err := owner.CreateTenant(ctx, "s3gw-login", store.PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	ws, org := tenant.ID, ids.New(ids.Organization)
	must(t, admin, `INSERT INTO organizations (id, name, primary_workspace_id, require_two_factor) VALUES ($1, 'login', $2, true)`, org, ws)
	must(t, admin, `UPDATE tenants SET organization_id = $1 WHERE id = $2`, org, ws)
	key, err := owner.CreateObjectAccessKey(ctx, store.ObjectAccessKey{ID: ids.New(ids.ObjectAccessKey), WorkspaceID: ws, CreatedBy: "usr-a", Name: "k", Permission: objectstorage.KeyPermissionReadWrite}, 5, 5)
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range []string{key.CreatedBy, "usr-another-admin"} {
		if err := owner.AddMember(ctx, member, ws, "admin"); err != nil {
			t.Fatal(err)
		}
	}
	if err := owner.UpdateMemberRole(ctx, ws, key.CreatedBy, "viewer"); err != nil {
		t.Fatal(err)
	}
	region := string(objectstorage.Oregon)
	now := time.Now().UTC()

	runs, receipts := 0, 0
	audited := func() core.AuditEvent {
		return core.AuditEvent{Caller: key.ID, CallerMethod: core.MethodS3Key, Verb: objectstorage.AuditVerbPutObject,
			Resource: core.WorkspaceObject(ws), Target: core.ObjectTarget("b", "k"), Outcome: core.AuditAllowed, At: now}
	}
	steps := func() []step {
		runs++
		var b store.ObjectBucket
		upload := store.ObjectMultipartUpload{ID: ids.New(ids.ObjectMultipartUpload), WorkspaceID: ws, Region: region, Key: "big", WasabiUploadID: "w", CreatedBy: key.ID}
		usage := func(kind string) error {
			receipts++
			return st.AddObjectStorageUsage(ctx, fmt.Sprintf("batch-%d", receipts), []store.ObjectStorageUsageDelta{{WorkspaceID: ws, Kind: kind, Window: now, Quantity: 1}})
		}
		deletes := func(empty bool) error {
			deleted, err := st.DeleteObjectBucketIfEmpty(ctx, ws, b.ID, func(context.Context) (bool, error) { return empty, nil })
			if err == nil && deleted != empty {
				err = fmt.Errorf("deleted = %t, want %t", deleted, empty)
			}
			return err
		}
		return []step{
			{"CheckMigrated", func() error { return store.CheckMigrated(ctx, scoped) }},
			// A request: its key, the login requirements, the billing state and the
			// audit row, which core logs and drops when the database refuses it.
			{"GetObjectAccessKey", func() error { _, err := st.GetObjectAccessKey(ctx, key.ID); return err }},
			{"TouchObjectAccessKey", func() error { return st.TouchObjectAccessKey(ctx, key.ID, now) }},
			{"MarkObjectAccessKeyBroken", func() error { return st.MarkObjectAccessKeyBroken(ctx, key.ID) }},
			{"LoginRequirements", func() error {
				got, err := st.LoginRequirements(ctx, ws)
				if err == nil && got.Organization.ID != org {
					err = fmt.Errorf("the organization is %q", got.Organization.ID)
				}
				return err
			}},
			{"OrganizationLoginRequirements", func() error { _, err := st.OrganizationLoginRequirements(ctx, org); return err }},
			{"AnyRoleQueued", func() error {
				queued, err := st.AnyRoleQueued(ctx)
				if err == nil && !queued {
					err = errors.New("the queued role is not seen")
				}
				return err
			}},
			{"QueuedRole", func() error {
				role, queued, err := st.QueuedRole(ctx, ws, key.CreatedBy)
				if err == nil && (role != "viewer" || !queued) {
					err = fmt.Errorf("role %q, queued %t, want the queued viewer", role, queued)
				}
				return err
			}},
			{"CheckBillingMutationAllowed", func() error { return st.CheckBillingMutationAllowed(ctx, ws) }},
			{"Record", func() error { return st.Record(ctx, audited()) }},
			{"RecordAll", func() error { return st.RecordAll(ctx, []core.AuditEvent{audited(), audited()}) }},
			// Buckets.
			{"CreateObjectBucket", func() (err error) {
				b, err = st.CreateObjectBucket(ctx, store.ObjectBucket{WorkspaceID: ws, Name: fmt.Sprintf("bucket-%d", runs), Region: region}, 1000)
				return err
			}},
			{"EnsureSystemObjectBucket", func() error {
				_, err := st.EnsureSystemObjectBucket(ctx, ws, fmt.Sprintf("system-%d", runs), region)
				return err
			}},
			{"GetObjectBucket", func() error { _, err := st.GetObjectBucket(ctx, ws, b.Name); return err }},
			{"ListObjectBucketSummaries", func() error { _, err := st.ListObjectBucketSummaries(ctx, ws); return err }},
			{"CheckObjectBucketWritable", func() error { return st.CheckObjectBucketWritable(ctx, ws, b.ID) }},
			{"ConfirmObjectBucketLive", func() error { return st.ConfirmObjectBucketLive(ctx, ws, b.ID) }},
			{"SetObjectBucketCORS", func() error { return st.SetObjectBucketCORS(ctx, ws, b.ID, json.RawMessage(`[]`)) }},
			{"SetObjectBucketLifecycle", func() error { return st.SetObjectBucketLifecycle(ctx, ws, b.ID, json.RawMessage(`[]`)) }},
			// The quota and the meters, the second write onto the first one's row.
			{"AddObjectStorageWrite", func() error { return st.AddObjectStorageWrite(ctx, ws, region, 1, 1) }},
			{"AddObjectStorageWrite", func() error { return st.AddObjectStorageWrite(ctx, ws, region, 1, 1) }},
			{"ObjectStorageWriteTotals", func() error { _, _, err := st.ObjectStorageWriteTotals(ctx, ws, region); return err }},
			{"ObjectStorageUsageTotals", func() error { _, _, err := st.ObjectStorageUsageTotals(ctx, ws, region); return err }},
			{"ObjectStorageWorkspaceEgressSince", func() error { _, err := st.ObjectStorageWorkspaceEgressSince(ctx, ws, now); return err }},
			{"AddObjectStorageUsage", func() error { return usage(store.UsageKindEgressBytes) }},
			{"AddObjectStorageUsage", func() error { return usage(store.UsageKindEgressBytes) }},
			{"AddObjectStorageUsage", func() error { return usage(store.UsageKindObjectStorageIngressBytes) }},
			// A multipart upload.
			{"CreateObjectMultipartUpload", func() error {
				upload.BucketID = b.ID
				_, err := st.CreateObjectMultipartUpload(ctx, upload, 1000)
				return err
			}},
			{"UpsertObjectMultipartPart", func() error { return st.UpsertObjectMultipartPart(ctx, upload.ID, 1, 5, "a") }},
			{"UpsertObjectMultipartPart", func() error { return st.UpsertObjectMultipartPart(ctx, upload.ID, 1, 6, "b") }},
			{"GetObjectMultipartUpload", func() error { _, err := st.GetObjectMultipartUpload(ctx, ws, upload.ID); return err }},
			{"ListObjectMultipartUploads", func() error {
				_, err := st.ListObjectMultipartUploads(ctx, ws, b.ID, "", "", "", 10)
				return err
			}},
			{"ListObjectMultipartParts", func() error { _, err := st.ListObjectMultipartParts(ctx, upload.ID, 0, 10); return err }},
			{"ObjectMultipartUploadBytes", func() error { _, err := st.ObjectMultipartUploadBytes(ctx, upload.ID, 2); return err }},
			{"OpenMultipartBytes", func() error { _, err := st.OpenMultipartBytes(ctx, ws, region); return err }},
			{"DeleteObjectMultipartUpload", func() error { return st.DeleteObjectMultipartUpload(ctx, upload.ID) }},
			// A bucket with an object left stays; an empty one goes with its usage.
			{"DeleteObjectBucketIfEmpty", func() error { return deletes(false) }},
			{"DeleteObjectBucketIfEmpty", func() error { return deletes(true) }},
		}
	}
	allowsEachStepAndNeedsEachGrant(t, role, admin, scoped, steps)
	coversEveryMethod(t, steps(), notTheS3Gateways,
		reflect.TypeFor[objectstorage.Repository](), reflect.TypeFor[objectstorage.WriteCounter](), reflect.TypeFor[objectstorage.EgressReader](),
		reflect.TypeFor[objectstorage.MultipartBytes](), reflect.TypeFor[objectstorage.MultipartRepository](), reflect.TypeFor[objectstorage.UsageSink](),
		reflect.TypeFor[objectstorage.AccessKeyRepository](), reflect.TypeFor[twofactor.Settings](), reflect.TypeFor[core.BillingMutationGate](),
		reflect.TypeFor[core.AuditBatchSink](), reflect.TypeFor[core.RoleQueue]())

	refusesTheRest(t, scoped,
		`UPDATE apps SET image = image`, `INSERT INTO tenants (id, name, plan) VALUES ('tea-x', 'x', 'pro')`, `DELETE FROM tenants`,
		`UPDATE tenant_members SET role = 'admin'`, `SELECT created_by FROM tenant_members`, `DELETE FROM tenant_members`,
		`SELECT role FROM membership_role_reconciliations`, `SELECT last_error FROM membership_role_reconciliations`,
		`DELETE FROM membership_role_reconciliations`, `SELECT billing_email FROM tenants`,
		`UPDATE object_access_keys SET permission = 'readwrite'`, `UPDATE object_access_keys SET workspace_id = workspace_id`,
		`INSERT INTO object_access_keys (id) VALUES ('x')`, `UPDATE object_buckets SET public = true`, `UPDATE object_buckets SET workspace_id = workspace_id`,
		`UPDATE usage_hourly SET billing_export_state = 'exported'`, `DELETE FROM usage_hourly`, `SELECT 1 FROM audit_events`, `DELETE FROM audit_events`,
		`SELECT 1 FROM agent_sessions`, `SELECT 1 FROM deploys`, `SELECT 1 FROM registry_credentials`, `SELECT invoice_id FROM billing_lifecycles`,
		`CREATE TABLE mine (id int)`)
	var recorded int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE caller = $1`, key.ID).Scan(&recorded); err != nil || recorded == 0 {
		t.Errorf("%d audit rows, %v: the rows the gateway writes did not land", recorded, err)
	}
	if _, err := st.GetObjectAccessKey(ctx, "s3k-none"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("an unknown key = %v, want not found", err)
	}
}
