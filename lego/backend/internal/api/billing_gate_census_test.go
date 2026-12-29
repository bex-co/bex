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

package api

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// The billing gates a function can take (core.Base, ADR040 §7):
// RequireBillingMutation refuses while enforcement or recovery is active (409
// BILLING_ENFORCED); RequireBillingFor adds the payment-method check for paid
// intent, and RequireResumeBilling for the Resume of a paid resource; the plan gates price a plan first; CheckBillingMutationAllowed is the
// store read under them all, which no verb calls directly.
const (
	bgMutation  = "RequireBillingMutation"
	bgFor       = "RequireBillingFor"
	bgResume    = "RequireResumeBilling"
	bgPlan      = "RequirePlanBilling"
	bgFreePlan  = "RequireFreePlanBilling"
	bgPayment   = "RequirePaymentMethod"
	bgCheckRead = "CheckBillingMutationAllowed"
)

var billingGates = []string{bgMutation, bgFor, bgResume, bgPlan, bgFreePlan, bgPayment, bgCheckRead}

// billingGateCensus is every function outside core and billing (the gates and
// the billing engine themselves) that refers to a billing gate, by
// <package>.<Receiver>.<Method>, with the gates it refers to (w22/m1211). It
// fails both ways: a function that took or dropped a gate, or swapped one for
// another, without its entry changing. A new gate is a decision ADR040 §7
// records; record it there and here in the same change.
var billingGateCensus = map[string][]string{
	// Agent sessions: a turn, an environment build, an uploaded attachment.
	"agentsessions.RepoEnvironmentBuilder.refresh":  {bgFor},
	"agentsessions.Service.BuildRepoEnvironment":    {bgFor},
	"agentsessions.Service.admitDispatch":           {bgMutation, bgPayment},
	"agentsessions.Service.triggerBuild":            {bgFor},
	"agentsessions.Service.uploadAttachmentFetched": {bgMutation},

	// Object storage over REST and GraphQL, and the S3 gateway's writes that
	// grow what is stored (ADR112 D3). NewServer hands the rollout tracker its
	// gate.
	"api.NewServer":                          {bgMutation},
	"api.objectStorageAdmin.SetBucketPublic": {bgMutation},
	"api.renderObjects.mintPut":              {bgMutation},
	"s3gw.request.requireBilling":            {bgMutation},

	// Services: create, scale, plan, disks, domains, cron runs, caching, git
	// pushes, resume, and every write that would roll a release (rollouts, the
	// tracker's gate, and enforceBilling and DeferServedBuild, which ask it).
	"apps.DomainVerificationWorker.billingHolds": {bgMutation},
	"apps.GitWebhook.prepareCheckedPush":         {bgMutation},
	"apps.GitWebhook.redeployCandidates":         {bgMutation},
	"apps.Service.ActionCapabilities":            {bgPayment},
	"apps.Service.AddDisk":                       {bgPlan},
	"apps.Service.addDiskPrecondition":           {bgPlan},
	"apps.Service.shellPrecondition":             {bgPlan},
	"apps.Service.CreateBuildSource":             {bgMutation},
	"apps.Service.DeleteDisk":                    {bgMutation},
	"apps.Service.RestoreDiskSnapshot":           {bgMutation},
	"apps.Service.TriggerCronRun":                {bgMutation},
	"apps.Service.UpdateDisk":                    {bgFor, bgMutation},
	"apps.Service.VerifyDomain":                  {bgMutation},
	"apps.Service.addOne":                        {bgMutation},
	"apps.Service.create":                        {bgMutation, bgPlan},
	"apps.Service.customDomainCreateEligibility": {bgMutation},
	"apps.Service.dispatchCheckedCommit":         {bgMutation},
	"apps.Service.requireAutoscalingPlan":        {bgMutation},
	"apps.Service.requireBandwidthAvailable":     {bgPayment},
	"apps.Service.requireCacheBilling":           {bgMutation},
	"apps.Service.requireNewDomainsPayment":      {bgPayment},
	"apps.Service.requirePlanGates":              {bgPlan},
	"apps.Service.requireStackBilling":           {bgFor},
	"apps.Service.resumeLifts":                   {bgMutation, bgPayment},
	"apps.Service.rollouts":                      {bgMutation},
	"apps.Service.scale":                         {bgMutation},
	"rollout.Tracker.enforceBilling":             {bgMutation},
	"rollout.Tracker.DeferServedBuild":           {bgMutation},

	// Deploys: every verb, the deploy hook, a finished build's deploys, and a
	// waiting deploy when it would run.
	"deploys.Service.BuildSucceeded":            {bgMutation},
	"deploys.Service.DeployHookHandler":         {bgMutation},
	"deploys.Service.Rebuild":                   {bgMutation},
	"deploys.Service.Rollback":                  {bgMutation},
	"deploys.Service.TriggerBuild":              {bgMutation},
	"deploys.Service.buildLinked":               {bgMutation},
	"deploys.Service.fanoutPlannedBuildDeploys": {bgMutation},
	"deploys.Service.planOnOpenBuild":           {bgMutation},
	"deploys.Service.restart":                   {bgMutation},
	"deploys.Service.runDeferredDeploy":         {bgMutation},
	"deploys.Service.trigger":                   {bgMutation},

	// An environment save that would deploy is held (rolloutError).
	"secrets.Service.PatchEnvironment": {bgMutation},

	// Jobs and shells, datastores, sandboxes, seats and plans.
	"jobs.Service.Create":                       {bgPlan},
	"jobs.Service.prepareAndStartShell":         {bgPlan},
	"keyvalue.Service.CreateKeyValue":           {bgPlan},
	"keyvalue.Service.EnableInternalAuth":       {bgMutation},
	"keyvalue.Service.setPlan":                  {bgPlan},
	"keyvalue.Service.ActionCapabilities":       {bgMutation, bgResume},
	"keyvalue.Service.setSuspended":             {bgResume},
	"keyvalue.Service.updateKeyValue":           {bgMutation, bgPlan},
	"postgres.Service.CreateExport":             {bgMutation},
	"postgres.Service.CreatePostgres":           {bgPlan},
	"postgres.Service.Failover":                 {bgMutation},
	"postgres.Service.Recover":                  {bgPlan},
	"postgres.Service.Restart":                  {bgMutation},
	"postgres.Service.checkUpdateFields":        {bgMutation},
	"postgres.Service.requirePlanChangeBilling": {bgFreePlan, bgPlan},
	"postgres.Service.ActionCapabilities":       {bgResume},
	"postgres.Service.setSuspended":             {bgResume},
	"sandbox.Service.CreateSnapshot":            {bgFor},
	"sandbox.Service.ImportImage":               {bgFor},
	"sandbox.Service.lifecycle":                 {bgResume},
	"sandbox.Service.requireCreateGates":        {bgMutation, bgPayment},
	"sandbox.Service.resumeForActivity":         {bgResume},
	"members.Service.inviteAddresses":           {bgFor},
	"workspaces.Service.changeOrganizationPlan": {bgPlan},
	"workspaces.Service.changePlan":             {bgPlan},
}

// billingWriters are the primitives that open a deploy row, queue a build or
// store something a workspace pays for.
var billingWriters = []string{
	"CreateDeploy", "CreateRestartDeploy", "CreateRollbackDeploy", "CreateDeferredDeploy",
	"QueueAgentRepoEnvironmentBuild", "BeginAgentAttachment", "MintPut", "SetPublic",
}

// ungatedBillingWriters is every function that calls a writer without taking
// a billing gate itself, with the reason it may: where its gate is taken, or
// why it needs none.
var ungatedBillingWriters = map[string]string{
	"agentsessions.Service.queueBuild": "queues for BuildRepoEnvironment, triggerBuild and RepoEnvironmentBuilder.refresh, " +
		"each of which takes RequireBillingFor first",
	"agentsessions.Service.storeAttachment": "stores for uploadAttachmentFetched, which takes RequireBillingMutation first, and for " +
		"ShareFile: an agent's output of a turn admitDispatch admitted, kept so that turn still returns its files",
	"apps.Service.recordRelease": "a Blueprint sync's deploy, refused before its first write by requireStackBilling, or an image " +
		"build source's new image (UpdateBuildSource), whose release builds and runs nothing",
	"apps.Service.releasePush": "a git push's deploy (redeployFetched), after GitWebhook.redeployCandidates takes RequireBillingMutation",
	"deploys.Service.deferDeploy": "files the waiting deploy of a verb that took its gate (trigger, Rollback, restart, a git " +
		"push); runDeferredDeploy gates it again when it would run",
	"deploys.Service.openSelectedRelease": "opens the release of Rollback, restart and a stored-build deploy, each gated by " +
		"its verb (Rollback, restart, trigger)",
	"deploys.Service.openTriggered": "past triggerFetched's refusals, the deploy of a gated verb (trigger, Rebuild, restart, DeployHookHandler, buildLinked, " +
		"runDeferredDeploy, a resume after resumeLifts); the one ungated caller is platformRebuildOne, the platform's own " +
		"rebuild of the commit a service already serves",
	"rollout.Tracker.Open": "opens the row of a write PatchLocked lets roll, after enforceBilling",
	"rollout.Tracker.openWaiting": "files the waiting deploy of a write DeferServedBuild or enforceBilling let through; " +
		"runDeferredDeploy gates it again when it would run",
}

// billingGateSites is every function outside core and billing that refers to
// a billing gate.
func billingGateSites(t *testing.T, root string) map[string][]string {
	t.Helper()
	sites := declSites(t, root, billingGates...)
	maps.DeleteFunc(sites, func(site string, _ []string) bool {
		return strings.HasPrefix(site, "core.") || strings.HasPrefix(site, "billing.")
	})
	return sites
}

// billingWriterSites is every function that calls a writer, outside store,
// which defines them.
func billingWriterSites(t *testing.T, root string) map[string][]string {
	t.Helper()
	sites := declSites(t, root, billingWriters...)
	maps.DeleteFunc(sites, func(site string, _ []string) bool { return strings.HasPrefix(site, "store.") })
	return sites
}

// billingCensusProblems compares the gated functions found in the code with
// the census, and checks that every writer either takes a gate or gives a
// reason, and that every reason names a writer that still takes none.
func billingCensusProblems(census map[string][]string, reasons map[string]string, sites, writers map[string][]string) []string {
	var out []string
	for site, gates := range sites {
		entry, ok := census[site]
		switch {
		case !ok:
			out = append(out, fmt.Sprintf("%s takes %v but is not in billingGateCensus: add it, and record the gate in ADR040 §7", site, gates))
		case !slices.Equal(gates, entry):
			out = append(out, fmt.Sprintf("%s takes %v, billingGateCensus says %v", site, gates, entry))
		}
	}
	for site := range census {
		if _, ok := sites[site]; !ok {
			out = append(out, fmt.Sprintf("billingGateCensus lists %s, which takes no billing gate any more", site))
		}
	}
	for site, calls := range writers {
		_, gated := sites[site]
		reason := strings.TrimSpace(reasons[site])
		switch {
		case gated && reason != "":
			out = append(out, fmt.Sprintf("%s takes a billing gate, so ungatedBillingWriters needs no reason for it", site))
		case !gated && reason == "":
			out = append(out, fmt.Sprintf("%s calls %v with no billing gate: gate it, or say in ungatedBillingWriters why it needs none", site, calls))
		}
	}
	for site := range reasons {
		if _, ok := writers[site]; !ok {
			out = append(out, fmt.Sprintf("ungatedBillingWriters lists %s, which calls no writer any more", site))
		}
	}
	slices.Sort(out)
	return out
}

func TestBillingGateCensusMatchesTheCode(t *testing.T) {
	sites, writers := billingGateSites(t, ".."), billingWriterSites(t, "..")
	if len(sites) < 50 || len(writers) < 8 {
		t.Fatalf("found %d gated functions and %d writers; the walk looks broken", len(sites), len(writers))
	}
	for _, p := range billingCensusProblems(billingGateCensus, ungatedBillingWriters, sites, writers) {
		t.Error(p)
	}
}

// The census has teeth: each way a gate or a writer can drift is reported, on
// a copy of the real tables.
func TestBillingGateCensusReportsEachDrift(t *testing.T) {
	sites := maps.Clone(billingGateCensus)
	writers := map[string][]string{"api.renderObjects.mintPut": {"MintPut"}}
	for site := range ungatedBillingWriters {
		writers[site] = []string{"CreateDeploy"}
	}
	if p := billingCensusProblems(billingGateCensus, ungatedBillingWriters, sites, writers); len(p) != 0 {
		t.Fatalf("baseline reports %v", p)
	}
	report := func(name string, sites, writers map[string][]string, reasons map[string]string, want string) {
		t.Helper()
		p := billingCensusProblems(billingGateCensus, reasons, sites, writers)
		if len(p) != 1 || !strings.Contains(p[0], want) {
			t.Errorf("%s reports %v, want one problem naming %s", name, p, want)
		}
	}

	// A gate dropped from a listed function (the deferred deploy worker, before).
	dropped := maps.Clone(sites)
	delete(dropped, "deploys.Service.runDeferredDeploy")
	report("a dropped gate", dropped, writers, ungatedBillingWriters, "runDeferredDeploy")
	// A gate added without its entry, or swapped for another.
	added := maps.Clone(sites)
	added["apps.Service.SetHealthCheckPath"] = []string{bgMutation}
	report("an unlisted gate", added, writers, ungatedBillingWriters, "SetHealthCheckPath")
	swapped := maps.Clone(sites)
	swapped["apps.Service.requireCacheBilling"] = []string{bgFor}
	report("a swapped gate", swapped, writers, ungatedBillingWriters, "requireCacheBilling")
	// A writer with neither a gate nor a reason (the presigned upload, before).
	ungated := maps.Clone(sites)
	delete(ungated, "api.renderObjects.mintPut")
	census := maps.Clone(billingGateCensus)
	delete(census, "api.renderObjects.mintPut")
	if p := billingCensusProblems(census, ungatedBillingWriters, ungated, writers); len(p) != 1 || !strings.Contains(p[0], "mintPut calls [MintPut] with no billing gate") {
		t.Errorf("an ungated writer reports %v", p)
	}
	// A reason with an empty text, one for a gated writer, one for a writer gone.
	reasons := maps.Clone(ungatedBillingWriters)
	reasons["rollout.Tracker.Open"] = " "
	report("an empty reason", sites, writers, reasons, "rollout.Tracker.Open")
	reasons = maps.Clone(ungatedBillingWriters)
	reasons["api.renderObjects.mintPut"] = "gated anyway"
	report("a reason for a gated writer", sites, writers, reasons, "needs no reason")
	gone := maps.Clone(writers)
	delete(gone, "apps.Service.releasePush")
	report("a reason for a writer gone", sites, gone, ungatedBillingWriters, "calls no writer any more")
}

// The walk finds a gate taken as a call, as a method value and in a closure,
// and a writer called through any receiver.
func TestBillingGateSitesFindEveryReference(t *testing.T) {
	src := `package deploys
func (s *Service) Rollback(ctx context.Context) error { return s.RequireBillingMutation(ctx, "w") }
func (s *Service) wire() { t.RequireBillingMutation = s.RequireBillingMutation }
func (s *Service) later(ctx context.Context) { go func() { _ = s.RequireBillingFor(ctx, "w", true) }() }
func (s *Service) open(ctx context.Context) { s.Store.CreateDeferredDeploy(ctx, d, r) }
func (s *Service) Clean(ctx context.Context) error { return s.Authorize(ctx, "x") }
`
	got := declSitesIn(t, "x.go", []byte(src), append(slices.Clone(billingGates), billingWriters...)...)
	want := map[string][]string{
		"deploys.Service.Rollback": {bgMutation},
		"deploys.Service.wire":     {bgMutation},
		"deploys.Service.later":    {bgFor},
		"deploys.Service.open":     {"CreateDeferredDeploy"},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("sites = %v, want %v", got, want)
	}
}
