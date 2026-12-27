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

package v1alpha1

const (
	// ManagedAppLabel and ManagedAppLabelValue identify objects projected by
	// a control plane with a database.
	ManagedAppLabel      = "app.kubernetes.io/managed-by"
	ManagedAppLabelValue = "bex-controlplane"
)

// Labels the operator stamps on App CRs and workload pods, and the backend
// reads back. They live here, the one module both sides import, so the stamp
// and the read can never drift apart: every other spelling (backend core's
// PodLabel*/Label* constants, the operator's labelApp/labelWorkspace family,
// the sni-proxy's copies) aliases these. LabelAppUID and its build siblings
// in jobnames.go are the older members of this family.
const (
	// LabelApp marks the workloads bex creates for an App.
	LabelApp = "app.bex.co/app"
	// LabelWorkspace carries the owning workspace (tenant) id on App CRs,
	// Database CRs, KeyValue CRs and their descendant pods, so
	// NetworkPolicy selectors can express "same-workspace" rules.
	LabelWorkspace = "app.bex.co/workspace"
	// LabelRevision ties a pod to the App revision it was created for.
	LabelRevision = "app.bex.co/revision"
	// LabelComponent marks a pod an App's execution step runs in (a
	// pre-deploy Job, a build or publish in the App's namespace), which
	// also carries LabelApp; the App's own instances never carry it.
	LabelComponent = "app.bex.co/component"
	// ComponentDiskHolder is LabelComponent's value on a disk holder's pod
	// (w6/m559): a Job's pod that keeps a disk service's volume mounted on
	// its node through a Recreate deploy. It runs no app container, so
	// bex-api's reads of the app container leave it out.
	ComponentDiskHolder = "disk-holder"
	// ComponentDiskPrePull is LabelComponent's value on a disk pre-pull's
	// pod (w6/m595): a Job's pod that pulls a code deploy's new image onto
	// the volume's node while the old instance still serves. Its containers
	// never start, and none is the app container.
	ComponentDiskPrePull = "disk-prepull"
	// LabelPreDeploy carries the service name on a pre-deploy Job and its
	// pod (like build's "app.bex.co/build"), so the backend can find the
	// step's pod for its logs.
	LabelPreDeploy = "app.bex.co/predeploy"
	// LabelEnvironment is a pod's environment id, the identity an isolated
	// environment's network boundary selects.
	LabelEnvironment = "app.bex.co/environment-id"
	// LabelNetworkIsolation carries an App's environment id, but ONLY while
	// that environment currently has networkIsolationEnabled=true: unlike
	// LabelEnvironment above (unconditional membership), this label's mere
	// PRESENCE is itself the signal, not just its value.
	LabelNetworkIsolation = "app.bex.co/network-isolation"
	// LabelIsolatedEnvironment marks the NetworkPolicies bex-api keeps around an
	// isolated environment (isolate-<env>, allow-postgres-replication-<env>)
	// with that environment's id. They exist exactly while the environment is
	// isolated, so they tell the operator which environments are, whatever its
	// resources carry.
	LabelIsolatedEnvironment = "app.bex.co/isolated-environment"
	// AnnotationRegion records, on an App, Database or KeyValue CR, the
	// Render region it reads back (bex-api's resourcemeta.StampRegion: the
	// region its create named, else frankfurt since w10/m1020; a resource
	// from before that which named none was stamped oregon, the region it
	// read back). Render's region is fixed at creation, so it never changes.
	// It is compatibility metadata only: it places nothing and partitions
	// nothing (docs/ADR128-regions-and-data-centers.md).
	AnnotationRegion = "app.bex.co/region"
	// AnnotationDataCenter records, on an App, Database or KeyValue CR, the
	// data center the resource was created in: a datacenters catalog id
	// (fsn1), mapped from its region at creation (bex-api's
	// resourcemeta.StampRegion). It never changes after creation.
	AnnotationDataCenter = "app.bex.co/data-center"
	// LabelRegion is the operator's copy of its resource's AnnotationRegion on
	// every pod that resource runs. Since w10/m1020 it is metadata only: one
	// private network serves an environment whatever regions its resources
	// name, and no policy selects on it.
	LabelRegion = "app.bex.co/region"
	// LabelEgressAppID attributes a pod that must not carry LabelAppID (a
	// pre-deploy Job runs the service's own command but is never a Service
	// backend) to its service's egress. Stamped by the operator's predeploy
	// step, read by its egress meter; it lives here so the two cannot drift
	// apart without importing each other (the meter pulls in eBPF).
	LabelEgressAppID = "app.bex.co/egress-app-id"
	// LabelKeyValue marks the workload (StatefulSet pods, Services) a KeyValue
	// reconciler creates for a store. Stamped by the operator, read back by
	// bex-api (pod logs, pod selection); it lives here so the stamp and the
	// read can never drift apart.
	LabelKeyValue = "app.bex.co/keyvalue"
	// LabelTenant carries a projected App CR's owning tenant id (tea-<id>).
	// Stamped by bex-api (store reconciler, apps.Create) and read by the
	// operator (disk snapshot scoping); it lives here so the stamp and the
	// read can never drift apart.
	LabelTenant = "bex.co/tenant"
	// LabelSandboxID is a sandbox's public id (`sbx-…`), persisted by
	// OpenSandbox as a pod label. Stamped by bex-api (sandbox creates,
	// session-egress policies) and selected by the operator (egress meter
	// allow-list); it lives here so the stamp and the select can never drift
	// apart.
	LabelSandboxID = "bex.co/sandbox-id"
	// LabelAgentSession marks an agent session's sandbox (its session id).
	// Stamped by bex-api (agent-session creates, session-egress policies)
	// and read by the operator egress meter, which excludes it from
	// /v1/sandboxes metering; it lives here so the stamp and the read can
	// never drift apart.
	LabelAgentSession = "bex.co/agent-session"
	// LabelSandboxGroup is a /v1/sandboxes sandbox's immutable sandbox group
	// id (`sbg-…`), persisted as a Pod label for Pod-bound credential
	// brokering (w2/m534-m535). Stamped by bex-api; the credential broker
	// redirect selects it, and the operator's egress meter reads it to hold a
	// group sandbox's brokered 443 and its other ports to one outbound
	// connection budget (w41/m10).
	LabelSandboxGroup = "bex.co/sandbox-group"
	// LabelSandboxHTTPS says where an allow-all group sandbox's world TCP 443
	// goes (w8-routine/m989): SandboxHTTPSDirect when its group had no brokered
	// credential as the Pod started, so it leaves directly as every other port
	// does, else SandboxHTTPSBrokered. Stamped by bex-api at create, snapshot
	// restore and resume, the only times a Pod starts, which is when Render's
	// sandbox reloads its credential configuration; the credential broker
	// redirect leaves a direct Pod out, and the operator's egress meter keeps
	// it out of a group's joint budget. A Pod without it reaches the broker.
	LabelSandboxHTTPS    = "bex.co/sandbox-https"
	SandboxHTTPSDirect   = "direct"
	SandboxHTTPSBrokered = "brokered"
	// LabelSandboxEgress names a /v1/sandboxes sandbox's network policy
	// posture: Render's networkPolicy default, SandboxEgressAllowAll,
	// SandboxEgressAllowList or SandboxEgressDenyAll. Stamped by bex-api at
	// creation and immutable on the Pod; the platform egress policies select
	// it and the operator's egress meter reads it for the sandbox's
	// outbound connection cap. A sandbox Pod without it predates w32/m283.
	LabelSandboxEgress     = "bex.co/egress"
	SandboxEgressAllowAll  = "allow-all"
	SandboxEgressAllowList = "allow-list"
	SandboxEgressDenyAll   = "deny-all"
	// LabelFreePlan marks the Pods of a Free-plan App, web service, cron run
	// and pre-deploy Job alike. Stamped by the operator; the platform's
	// deny-free-plan-smtp-egress policy selects it and the egress meter reads
	// it for the instance's outbound connection cap. FreePlanValue is its
	// only value; a paid App's Pods carry no label.
	LabelFreePlan = "app.bex.co/free-plan"
	FreePlanValue = "true"
	// LabelNodePool is the node label infra stamps on every worker, whose
	// value names the pool. bex-api selects it for the tenant pool's
	// outbound IPs and the operator selects it for untrusted workload
	// placement; it lives here so the selects can never drift apart.
	LabelNodePool = "bex.co/pool"
	// NodePoolTenant is LabelNodePool's value on the autoscaled tenant pool,
	// the only pool untrusted tenant workloads may land on.
	NodePoolTenant = "tenant"
)
