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
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	iamtypes "github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/prometheus/client_golang/prometheus"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/types/deploybudgets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	buildCacheMinterName = "bex-build-cache-minter"
	// buildCacheKeyCreated records when IAM created the key a workspace's
	// Secret holds, so a pass reads IAM only for a key that is missing or due.
	buildCacheKeyCreated = "app.bex.co/build-cache-key-created"
	buildCacheManagedBy  = "bex-build-cache-minter"

	buildCacheRotation = 90 * 24 * time.Hour
	// buildCacheOverlap keeps a replaced key valid for longer than any build
	// runs, so a rotation never pulls the key from under a running build's
	// cache-save.
	buildCacheOverlap = deploybudgets.BuildBudget + time.Hour
	// buildCacheVerifyEvery is how often every workspace's key is checked
	// against IAM, due rotations and overlaps are finished, and keys of
	// workspaces with no source-built App left are removed.
	buildCacheVerifyEvery = time.Hour
)

// buildCacheWorkspaceUser is a workspace's build-cache IAM user. Anything else
// under the minter's bc-tea-* authority, such as the provisioning script's
// bc-tea-zprobe* users, is never adopted or swept.
var buildCacheWorkspaceUser = regexp.MustCompile("^bc-tea-[0-9a-v]{20}$")

// BuildCacheSecretName is the build-namespace Secret holding one workspace's
// own build-cache key, which reaches only identity.BuildCacheUser's prefix.
func BuildCacheSecretName(workspace string) string { return "build-cache-" + workspace }

// buildCacheKeyed reports whether a workspace can hold a build-cache key of
// its own: a canonical workspace id.
func buildCacheKeyed(workspace string) bool {
	return buildCacheWorkspaceUser.MatchString(identity.BuildCacheUser(workspace))
}

// buildCacheKeyUsable reports whether a key Secret holds both halves of a key.
func buildCacheKeyUsable(secret *corev1.Secret) bool {
	return secret != nil && len(secret.Data[backupAccessKey]) > 0 && len(secret.Data[backupSecretKey]) > 0
}

// BuildCacheCredentials mints each workspace's build-cache key into the
// build namespace, for every workspace with a source-built App, and rotates
// and removes those keys (docs/ADR060 D3, the credential boundary). A key
// reaches only its workspace's prefix of the cache bucket. It passes over
// every workspace once a minute, asking IAM only about a workspace whose key
// is missing or due, and over every workspace in IAM once an hour; a build
// that finds no key kicks it for that workspace at once. Without the
// bex-system/bex-build-cache-minter Secret it does nothing.
type BuildCacheCredentials struct {
	// Apps lists Apps for the census: the manager's cached client.
	Apps client.Reader
	// Client reads the minter Secret and Apps afresh, and writes the build
	// namespace's key Secrets: an uncached client.
	Client client.Client
	// Namespace is the build namespace, where build Jobs read the keys.
	Namespace string

	kicksOnce sync.Once
	kicks     chan string
	// iamHTTP replaces the IAM transport in tests; nil is the SDK's own.
	iamHTTP iam.HTTPClient

	mu sync.Mutex
	// pendingSince is when each workspace with a source-built App was first
	// seen without a usable key, for bex_build_cache_key_pending_seconds.
	pendingSince map[string]time.Time
}

func (r *BuildCacheCredentials) NeedLeaderElection() bool { return true }

func (r *BuildCacheCredentials) kickQueue() chan string {
	r.kicksOnce.Do(func() { r.kicks = make(chan string, 64) })
	return r.kicks
}

// Kick asks for the workspace's key now instead of at the next minute's pass.
// It never blocks: a kick that finds the queue full is dropped, and the next
// build that finds no key kicks again.
func (r *BuildCacheCredentials) Kick(workspace string) {
	select {
	case r.kickQueue() <- workspace:
	default:
	}
}

func (r *BuildCacheCredentials) Start(ctx context.Context) error {
	log := logf.Log.WithName("build-cache-credentials")
	kicks := r.kickQueue()
	nextVerify := time.Time{}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	var kicked map[string]bool
	for {
		now := time.Now()
		verify := kicked == nil && !now.Before(nextVerify)
		if err := r.reconcile(ctx, now, verify, kicked); err != nil {
			log.Error(err, "reconciling workspace build-cache keys")
		} else if verify {
			nextVerify = now.Add(buildCacheVerifyEvery)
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

// reconcile passes over every workspace with a source-built App, or only the
// kicked ones when kicked is not nil. verify checks every key against IAM and
// removes the keys of workspaces that no longer need one.
func (r *BuildCacheCredentials) reconcile(ctx context.Context, now time.Time, verify bool, kicked map[string]bool) error {
	iamClient, arn, err := wasabiMinter(ctx, r.Client, buildCacheMinterName, r.iamHTTP)
	if errors.Is(err, errNoMinter) {
		return nil
	}
	if err != nil {
		return err
	}
	desired, err := r.desiredWorkspaces(ctx)
	if err != nil {
		return err
	}
	secrets, err := r.keySecrets(ctx)
	if err != nil {
		return err
	}
	usable := make(map[string]bool, len(desired))
	var failures []error
	for workspace := range desired {
		secret := secrets[workspace]
		usable[workspace] = buildCacheKeyUsable(secret)
		if kicked != nil && !kicked[workspace] {
			continue
		}
		if !verify && buildCacheKeyCurrent(secret, now) {
			continue
		}
		workspaceCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := r.reconcileWorkspace(workspaceCtx, iamClient, arn, workspace, secret, now)
		cancel()
		if err != nil {
			failures = append(failures, fmt.Errorf("workspace build-cache key: %w", err))
			continue
		}
		usable[workspace] = true
	}
	r.recordPending(usable, now)
	if verify {
		failures = append(failures, r.removeOrphans(ctx, iamClient, arn, desired, secrets))
	}
	return errors.Join(failures...)
}

// desiredWorkspaces is every canonical workspace with a source-built App,
// one being deleted included: its finalizer purges the cache with the key.
func (r *BuildCacheCredentials) desiredWorkspaces(ctx context.Context) (map[string]bool, error) {
	var apps appv1alpha1.AppList
	if err := r.Apps.List(ctx, &apps); err != nil {
		return nil, err
	}
	desired := make(map[string]bool)
	for _, app := range apps.Items {
		if workspace := app.Labels[labelWorkspace]; app.Spec.Repo != "" && buildCacheKeyed(workspace) {
			desired[workspace] = true
		}
	}
	return desired, nil
}

// keySecrets lists the build namespace's key Secrets by workspace.
func (r *BuildCacheCredentials) keySecrets(ctx context.Context) (map[string]*corev1.Secret, error) {
	var list corev1.SecretList
	if err := r.Client.List(ctx, &list, client.InNamespace(r.Namespace),
		client.MatchingLabels{"app.kubernetes.io/managed-by": buildCacheManagedBy}); err != nil {
		return nil, err
	}
	secrets := make(map[string]*corev1.Secret, len(list.Items))
	for i := range list.Items {
		secret := &list.Items[i]
		if workspace := secret.Labels[labelWorkspace]; buildCacheKeyed(workspace) && secret.Name == BuildCacheSecretName(workspace) {
			secrets[workspace] = secret
		}
	}
	return secrets, nil
}

// buildCacheKeyCurrent reports whether a Secret holds a key that is not yet
// due for rotation, by its recorded creation time.
func buildCacheKeyCurrent(secret *corev1.Secret, now time.Time) bool {
	if !buildCacheKeyUsable(secret) {
		return false
	}
	created, err := time.Parse(time.RFC3339, secret.Annotations[buildCacheKeyCreated])
	return err == nil && now.Sub(created) < buildCacheRotation
}

// reconcileWorkspace makes the workspace's Secret hold an active key of its
// IAM user, younger than buildCacheRotation, and finishes an overlap: a key
// the Secret no longer holds is deleted once buildCacheOverlap has passed
// since its successor was made.
func (r *BuildCacheCredentials) reconcileWorkspace(
	ctx context.Context, iamClient *iam.Client, arn, workspace string, secret *corev1.Secret, now time.Time,
) error {
	user := aws.String(identity.BuildCacheUser(workspace))
	keys, err := ensureWorkspaceIAMUser(ctx, iamClient, user, arn)
	if err != nil {
		return err
	}
	var current *iamtypes.AccessKeyMetadata
	if buildCacheKeyUsable(secret) {
		for i := range keys {
			if aws.ToString(keys[i].AccessKeyId) == string(secret.Data[backupAccessKey]) && keys[i].Status == iamtypes.StatusTypeActive {
				current = &keys[i]
			}
		}
	}
	if current != nil {
		if current.CreateDate == nil {
			return errors.New("workspace access key metadata has no creation time")
		}
		age := now.Sub(*current.CreateDate)
		if len(keys) > 1 && age >= buildCacheOverlap {
			if err := deleteOtherAccessKeys(ctx, iamClient, user, keys, aws.ToString(current.AccessKeyId)); err != nil {
				return err
			}
			keys = []iamtypes.AccessKeyMetadata{*current}
		}
		if age < buildCacheRotation || len(keys) > 1 {
			return r.recordKeyCreated(ctx, secret, *current.CreateDate)
		}
	} else if len(keys) > 1 {
		// Neither key is the Secret's. Keep the newer, which a running build
		// may hold, and free the slot the new key needs.
		newest := slices.MaxFunc(keys, func(a, b iamtypes.AccessKeyMetadata) int {
			return aws.ToTime(a.CreateDate).Compare(aws.ToTime(b.CreateDate))
		})
		if err := deleteOtherAccessKeys(ctx, iamClient, user, keys, aws.ToString(newest.AccessKeyId)); err != nil {
			return err
		}
	}

	created, err := iamClient.CreateAccessKey(ctx, &iam.CreateAccessKeyInput{UserName: user})
	if err != nil {
		return err
	}
	if created.AccessKey == nil || aws.ToString(created.AccessKey.AccessKeyId) == "" || aws.ToString(created.AccessKey.SecretAccessKey) == "" {
		return errors.New("IAM did not return an access key")
	}
	createdAt := now
	if at := created.AccessKey.CreateDate; at != nil && !at.IsZero() {
		createdAt = *at
	}
	// A key the Secret never receives stays valid until a later pass finds it
	// unreferenced and past its overlap, as a replaced key does.
	return r.writeKey(ctx, workspace, secret, aws.ToString(created.AccessKey.AccessKeyId),
		aws.ToString(created.AccessKey.SecretAccessKey), createdAt)
}

// recordKeyCreated stamps the key's creation time on its Secret when the
// Secret lacks it, so the minute's pass can skip IAM for it.
func (r *BuildCacheCredentials) recordKeyCreated(ctx context.Context, secret *corev1.Secret, created time.Time) error {
	stamp := created.UTC().Format(time.RFC3339)
	if secret.Annotations[buildCacheKeyCreated] == stamp {
		return nil
	}
	patch := client.MergeFrom(secret.DeepCopy())
	metav1.SetMetaDataAnnotation(&secret.ObjectMeta, buildCacheKeyCreated, stamp)
	return r.Client.Patch(ctx, secret, patch)
}

// writeKey puts a key in the workspace's Secret, creating the Secret when it
// does not exist. Tenant Apps may never mount it.
func (r *BuildCacheCredentials) writeKey(ctx context.Context, workspace string, secret *corev1.Secret, id, material string, created time.Time) error {
	if secret == nil {
		secret = &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: r.Namespace, Name: BuildCacheSecretName(workspace)}}
	}
	if secret.Labels == nil {
		secret.Labels = make(map[string]string)
	}
	secret.Labels["app.kubernetes.io/managed-by"] = buildCacheManagedBy
	secret.Labels[labelWorkspace] = workspace
	secret.Labels[execution.LabelProtectedFromTenantMount] = execution.ProtectedFromTenantMount
	metav1.SetMetaDataAnnotation(&secret.ObjectMeta, buildCacheKeyCreated, created.UTC().Format(time.RFC3339))
	secret.Type = corev1.SecretTypeOpaque
	secret.Data = map[string][]byte{backupAccessKey: []byte(id), backupSecretKey: []byte(material)}
	if secret.ResourceVersion == "" {
		return r.Client.Create(ctx, secret)
	}
	return r.Client.Update(ctx, secret)
}

// recordPending keeps, for each workspace with a source-built App and no
// usable key, when it was first seen without one.
func (r *BuildCacheCredentials) recordPending(usable map[string]bool, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	pending := make(map[string]time.Time)
	for workspace, ok := range usable {
		if ok {
			continue
		}
		since, seen := r.pendingSince[workspace]
		if !seen {
			since = now
		}
		pending[workspace] = since
	}
	r.pendingSince = pending
}

// longestPending is how long the workspace waiting longest for its key has
// waited, 0 when none is.
func (r *BuildCacheCredentials) longestPending(now time.Time) time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	var longest time.Duration
	for _, since := range r.pendingSince {
		longest = max(longest, now.Sub(since))
	}
	return longest
}

// removeOrphans removes the key, IAM user and Secret of every workspace that
// holds one but has no source-built App left, rechecking each workspace's
// Apps afresh first: the census may be a minute old.
func (r *BuildCacheCredentials) removeOrphans(
	ctx context.Context, iamClient *iam.Client, arn string, desired map[string]bool, secrets map[string]*corev1.Secret,
) error {
	orphans := make(map[string]bool)
	for workspace := range secrets {
		if !desired[workspace] {
			orphans[workspace] = true
		}
	}
	users := iam.NewListUsersPaginator(iamClient, &iam.ListUsersInput{})
	for users.HasMorePages() {
		page, err := users.NextPage(ctx)
		if err != nil {
			return err
		}
		for _, user := range page.Users {
			name := aws.ToString(user.UserName)
			if !buildCacheWorkspaceUser.MatchString(name) {
				continue
			}
			if workspace := name[len(identity.BuildCacheUser("")):]; !desired[workspace] {
				orphans[workspace] = true
			}
		}
	}
	var failures []error
	for workspace := range orphans {
		if err := r.removeOrphan(ctx, iamClient, arn, workspace, secrets[workspace]); err != nil {
			failures = append(failures, fmt.Errorf("retiring a workspace build-cache key: %w", err))
		}
	}
	return errors.Join(failures...)
}

func (r *BuildCacheCredentials) removeOrphan(ctx context.Context, iamClient *iam.Client, arn, workspace string, secret *corev1.Secret) error {
	var apps appv1alpha1.AppList
	if err := r.Client.List(ctx, &apps, client.MatchingLabels{labelWorkspace: workspace}); err != nil {
		return err
	}
	if slices.ContainsFunc(apps.Items, func(app appv1alpha1.App) bool { return app.Spec.Repo != "" }) {
		return nil
	}
	if err := deleteWorkspaceIAMUser(ctx, iamClient, aws.String(identity.BuildCacheUser(workspace)), arn); err != nil {
		return err
	}
	if secret == nil {
		return nil
	}
	return client.IgnoreNotFound(r.Client.Delete(ctx, secret))
}

var (
	buildCacheMinterReadyDesc = prometheus.NewDesc(
		"bex_build_cache_minter_ready",
		"1 when bex-system/bex-build-cache-minter can mint workspace build-cache keys (it exists, names Wasabi IAM, a policy and a key), 0 otherwise. Exported only where builds hold workspace keys (BEX_BUILD_CACHE_KEYS=workspace).",
		nil, nil,
	)
	buildCacheKeyPendingDesc = prometheus.NewDesc(
		"bex_build_cache_key_pending_seconds",
		"How long the workspace that has waited longest for its own build-cache key has waited; its builds run uncached meanwhile. 0 when none waits, and on a replica that is not the leader. Exported only where builds hold workspace keys.",
		nil, nil,
	)
)

// buildCacheMinterCollector reads the minter Secret at scrape time, so every
// replica reports it, leader or not, and the leader's pending census.
type buildCacheMinterCollector struct{ minter *BuildCacheCredentials }

func (c buildCacheMinterCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- buildCacheMinterReadyDesc
	ch <- buildCacheKeyPendingDesc
}

// Collect reports 0 for any failure to read the Secret too: a minter the
// operator cannot read mints nothing either.
func (c buildCacheMinterCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), datastoreObserveFor)
	defer cancel()
	ready := float64(0)
	if _, _, err := wasabiMinter(ctx, c.minter.Client, buildCacheMinterName, nil); err == nil {
		ready = 1
	}
	ch <- prometheus.MustNewConstMetric(buildCacheMinterReadyDesc, prometheus.GaugeValue, ready)
	ch <- prometheus.MustNewConstMetric(buildCacheKeyPendingDesc, prometheus.GaugeValue,
		c.minter.longestPending(time.Now()).Seconds())
}

// RegisterBuildCacheMinterMetrics wires bex_build_cache_minter_ready and
// bex_build_cache_key_pending_seconds into the controller metrics registry.
func RegisterBuildCacheMinterMetrics(minter *BuildCacheCredentials) {
	ctrlmetrics.Registry.MustRegister(buildCacheMinterCollector{minter: minter})
}
