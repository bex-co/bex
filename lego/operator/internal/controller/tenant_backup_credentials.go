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
package controller

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	iamtypes "github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/prometheus/client_golang/prometheus"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	tenantBackupMinterName = "bex-tenant-backup-minter"
	tenantBackupOwner      = "app.bex.co/backup-credential-workspace"
	tenantBackupRotate     = "app.bex.co/rotate-backup-credential"
	tenantBackupEmergency  = "app.bex.co/emergency-backup-credential"
	// tenantBackupUser names the IAM user whose key a projected Secret holds, and
	// that key's id, so that it goes stale when anything else writes the key.
	// scripts/backup-s3-credentials.sh reads it before it narrows a policy.
	tenantBackupUser = "app.bex.co/backup-credential-user"
	backupAccessKey  = "AWS_ACCESS_KEY_ID"
	backupSecretKey  = "AWS_SECRET_ACCESS_KEY"

	tenantBackupRotation = 90 * 24 * time.Hour
	tenantBackupOverlap  = time.Hour
)

// TenantExportSecretName is the Secret a workspace's logical exports sign with
// where each workspace has its own keys. The Secret its ObjectStore names is
// Barman's alone, and its key reaches the Postgres archives alone.
const TenantExportSecretName = "bex-db-export-s3"

// tenantBackupPolicies are the managed policies of a workspace's two keys.
type tenantBackupPolicies struct {
	// postgres is the policy of the key Barman archives with.
	postgres string
	// jobs is the policy of the key that Key Value backups, disk snapshots and
	// logical exports sign with. While the minter Secret names none, one key,
	// with the postgres policy, serves them all.
	jobs string
}

// backupJobsUser is the IAM user of a workspace's jobs key: its id without the
// first letter. The user's name is the only variable Wasabi puts in a policy,
// so this name lets infra/wasabi/tenant-backup-jobs-policy.json spell the
// workspace's prefixes as t${aws:username}, and no object has to move.
func backupJobsUser(workspace string) string { return strings.TrimPrefix(workspace, "t") }

// backupUserOf is the workspace an IAM user belongs to and the policy it holds,
// "" for a jobs user while there is no jobs policy. ok is false for a user that
// is no workspace's.
func (p tenantBackupPolicies) backupUserOf(name string) (workspace string, user backupIAMUser, ok bool) {
	if workspace = "t" + name; canonicalWorkspace.MatchString(workspace) {
		return workspace, backupIAMUser{name: name, policy: p.jobs}, true
	}
	return name, backupIAMUser{name: name, policy: p.postgres}, canonicalWorkspace.MatchString(name)
}

// backupIAMUser is one IAM user of a workspace: its name, the policy it holds,
// and the projected Secrets its key goes into.
type backupIAMUser struct {
	name, policy string
	secrets      []corev1.Secret
}

// workspaceUsers splits a workspace's projected Secrets between its users.
func (r *TenantBackupCredentials) workspaceUsers(workspace string, secrets []corev1.Secret, policies tenantBackupPolicies) []backupIAMUser {
	postgres := backupIAMUser{name: workspace, policy: policies.postgres}
	if policies.jobs == "" {
		postgres.secrets = secrets
		return []backupIAMUser{postgres}
	}
	jobs := backupIAMUser{name: backupJobsUser(workspace), policy: policies.jobs}
	for _, secret := range secrets {
		if secret.Name == r.PostgresSecret {
			postgres.secrets = append(postgres.secrets, secret)
		} else {
			jobs.secrets = append(jobs.secrets, secret)
		}
	}
	return []backupIAMUser{postgres, jobs}
}

// backupKey is the credential a datastore's projected backup Secret holds.
type backupKey int

const (
	// backupKeyShared is the platform's shared credential for the datastore
	// type: copied in where workspace keys are not required, or left from
	// before they were until the minter replaces it.
	backupKeyShared backupKey = iota
	// backupKeyWorkspace is the workspace's own key from TenantBackupCredentials.
	backupKeyWorkspace
	// backupKeyPending is no key yet: the datastore's backups wait for the
	// workspace's own.
	backupKeyPending
)

const (
	conditionWorkspaceBackupCredential = "WorkspaceBackupCredential"
	reasonWorkspaceKeyPending          = "WorkspaceKeyPending"
)

// backupKeyRequeue paces a datastore or a disk's cleanup waiting for its workspace key. Each pass
// kicks the minter again, so a dropped kick costs one interval.
const backupKeyRequeue = 5 * time.Second

func backupCredentialCondition(key backupKey, generation int64) metav1.Condition {
	condition := metav1.Condition{
		Type: conditionWorkspaceBackupCredential, ObservedGeneration: generation,
		Status: metav1.ConditionFalse, Reason: "SharedBackupStore",
		Message: "Backups use the shared credential for this datastore type",
	}
	switch key {
	case backupKeyWorkspace:
		condition.Status = metav1.ConditionTrue
		condition.Reason = "WorkspaceScoped"
		condition.Message = "Backups use this workspace's credential"
	case backupKeyPending:
		condition.Reason = reasonWorkspaceKeyPending
		condition.Message = "Backups wait for this workspace's credential"
	}
	return condition
}

// TenantBackupCredentials mints each workspace's backup key into the
// datastore and disk snapshot Secrets projected in its namespace. It passes
// over every workspace once a minute, and over one workspace at once when a
// datastore or disk waiting for its key kicks it. Without the named minter
// Secret it does nothing. IAM requests are kept out of datastore provisioning.
type TenantBackupCredentials struct {
	Client client.Client
	// PostgresSecret and KeyValueSecret are the datastores' Secrets. Logical
	// exports have TenantExportSecretName beside them.
	PostgresSecret string
	KeyValueSecret string
	// DiskSecret is the disk snapshot credential, or "" where disk Jobs hold
	// the shared one (BEX_DISK_SNAPSHOT_KEYS unset): the minter then leaves
	// that Secret alone.
	DiskSecret string
	// Apps lists Apps for the census: the manager's cached client. Only a
	// minter with a DiskSecret reads them.
	Apps client.Reader

	kicksOnce sync.Once
	kicks     chan string
	// iamHTTP replaces the IAM transport in tests; nil is the SDK's own.
	iamHTTP iam.HTTPClient
	// diskWaits is which workspaces with a disk have no key of their own yet,
	// for bex_disk_snapshot_key_pending_seconds.
	diskWaits keyWaits
}

func (r *TenantBackupCredentials) NeedLeaderElection() bool { return true }

func (r *TenantBackupCredentials) kickQueue() chan string {
	r.kicksOnce.Do(func() { r.kicks = make(chan string, 64) })
	return r.kicks
}

// Kick asks for the workspace's key now instead of at the next minute's pass.
// It never blocks: a kick that finds the queue full is dropped, and the
// waiting datastore's or disk's next pass kicks again.
func (r *TenantBackupCredentials) Kick(workspace string) {
	select {
	case r.kickQueue() <- workspace:
	default:
	}
}

func (r *TenantBackupCredentials) Start(ctx context.Context) error {
	log := logf.Log.WithName("tenant-backup-credentials")
	kicks := r.kickQueue()
	nextSweep := time.Time{}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	var kicked map[string]bool
	for {
		now := time.Now()
		sweep := kicked == nil && !now.Before(nextSweep)
		if err := r.reconcile(ctx, now, sweep, kicked); err != nil {
			log.Error(err, "reconciling tenant backup credentials")
		} else if sweep {
			nextSweep = now.Add(time.Hour)
		}
		kicked = nil
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		case workspace := <-kicks:
			kicked = map[string]bool{workspace: true}
			for len(kicks) > 0 {
				kicked[<-kicks] = true
			}
		}
	}
}

// errNoMinter is a minter Secret that does not exist.
var errNoMinter = errors.New("minter Secret not found")

// minterIdentity reads the minter Secret: errNoMinter when it does not
// exist, another error when it cannot be read or cannot mint.
func (r *TenantBackupCredentials) minterIdentity(ctx context.Context) (*iam.Client, tenantBackupPolicies, error) {
	identity, secret, err := readWasabiMinter(ctx, r.Client, tenantBackupMinterName, r.iamHTTP)
	if err != nil {
		return nil, tenantBackupPolicies{}, err
	}
	return identity, tenantBackupPolicies{
		postgres: string(secret.Data[minterPolicyKey]), jobs: string(secret.Data[minterJobsPolicyKey]),
	}, nil
}

const (
	// minterPolicyKey is the managed policy every minter Secret names.
	minterPolicyKey = "POLICY_ARN"
	// minterJobsPolicyKey is the jobs policy the tenant backup minter's names.
	minterJobsPolicyKey = "JOBS_POLICY_ARN"
)

// wasabiMinter reads the bex-system minter Secret called name: an IAM client
// holding its key and the one managed policy it attaches. errNoMinter when the
// Secret does not exist, another error when it cannot be read or cannot mint.
func wasabiMinter(ctx context.Context, cl client.Client, name string, httpClient iam.HTTPClient) (*iam.Client, string, error) {
	identity, secret, err := readWasabiMinter(ctx, cl, name, httpClient)
	if err != nil {
		return nil, "", err
	}
	return identity, string(secret.Data[minterPolicyKey]), nil
}

// readWasabiMinter is wasabiMinter for a Secret that names more than one policy.
func readWasabiMinter(ctx context.Context, cl client.Client, name string, httpClient iam.HTTPClient) (*iam.Client, *corev1.Secret, error) {
	var minter corev1.Secret
	err := cl.Get(ctx, client.ObjectKey{Namespace: "bex-system", Name: name}, &minter)
	if apierrors.IsNotFound(err) {
		return nil, nil, errNoMinter
	}
	if err != nil {
		return nil, nil, err
	}
	endpoint, arn := string(minter.Data["IAM_ENDPOINT"]), string(minter.Data[minterPolicyKey])
	access, key := string(minter.Data[backupAccessKey]), string(minter.Data[backupSecretKey])
	if endpoint != "https://iam.wasabisys.com" || arn == "" || access == "" || key == "" {
		return nil, nil, fmt.Errorf("%s Secret is incomplete or uses an unexpected IAM endpoint", name)
	}
	return iam.New(iam.Options{
		Region: "us-east-1", BaseEndpoint: &endpoint, HTTPClient: httpClient,
		Credentials: credentials.NewStaticCredentialsProvider(access, key, ""),
	}), &minter, nil
}

// reconcile passes over every workspace, or only the kicked ones when kicked
// is not nil. A kicked pass lists nothing: a kick comes from the projection of
// a datastore's or a disk's credential, and reconcileWorkspace mints only into the
// projected Secrets it finds. Start never sweeps on one: its census is partial.
func (r *TenantBackupCredentials) reconcile(ctx context.Context, now time.Time, sweep bool, kicked map[string]bool) error {
	identity, policies, err := r.minterIdentity(ctx)
	if errors.Is(err, errNoMinter) {
		return nil
	}
	if err != nil {
		return err
	}
	desired := make(map[string][]string, len(kicked))
	if kicked == nil {
		if desired, err = r.desiredNamespaces(ctx); err != nil {
			return err
		}
	} else {
		for workspace := range kicked {
			if canonicalWorkspace.MatchString(workspace) {
				desired[workspace] = r.secretNames()
			}
		}
	}

	var failures []error
	for workspace, names := range desired {
		workspaceCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := r.reconcileWorkspace(workspaceCtx, identity, policies, workspace, names, now)
		cancel()
		if err != nil {
			failures = append(failures, fmt.Errorf("workspace backup key: %w", err))
		}
	}
	if kicked == nil && r.DiskSecret != "" {
		failures = append(failures, r.recordDiskWaits(ctx, desired, now))
	}
	if sweep {
		failures = append(failures, r.removeOrphanUsers(ctx, identity, policies, desired))
	}
	return errors.Join(failures...)
}

// secretNames are the Secrets a workspace's keys go into, "" for one this
// minter does not serve.
func (r *TenantBackupCredentials) secretNames() []string {
	return []string{r.PostgresSecret, TenantExportSecretName, r.KeyValueSecret, r.DiskSecret}
}

// recordDiskWaits notes, after a pass over every workspace, those with a disk
// whose snapshot Secret does not hold the workspace's own key.
func (r *TenantBackupCredentials) recordDiskWaits(ctx context.Context, desired map[string][]string, now time.Time) error {
	held := make(map[string]bool)
	for workspace, names := range desired {
		if !slices.Contains(names, r.DiskSecret) {
			continue
		}
		var secret corev1.Secret
		switch err := r.Client.Get(ctx, client.ObjectKey{Namespace: workspace, Name: r.DiskSecret}, &secret); {
		case apierrors.IsNotFound(err):
			continue // the first pass over the disk makes it, and nothing needs the key before
		case err != nil:
			return err
		}
		held[workspace] = secret.Annotations[tenantBackupOwner] == workspace && holdsS3Key(&secret)
	}
	r.diskWaits.record(held, now)
	return nil
}

func (r *TenantBackupCredentials) desiredNamespaces(ctx context.Context) (map[string][]string, error) {
	var databases appv1alpha1.DatabaseList
	var keyvalues appv1alpha1.KeyValueList
	if err := r.Client.List(ctx, &databases); err != nil {
		return nil, err
	}
	if err := r.Client.List(ctx, &keyvalues); err != nil {
		return nil, err
	}
	desired := make(map[string][]string)
	add := func(namespace, name string) {
		if !canonicalWorkspace.MatchString(namespace) {
			return
		}
		if _, ok := desired[namespace]; !ok {
			desired[namespace] = nil
		}
		if name != "" && !slices.Contains(desired[namespace], name) {
			desired[namespace] = append(desired[namespace], name)
		}
	}
	for _, db := range databases.Items {
		add(db.Namespace, r.PostgresSecret)
		add(db.Namespace, TenantExportSecretName)
	}
	for _, kv := range keyvalues.Items {
		add(kv.Namespace, r.KeyValueSecret)
	}
	if r.DiskSecret == "" {
		return desired, nil
	}
	var apps appv1alpha1.AppList
	if err := r.Apps.List(ctx, &apps); err != nil {
		return nil, err
	}
	for i := range apps.Items {
		if needsDiskSnapshotKey(&apps.Items[i]) {
			add(apps.Items[i].Namespace, r.DiskSecret)
		}
	}
	return desired, nil
}

// needsDiskSnapshotKey reports an App whose disk has snapshots to take, to
// restore or still to delete: the last ones go with the disk or the App, and
// the Job that deletes them signs with the key too.
func needsDiskSnapshotKey(app *appv1alpha1.App) bool {
	return app.Spec.Disk != nil || app.Annotations[annotDiskSnapshots] != ""
}

func (r *TenantBackupCredentials) reconcileWorkspace(
	ctx context.Context, identity *iam.Client, policies tenantBackupPolicies, workspace string, names []string, now time.Time,
) error {
	secrets, err := r.projectedSecrets(ctx, workspace, names)
	if err != nil || len(secrets) == 0 {
		return err
	}
	var namespace corev1.Namespace
	if err := r.Client.Get(ctx, client.ObjectKey{Name: workspace}, &namespace); err != nil {
		return err
	}
	if !namespace.DeletionTimestamp.IsZero() {
		return nil
	}
	var failures []error
	for _, user := range r.workspaceUsers(workspace, secrets, policies) {
		if len(user.secrets) > 0 {
			failures = append(failures, r.reconcileUser(ctx, identity, user, workspace, namespace.Annotations[tenantBackupRotate], now))
		}
	}
	return errors.Join(failures...)
}

// reconcileUser makes the user's Secrets hold one active key of its own, and
// rotates that key.
func (r *TenantBackupCredentials) reconcileUser(
	ctx context.Context, identity *iam.Client, iamUser backupIAMUser, workspace, rotation string, now time.Time,
) error {
	user, secrets := aws.String(iamUser.name), iamUser.secrets
	keys, err := ensureWorkspaceIAMUser(ctx, identity, user, iamUser.policy)
	if err != nil {
		return err
	}
	current, material := existingBackupKey(keys, secrets, rotation)
	if current != nil && current.CreateDate == nil {
		return errors.New("workspace access key metadata has no creation time")
	}
	if current != nil {
		id := aws.ToString(current.AccessKeyId)
		emergency := slices.ContainsFunc(secrets, func(secret corev1.Secret) bool {
			return string(secret.Data[backupAccessKey]) == id && secret.Annotations[tenantBackupEmergency] == id
		})
		if err := r.projectKey(ctx, iamUser, id, material, rotation, emergency); err != nil {
			return err
		}
		if len(keys) == 2 && emergency {
			return deleteOtherAccessKeys(ctx, identity, user, keys, id)
		}
		if len(keys) == 2 && now.Sub(*current.CreateDate) >= tenantBackupOverlap {
			inFlight, err := r.backupInFlight(ctx, workspace)
			if err != nil {
				return err
			}
			if !inFlight {
				return deleteOtherAccessKeys(ctx, identity, user, keys, aws.ToString(current.AccessKeyId))
			}
		}
		if now.Sub(*current.CreateDate) < tenantBackupRotation || len(keys) == 2 {
			return nil
		}
	} else if len(keys) == 2 {
		// Rotation was requested or both local copies were lost. Free one slot,
		// preserving a key still referenced by a copy until its successor is in
		// place. If the copies disagree, repair them on a fresh observation first.
		keep, material := existingBackupKey(keys, secrets, "")
		if keep != nil {
			if err := r.projectKey(ctx, iamUser, aws.ToString(keep.AccessKeyId), material, "", false); err != nil {
				return err
			}
		}
		if keep == nil {
			keep = &keys[0]
		}
		if err := deleteOtherAccessKeys(ctx, identity, user, keys, aws.ToString(keep.AccessKeyId)); err != nil {
			return err
		}
		keys = []iamtypes.AccessKeyMetadata{*keep}
	}

	created, err := identity.CreateAccessKey(ctx, &iam.CreateAccessKeyInput{UserName: user})
	if err != nil {
		return err
	}
	if created.AccessKey == nil {
		return errors.New("IAM did not return an access key")
	}
	emergency := current == nil && len(keys) > 0
	if err := r.projectKey(ctx, iamUser, aws.ToString(created.AccessKey.AccessKeyId),
		aws.ToString(created.AccessKey.SecretAccessKey), rotation, emergency); err != nil {
		// A timeout can hide a successful Secret update. Leave both IAM keys
		// valid; the next pass compares the published copy against the IAM list.
		return err
	}
	if emergency {
		return deleteOtherAccessKeys(ctx, identity, user, keys, aws.ToString(created.AccessKey.AccessKeyId))
	}
	return nil
}

func ensureWorkspaceIAMUser(ctx context.Context, identity *iam.Client, user *string, arn string) ([]iamtypes.AccessKeyMetadata, error) {
	current, err := identity.ListAccessKeys(ctx, &iam.ListAccessKeysInput{UserName: user})
	if _, missing := errors.AsType[*iamtypes.NoSuchEntityException](err); missing {
		if _, err := identity.CreateUser(ctx, &iam.CreateUserInput{UserName: user}); err != nil {
			return nil, err
		}
		current = &iam.ListAccessKeysOutput{}
	} else if err != nil {
		return nil, err
	}
	return current.AccessKeyMetadata, ensureIAMPolicyAttached(ctx, identity, user, arn)
}

func (r *TenantBackupCredentials) projectedSecrets(ctx context.Context, namespace string, names []string) ([]corev1.Secret, error) {
	var secrets []corev1.Secret
	for _, name := range names {
		if name == "" {
			continue
		}
		var secret corev1.Secret
		err := r.Client.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, &secret)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if secret.Labels[execution.LabelProtectedFromTenantMount] == execution.ProtectedFromTenantMount {
			secrets = append(secrets, secret)
		}
	}
	return secrets, nil
}

// An empty rotation marker allows recovery from any published key. A marker in
// a namespace selects copies that have already applied that rotation request.
func existingBackupKey(keys []iamtypes.AccessKeyMetadata, secrets []corev1.Secret, rotation string) (*iamtypes.AccessKeyMetadata, string) {
	var current *iamtypes.AccessKeyMetadata
	var material string
	for i := range keys {
		key := &keys[i]
		if key.Status != iamtypes.StatusTypeActive {
			continue
		}
		for _, secret := range secrets {
			if secret.Annotations[tenantBackupOwner] != secret.Namespace ||
				(rotation != "" && secret.Annotations[tenantBackupRotate] != rotation) ||
				string(secret.Data[backupAccessKey]) != aws.ToString(key.AccessKeyId) || len(secret.Data[backupSecretKey]) == 0 {
				continue
			}
			if current == nil || aws.ToTime(key.CreateDate).After(aws.ToTime(current.CreateDate)) {
				current, material = key, string(secret.Data[backupSecretKey])
			}
		}
	}
	return current, material
}

func (r *TenantBackupCredentials) projectKey(ctx context.Context, user backupIAMUser, id, material, rotation string, emergency bool) error {
	if id == "" || material == "" {
		return errors.New("cannot project an incomplete backup credential")
	}
	holder, emergencyKey := user.name+"/"+id, ""
	if emergency {
		emergencyKey = id
	}
	for i := range user.secrets {
		secret := &user.secrets[i]
		if secret.Annotations[tenantBackupOwner] == secret.Namespace &&
			secret.Annotations[tenantBackupUser] == holder &&
			secret.Annotations[tenantBackupRotate] == rotation &&
			secret.Annotations[tenantBackupEmergency] == emergencyKey &&
			string(secret.Data[backupAccessKey]) == id && string(secret.Data[backupSecretKey]) == material {
			continue
		}
		if secret.Annotations == nil {
			secret.Annotations = make(map[string]string)
		}
		secret.Annotations[tenantBackupOwner] = secret.Namespace
		secret.Annotations[tenantBackupUser] = holder
		secret.Annotations[tenantBackupRotate] = rotation
		secret.Annotations[tenantBackupEmergency] = emergencyKey
		delete(secret.Annotations, "kubectl.kubernetes.io/last-applied-configuration")
		if secret.Data == nil {
			secret.Data = make(map[string][]byte)
		}
		secret.Data[backupAccessKey] = []byte(id)
		secret.Data[backupSecretKey] = []byte(material)
		if err := r.Client.Update(ctx, secret); err != nil {
			return err
		}
	}
	return nil
}

func ensureIAMPolicyAttached(ctx context.Context, identity *iam.Client, user *string, arn string) error {
	policies, err := identity.ListAttachedUserPolicies(ctx, &iam.ListAttachedUserPoliciesInput{UserName: user})
	if err != nil {
		return err
	}
	if len(policies.AttachedPolicies) == 1 && aws.ToString(policies.AttachedPolicies[0].PolicyArn) == arn {
		return nil
	}
	if len(policies.AttachedPolicies) != 0 {
		return errors.New("workspace IAM user has unexpected attached policies")
	}
	_, err = identity.AttachUserPolicy(ctx, &iam.AttachUserPolicyInput{UserName: user, PolicyArn: &arn})
	return err
}

func deleteOtherAccessKeys(ctx context.Context, identity *iam.Client, user *string, keys []iamtypes.AccessKeyMetadata, keep string) error {
	for _, key := range keys {
		if aws.ToString(key.AccessKeyId) == keep {
			continue
		}
		_, err := identity.DeleteAccessKey(ctx, &iam.DeleteAccessKeyInput{UserName: user, AccessKeyId: key.AccessKeyId})
		if _, missing := errors.AsType[*iamtypes.NoSuchEntityException](err); err != nil && !missing {
			return err
		}
	}
	return nil
}

// backupInFlight reports a run that started with whatever key its workspace
// held then and may still sign with it.
func (r *TenantBackupCredentials) backupInFlight(ctx context.Context, namespace string) (bool, error) {
	if inFlight, err := r.postgresBackupInFlight(ctx, namespace); inFlight || err != nil {
		return inFlight, err
	}
	if r.DiskSecret == "" {
		return false, nil
	}
	var jobs batchv1.JobList
	if err := r.Client.List(ctx, &jobs, client.InNamespace(namespace)); err != nil {
		return false, err
	}
	// Backup and restore Jobs share one component label.
	return slices.ContainsFunc(jobs.Items, func(job batchv1.Job) bool {
		component := job.Labels[execution.LabelComponent]
		return (component == diskBackupComponent || component == diskPurgeComponent) && !execution.JobFinished(&job)
	}), nil
}

func (r *TenantBackupCredentials) postgresBackupInFlight(ctx context.Context, namespace string) (bool, error) {
	backups := &unstructured.UnstructuredList{}
	backups.SetGroupVersionKind(cnpgBackupGVK.GroupVersion().WithKind("BackupList"))
	if err := r.Client.List(ctx, backups, client.InNamespace(namespace)); err != nil {
		return false, err
	}
	for i := range backups.Items {
		if _, _, terminal := terminalBackupSummary(&backups.Items[i]); !terminal {
			return true, nil
		}
	}
	// A PITR restore can read with its original credentials for as long as a
	// base backup writes with them. Retain the older key for both operations.
	var databases appv1alpha1.DatabaseList
	if err := r.Client.List(ctx, &databases, client.InNamespace(namespace)); err != nil {
		return false, err
	}
	for _, db := range databases.Items {
		if db.Spec.Recovery != nil && db.Status.Phase != appv1alpha1.DBPhaseReady && db.Status.Phase != appv1alpha1.DBPhaseFailed {
			return true, nil
		}
	}
	return false, nil
}

func (r *TenantBackupCredentials) removeOrphanUsers(
	ctx context.Context, identity *iam.Client, policies tenantBackupPolicies, desired map[string][]string,
) error {
	users := iam.NewListUsersPaginator(identity, &iam.ListUsersInput{})
	for users.HasMorePages() {
		page, err := users.NextPage(ctx)
		if err != nil {
			return err
		}
		for _, user := range page.Users {
			// Without a jobs policy the minter may not touch a jobs user.
			workspace, orphan, ok := policies.backupUserOf(aws.ToString(user.UserName))
			if !ok || orphan.policy == "" {
				continue
			}
			if names, exists := desired[workspace]; exists {
				idle, err := r.userIdle(ctx, workspace, names, orphan, policies)
				if err != nil {
					return err
				}
				if idle {
					if err := deleteWorkspaceIAMUser(ctx, identity, user.UserName, orphan.policy); err != nil {
						return err
					}
				}
				continue
			}
			if err := r.removeOrphanUser(ctx, identity, workspace, orphan); err != nil {
				return err
			}
		}
	}
	return nil
}

// userIdle reports whether the workspace's other user alone serves it: no
// Secret there takes this user's key or still holds it, as in a workspace whose
// last Database is gone, or that had none when its keys were split.
func (r *TenantBackupCredentials) userIdle(
	ctx context.Context, workspace string, names []string, user backupIAMUser, policies tenantBackupPolicies,
) (bool, error) {
	secrets, err := r.projectedSecrets(ctx, workspace, names)
	if err != nil || len(secrets) == 0 {
		return false, err
	}
	for _, serving := range r.workspaceUsers(workspace, secrets, policies) {
		if serving.name == user.name && len(serving.secrets) > 0 {
			return false, nil
		}
	}
	if slices.ContainsFunc(secrets, func(secret corev1.Secret) bool {
		return strings.HasPrefix(secret.Annotations[tenantBackupUser], user.name+"/")
	}) {
		return false, nil
	}
	inFlight, err := r.backupInFlight(ctx, workspace)
	return !inFlight, err
}

func (r *TenantBackupCredentials) removeOrphanUser(ctx context.Context, identity *iam.Client, workspace string, user backupIAMUser) error {
	// Recheck the namespace immediately before deleting. The initial census may
	// be minutes old and datastore finalizers may have created cleanup jobs.
	var databases appv1alpha1.DatabaseList
	var keyvalues appv1alpha1.KeyValueList
	if err := r.Client.List(ctx, &databases, client.InNamespace(workspace)); err != nil {
		return err
	}
	if err := r.Client.List(ctx, &keyvalues, client.InNamespace(workspace)); err != nil {
		return err
	}
	if len(databases.Items) > 0 || len(keyvalues.Items) > 0 {
		return nil
	}
	if r.DiskSecret != "" {
		var apps appv1alpha1.AppList
		if err := r.Client.List(ctx, &apps, client.InNamespace(workspace)); err != nil {
			return err
		}
		if slices.ContainsFunc(apps.Items, func(app appv1alpha1.App) bool { return needsDiskSnapshotKey(&app) }) {
			return nil
		}
	}
	secrets, err := r.projectedSecrets(ctx, workspace, r.secretNames())
	if err != nil || len(secrets) > 0 {
		return err
	}
	return deleteWorkspaceIAMUser(ctx, identity, aws.String(user.name), user.policy)
}

// deleteWorkspaceIAMUser deletes a minted workspace user: its keys, its one
// policy, then the user. It refuses a user carrying any other policy, which
// no minter attached, and a user already gone is deleted.
func deleteWorkspaceIAMUser(ctx context.Context, identity *iam.Client, user *string, arn string) error {
	policies, err := identity.ListAttachedUserPolicies(ctx, &iam.ListAttachedUserPoliciesInput{UserName: user})
	if _, missing := errors.AsType[*iamtypes.NoSuchEntityException](err); missing {
		return nil
	}
	if err != nil {
		return err
	}
	for _, policy := range policies.AttachedPolicies {
		if aws.ToString(policy.PolicyArn) != arn {
			return errors.New("orphan workspace IAM user has unexpected attached policies")
		}
	}
	keys, err := identity.ListAccessKeys(ctx, &iam.ListAccessKeysInput{UserName: user})
	if err != nil {
		return err
	}
	if err := deleteOtherAccessKeys(ctx, identity, user, keys.AccessKeyMetadata, ""); err != nil {
		return err
	}
	if len(policies.AttachedPolicies) > 0 {
		if _, err := identity.DetachUserPolicy(ctx, &iam.DetachUserPolicyInput{UserName: user, PolicyArn: &arn}); err != nil {
			return err
		}
	}
	_, err = identity.DeleteUser(ctx, &iam.DeleteUserInput{UserName: user})
	return err
}

// holdsS3Key reports whether a key Secret holds both halves of a key.
func holdsS3Key(secret *corev1.Secret) bool {
	return secret != nil && len(secret.Data[backupAccessKey]) > 0 && len(secret.Data[backupSecretKey]) > 0
}

// keyWaits remembers since when each workspace has waited for a key of its own.
type keyWaits struct {
	mu    sync.Mutex
	since map[string]time.Time
}

// record takes a census: for each workspace that needs a key, whether it holds
// one. A workspace no longer in it waits for nothing.
func (w *keyWaits) record(held map[string]bool, now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	waiting := make(map[string]time.Time)
	for workspace, ok := range held {
		if ok {
			continue
		}
		since, seen := w.since[workspace]
		if !seen {
			since = now
		}
		waiting[workspace] = since
	}
	w.since = waiting
}

// longest is how long the workspace waiting longest has waited, 0 when none is.
func (w *keyWaits) longest(now time.Time) time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	var longest time.Duration
	for _, since := range w.since {
		longest = max(longest, now.Sub(since))
	}
	return longest
}

var (
	tenantBackupMinterReadyDesc = prometheus.NewDesc(
		"bex_tenant_backup_minter_ready",
		"1 when bex-system/bex-tenant-backup-minter can mint workspace backup keys (it exists, names Wasabi IAM, a policy and a key), 0 otherwise. Exported only where datastores or disk snapshots wait for workspace keys.",
		nil, nil,
	)
	diskSnapshotKeyPendingDesc = prometheus.NewDesc(
		"bex_disk_snapshot_key_pending_seconds",
		"How long the workspace with a disk that has waited longest for its own snapshot key has waited; a new disk there takes no snapshots meanwhile. 0 when none waits, and on a replica that is not the leader. Exported only where disk snapshot Jobs hold workspace keys (BEX_DISK_SNAPSHOT_KEYS=workspace).",
		nil, nil,
	)
)

// tenantBackupMinterCollector reads the minter Secret at scrape time, so every
// replica reports it, leader or not, and the leader's census of waiting disks.
type tenantBackupMinterCollector struct{ minter *TenantBackupCredentials }

func (c tenantBackupMinterCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- tenantBackupMinterReadyDesc
	ch <- diskSnapshotKeyPendingDesc
}

// Collect reports 0 for any failure to read the Secret too: a minter the
// operator cannot read mints nothing either.
func (c tenantBackupMinterCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), datastoreObserveFor)
	defer cancel()
	value := float64(0)
	if _, _, err := c.minter.minterIdentity(ctx); err == nil {
		value = 1
	}
	ch <- prometheus.MustNewConstMetric(tenantBackupMinterReadyDesc, prometheus.GaugeValue, value)
	if c.minter.DiskSecret != "" {
		ch <- prometheus.MustNewConstMetric(diskSnapshotKeyPendingDesc, prometheus.GaugeValue,
			c.minter.diskWaits.longest(time.Now()).Seconds())
	}
}

// RegisterTenantBackupMinterMetrics wires bex_tenant_backup_minter_ready and
// bex_disk_snapshot_key_pending_seconds into the controller metrics registry.
func RegisterTenantBackupMinterMetrics(minter *TenantBackupCredentials) {
	ctrlmetrics.Registry.MustRegister(tenantBackupMinterCollector{minter: minter})
}
