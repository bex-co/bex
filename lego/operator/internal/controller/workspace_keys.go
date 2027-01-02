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
	"maps"
	"regexp"
	"slices"
	"strings"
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
	"github.com/bex-co/bex/lego/types/deploybudgets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	workspaceKeyRotation = 90 * 24 * time.Hour
	// workspaceKeyOverlap keeps a replaced key valid for longer than any Job
	// that may hold it runs, the longest of which is a build, so a rotation
	// never pulls the key from under one.
	workspaceKeyOverlap = deploybudgets.BuildBudget + time.Hour
	// workspaceKeyVerifyEvery is how often every workspace's key is checked
	// against IAM, due rotations and overlaps are finished, and keys of
	// workspaces that need none any more are removed.
	workspaceKeyVerifyEvery = time.Hour
)

// workspaceKeySpec is what tells one kind of workspace key from another.
type workspaceKeySpec struct {
	// name is what errors and the log call the key, and logger the logger.
	name, logger string
	// minter is the bex-system Secret whose key may mint this kind alone, and
	// the value of the key Secrets' managed-by label.
	minter string
	// created is the annotation that records when IAM made the key a Secret
	// holds, so a pass reads IAM only for a key that is missing or due.
	created string
	// userPrefix and the workspace's id make the IAM user's name, which is also
	// the top-level prefix its policy reaches.
	userPrefix string
	// secret names the build-namespace Secret of a workspace's key.
	secret func(workspace string) string
	// needs reports whether app's workspace needs a key for it.
	needs func(app *appv1alpha1.App) bool
	// ready and pending describe the two metrics.
	ready, pending *prometheus.Desc
}

// canonicalWorkspace is a workspace's id. An IAM user that is a kind's prefix
// and anything else, such as a provisioning script's <prefix>tea-zprobe* user, is
// never adopted or swept.
var canonicalWorkspace = regexp.MustCompile("^tea-[0-9a-v]{20}$")

// workspaceKeyKind names a workspaceKeySpec as a type, so a build is never given
// the minter of publishing keys.
type workspaceKeyKind interface{ spec() *workspaceKeySpec }

// WorkspaceKeys mints one kind of S3 key, one for each workspace that needs it,
// into the build namespace, and rotates and removes those keys
// (BuildCacheCredentials, StaticPublishCredentials). A key reaches only its
// workspace's prefix of its bucket. It passes over every workspace once a
// minute, asking IAM only about a workspace whose key is missing or due, and
// over every workspace in IAM once an hour; whoever finds no key kicks it for
// that workspace at once. Without the kind's minter Secret it does nothing.
type WorkspaceKeys[K workspaceKeyKind] struct {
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

	// waits is which workspaces that need a key have no usable one, for the
	// kind's pending metric.
	waits keyWaits
}

func (r *WorkspaceKeys[K]) spec() *workspaceKeySpec {
	var kind K
	return kind.spec()
}

func (r *WorkspaceKeys[K]) NeedLeaderElection() bool { return true }

func (r *WorkspaceKeys[K]) kickQueue() chan string {
	r.kicksOnce.Do(func() { r.kicks = make(chan string, 64) })
	return r.kicks
}

// Kick asks for the workspace's key now instead of at the next minute's pass.
// It never blocks: a kick that finds the queue full is dropped, and the next
// Job that finds no key kicks again.
func (r *WorkspaceKeys[K]) Kick(workspace string) {
	select {
	case r.kickQueue() <- workspace:
	default:
	}
}

func (r *WorkspaceKeys[K]) Start(ctx context.Context) error {
	log := logf.Log.WithName(r.spec().logger)
	kicks := r.kickQueue()
	nextVerify := time.Time{}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	var kicked map[string]bool
	for {
		now := time.Now()
		verify := kicked == nil && !now.Before(nextVerify)
		if err := r.reconcile(ctx, now, verify, kicked); err != nil {
			log.Error(err, "reconciling workspace "+r.spec().name+"s")
		} else if verify {
			nextVerify = now.Add(workspaceKeyVerifyEvery)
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

// reconcile passes over every workspace that needs a key, or only the kicked
// ones when kicked is not nil. verify checks every key against IAM and
// removes the keys of workspaces that no longer need one.
func (r *WorkspaceKeys[K]) reconcile(ctx context.Context, now time.Time, verify bool, kicked map[string]bool) error {
	iamClient, arn, err := wasabiMinter(ctx, r.Client, r.spec().minter, r.iamHTTP)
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
	// The ones that wait for a key come before those whose key is checked.
	workspaces := slices.Collect(maps.Keys(desired))
	slices.SortFunc(workspaces, func(a, b string) int {
		return trueFirst(!holdsS3Key(secrets[a]), !holdsS3Key(secrets[b]))
	})
	for _, workspace := range workspaces {
		secret := secrets[workspace]
		usable[workspace] = holdsS3Key(secret)
		if kicked != nil && !kicked[workspace] {
			continue
		}
		if !verify && r.keyCurrent(secret, now) {
			continue
		}
		workspaceCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := r.reconcileWorkspace(workspaceCtx, iamClient, arn, workspace, secret, now)
		cancel()
		if err != nil {
			failures = append(failures, fmt.Errorf("workspace %s: %w", r.spec().name, err))
			continue
		}
		usable[workspace] = true
	}
	r.waits.record(usable, now)
	if verify {
		failures = append(failures, r.removeOrphans(ctx, iamClient, arn, desired, secrets))
	}
	return errors.Join(failures...)
}

// desiredWorkspaces is every canonical workspace with an App that needs the
// key, one being deleted included: its finalizer purges its files with it.
func (r *WorkspaceKeys[K]) desiredWorkspaces(ctx context.Context) (map[string]bool, error) {
	var apps appv1alpha1.AppList
	if err := r.Apps.List(ctx, &apps, client.UnsafeDisableDeepCopy); err != nil { // read alone
		return nil, err
	}
	desired := make(map[string]bool)
	for i := range apps.Items {
		app := &apps.Items[i]
		if workspace := app.Labels[labelWorkspace]; r.spec().needs(app) && canonicalWorkspace.MatchString(workspace) {
			desired[workspace] = true
		}
	}
	return desired, nil
}

// keySecrets lists the build namespace's key Secrets by workspace.
func (r *WorkspaceKeys[K]) keySecrets(ctx context.Context) (map[string]*corev1.Secret, error) {
	var list corev1.SecretList
	if err := r.Client.List(ctx, &list, client.InNamespace(r.Namespace),
		client.MatchingLabels{"app.kubernetes.io/managed-by": r.spec().minter}); err != nil {
		return nil, err
	}
	secrets := make(map[string]*corev1.Secret, len(list.Items))
	for i := range list.Items {
		secret := &list.Items[i]
		if workspace := secret.Labels[labelWorkspace]; canonicalWorkspace.MatchString(workspace) && secret.Name == r.spec().secret(workspace) {
			secrets[workspace] = secret
		}
	}
	return secrets, nil
}

// keyCurrent reports whether a Secret holds a key that is not yet
// due for rotation, by its recorded creation time.
func (r *WorkspaceKeys[K]) keyCurrent(secret *corev1.Secret, now time.Time) bool {
	if !holdsS3Key(secret) {
		return false
	}
	created, err := time.Parse(time.RFC3339, secret.Annotations[r.spec().created])
	return err == nil && now.Sub(created) < workspaceKeyRotation
}

// reconcileWorkspace makes the workspace's Secret hold an active key of its
// IAM user, younger than workspaceKeyRotation, and finishes an overlap: a key
// the Secret no longer holds is deleted once workspaceKeyOverlap has passed
// since its successor was made.
func (r *WorkspaceKeys[K]) reconcileWorkspace(
	ctx context.Context, iamClient *iam.Client, arn, workspace string, secret *corev1.Secret, now time.Time,
) error {
	user := aws.String(r.spec().userPrefix + workspace)
	keys, err := ensureWorkspaceIAMUser(ctx, iamClient, user, arn)
	if err != nil {
		return err
	}
	var current *iamtypes.AccessKeyMetadata
	if holdsS3Key(secret) {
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
		if len(keys) > 1 && age >= workspaceKeyOverlap {
			if err := deleteOtherAccessKeys(ctx, iamClient, user, keys, aws.ToString(current.AccessKeyId)); err != nil {
				return err
			}
			keys = []iamtypes.AccessKeyMetadata{*current}
		}
		if age < workspaceKeyRotation || len(keys) > 1 {
			return r.recordKeyCreated(ctx, secret, *current.CreateDate)
		}
	} else if len(keys) > 1 {
		// Neither key is the Secret's. Keep the newer, which a running Job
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
func (r *WorkspaceKeys[K]) recordKeyCreated(ctx context.Context, secret *corev1.Secret, created time.Time) error {
	stamp := created.UTC().Format(time.RFC3339)
	if secret.Annotations[r.spec().created] == stamp {
		return nil
	}
	patch := client.MergeFrom(secret.DeepCopy())
	metav1.SetMetaDataAnnotation(&secret.ObjectMeta, r.spec().created, stamp)
	return r.Client.Patch(ctx, secret, patch)
}

// writeKey puts a key in the workspace's Secret, creating the Secret when it
// does not exist. Tenant Apps may never mount it.
func (r *WorkspaceKeys[K]) writeKey(ctx context.Context, workspace string, secret *corev1.Secret, id, material string, created time.Time) error {
	if secret == nil {
		secret = &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: r.Namespace, Name: r.spec().secret(workspace)}}
	}
	if secret.Labels == nil {
		secret.Labels = make(map[string]string)
	}
	secret.Labels["app.kubernetes.io/managed-by"] = r.spec().minter
	secret.Labels[labelWorkspace] = workspace
	secret.Labels[execution.LabelProtectedFromTenantMount] = execution.ProtectedFromTenantMount
	metav1.SetMetaDataAnnotation(&secret.ObjectMeta, r.spec().created, created.UTC().Format(time.RFC3339))
	secret.Type = corev1.SecretTypeOpaque
	secret.Data = map[string][]byte{backupAccessKey: []byte(id), backupSecretKey: []byte(material)}
	if secret.ResourceVersion == "" {
		return r.Client.Create(ctx, secret)
	}
	return r.Client.Update(ctx, secret)
}

// removeOrphans removes the key, IAM user and Secret of every workspace that
// holds one but has no App left that needs it, rechecking each workspace's
// Apps afresh first: the census may be a minute old.
func (r *WorkspaceKeys[K]) removeOrphans(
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
			workspace, ours := strings.CutPrefix(name, r.spec().userPrefix)
			if ours && canonicalWorkspace.MatchString(workspace) && !desired[workspace] {
				orphans[workspace] = true
			}
		}
	}
	var failures []error
	for workspace := range orphans {
		if err := r.removeOrphan(ctx, iamClient, arn, workspace, secrets[workspace]); err != nil {
			failures = append(failures, fmt.Errorf("retiring a workspace %s: %w", r.spec().name, err))
		}
	}
	return errors.Join(failures...)
}

func (r *WorkspaceKeys[K]) removeOrphan(ctx context.Context, iamClient *iam.Client, arn, workspace string, secret *corev1.Secret) error {
	var apps appv1alpha1.AppList
	if err := r.Client.List(ctx, &apps, client.MatchingLabels{labelWorkspace: workspace}); err != nil {
		return err
	}
	if slices.ContainsFunc(apps.Items, func(app appv1alpha1.App) bool { return r.spec().needs(&app) }) {
		return nil
	}
	if err := deleteWorkspaceIAMUser(ctx, iamClient, aws.String(r.spec().userPrefix+workspace), arn); err != nil {
		return err
	}
	if secret == nil {
		return nil
	}
	return client.IgnoreNotFound(r.Client.Delete(ctx, secret))
}

// workspaceKeyCollector reads the kind's minter Secret at scrape time, so every
// replica reports it, leader or not, and the leader's pending census.
type workspaceKeyCollector[K workspaceKeyKind] struct{ minter *WorkspaceKeys[K] }

func (c workspaceKeyCollector[K]) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.minter.spec().ready
	ch <- c.minter.spec().pending
}

// Collect reports 0 for any failure to read the Secret too: a minter the
// operator cannot read mints nothing either.
func (c workspaceKeyCollector[K]) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), datastoreObserveFor)
	defer cancel()
	ready := float64(0)
	if _, _, err := wasabiMinter(ctx, c.minter.Client, c.minter.spec().minter, nil); err == nil {
		ready = 1
	}
	ch <- prometheus.MustNewConstMetric(c.minter.spec().ready, prometheus.GaugeValue, ready)
	ch <- prometheus.MustNewConstMetric(c.minter.spec().pending, prometheus.GaugeValue,
		c.minter.waits.longest(time.Now()).Seconds())
}

// RegisterWorkspaceKeyMetrics wires the two metrics of minter's kind into the
// controller metrics registry: whether it can mint, and how long the workspace
// that has waited longest for its key has waited.
func RegisterWorkspaceKeyMetrics[K workspaceKeyKind](minter *WorkspaceKeys[K]) {
	ctrlmetrics.Registry.MustRegister(workspaceKeyCollector[K]{minter: minter})
}
