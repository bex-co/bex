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
	"encoding/json"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/utils/ptr"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Managed OIDC delivery (docs/ADR116-managed-oidc.md D9, w2/m477; D10,
// w2/m478; D11, w2/m479; D13, w41/m6; the D9 amendment, w41/m9). A release
// whose environment sets a provider's trigger variable (AWS_ROLE_ARN,
// GCP_WORKLOAD_IDENTITY_PROVIDER, ANTHROPIC_FEDERATION_RULE_ID,
// OPENAI_IDENTITY_PROVIDER_ID, MONGODB_ATLAS_OIDC_AUDIENCE), in a workspace
// whose plan includes Managed OIDC (LabelManagedOIDC), mounts a token
// directory read-only at /var/lib/render/oidc and gets each provider's file
// variable (AWS_WEB_IDENTITY_TOKEN_FILE, GOOGLE_APPLICATION_CREDENTIALS,
// ANTHROPIC_IDENTITY_TOKEN_FILE, OPENAI_IDENTITY_TOKEN_FILE,
// MONGODB_ATLAS_IDENTITY_TOKEN_FILE) in every container bex runs for it:
// instances, cron runs, the pre-deploy step and the initial deploy hook
// (which copies the instance's template). SSH and shell sessions exec into an
// instance and inherit both. A release decided since w41/m9 mounts a volume
// of the node driver managed-oidc.csi.bex.co, whose attributes record the
// release's providers and inputs, so each pod reads tokens of its own, each
// with a jti. A release decided before mounts the App's shared <app>-oidc
// Secret until its next deploy. bex-api signs either way; the operator never
// sees a token. A release that sets no trigger gets a pod template without a
// trace of any of it.

// managedOIDCVolumeName names the token directory's volume.
const managedOIDCVolumeName = "bex-oidc"

// managedOIDCGCPAnnotation and managedOIDCAtlasAnnotation carry, on a pod
// template that mounts GCP's credential configuration or MongoDB Atlas's
// token from the shared Secret, the inputs it was decided with (JSON
// ManagedOIDCGCP and ManagedOIDCAtlas), so a cancel that restores the
// template verbatim restores what bex-api writes for it too: the
// configuration, and the audience each token is minted for. A template that
// mounts neither carries neither, and neither does one that mounts the
// driver's volume, whose attributes hold the same inputs.
const (
	managedOIDCGCPAnnotation   = "app.bex.co/managed-oidc-gcp"
	managedOIDCAtlasAnnotation = "app.bex.co/managed-oidc-mongodb-atlas"
)

// oidcMounts is a release's Managed OIDC mounts: the providers whose files
// its pods read, for those whose audience the release fixes (GCP, MongoDB
// Atlas) the inputs it recorded, and whether each pod reads tokens of its own
// (the driver's volume) or the shared Secret. The zero value mounts nothing.
type oidcMounts struct {
	providers      []appv1alpha1.ManagedOIDCProvider
	gcp            *appv1alpha1.ManagedOIDCGCP
	atlas          *appv1alpha1.ManagedOIDCAtlas
	instanceTokens bool
}

// mountsOf is the mounts st decides.
func mountsOf(st *appv1alpha1.ManagedOIDCStatus) oidcMounts {
	m := oidcMounts{providers: st.MountedProviders(), instanceTokens: st != nil && st.InstanceTokens}
	if slices.ContainsFunc(m.providers, isGCP) {
		m.gcp = st.GCP
	}
	if slices.ContainsFunc(m.providers, isAtlas) {
		m.atlas = st.MongoDBAtlas
	}
	return m
}

func isGCP(p appv1alpha1.ManagedOIDCProvider) bool { return p.Name == appv1alpha1.ManagedOIDCGCPName }

func isAtlas(p appv1alpha1.ManagedOIDCProvider) bool {
	return p.Name == appv1alpha1.ManagedOIDCMongoDBAtlasName
}

// managedOIDC is the Managed OIDC mounts of the release app is projecting.
// A release decides once, when the operator first projects it, from view
// (the release's own environment as the caller projects it: the in-flight
// release, the selected runtime, the cron's effective App; a selected
// release always reads its own) and from the plan label. The decision is
// written to status before any pod of the release exists, so bex-api can
// mint the token before a container waits for it, and it is kept for the
// life of the release: a variable or plan change reaches the service at its
// next deploy, and a pass reads nothing to keep the decision. A release
// already serving when this operator first sees it was rolled out before
// Managed OIDC and mounts nothing until the next deploy, so an upgrade rolls
// no pod.
//
// GCP_WORKLOAD_IDENTITY_PROVIDER also needs a value Google can take: one that
// is not a provider's resource name (a project id where the number belongs)
// leaves gcp out and records why in status.managedOIDC.gcp.refused, which the
// deploy log names. MONGODB_ATLAS_OIDC_AUDIENCE is the token's audience: an
// empty, over-255-byte or reserved one leaves mongodb-atlas out and records
// why in status.managedOIDC.mongodbAtlas.refused.
func (r *AppReconciler) managedOIDC(ctx context.Context, app, view *appv1alpha1.App) (oidcMounts, error) {
	gen := releaseGeneration(app)
	if st := app.Status.ManagedOIDC; st != nil && st.Generation == gen {
		return mountsOf(st), nil
	}
	decision := &appv1alpha1.ManagedOIDCStatus{Generation: gen}
	if app.Status.ActiveRevision != releaseRevision(app) { // not yet serving: a release to decide
		var record *runtimeConfigRecord
		if ref := app.ActiveReleaseConfig(); ref != nil && ref.SourceGeneration > 0 && !canceledOverServed(app) {
			selected, selectedRecord, err := r.selectedRuntimeAppFrom(ctx, app)
			if err != nil {
				return oidcMounts{}, err
			}
			view = selected
			record = selectedRecord
		}
		var err error
		if decision, err = r.decideManagedOIDC(ctx, app, view, gen); err != nil {
			return oidcMounts{}, err
		}
		// A release decided now reads tokens of its own in each pod, each
		// with a jti, where the driver runs (D9 amendment, w41/m9).
		decision.InstanceTokens = r.ManagedOIDCInstanceTokens
		// Restart and rollback materialize a historical template into a new
		// generation. That template still names the selected release's files
		// and its delivery: a release decided before w41/m9 keeps the shared
		// Secret until its next deploy.
		if record != nil {
			if restored := templateManagedOIDC(record.template); restored != nil && len(restored.Providers) > 0 {
				decision.RenderFileNames = restored.RenderFileNames
				decision.InstanceTokens = restored.InstanceTokens
			}
		}
	}
	app.Status.ManagedOIDC = decision
	if err := updateStatusIfChanged(ctx, r.Client, app); err != nil {
		return oidcMounts{}, err
	}
	return mountsOf(decision), nil
}

// decideManagedOIDC is the decision of app's release gen from view, the
// environment its workloads or build see: each provider whose
// trigger view sets to a non-blank value, GCP's and MongoDB Atlas's inputs,
// and whether the plan label lets them be mounted. A blank
// MONGODB_ATLAS_OIDC_AUDIENCE is a refused audience, not an unset trigger:
// Render's troubleshooting asks for a value that is "nonempty" once trimmed.
func (r *AppReconciler) decideManagedOIDC(ctx context.Context, app, view *appv1alpha1.App, gen int64) (*appv1alpha1.ManagedOIDCStatus, error) {
	decision := &appv1alpha1.ManagedOIDCStatus{Generation: gen, RenderFileNames: true}
	configured := r.configuredEnvReader(ctx, view)
	for _, p := range appv1alpha1.ManagedOIDCProviders {
		value, set, err := configured(p.Trigger)
		if err != nil {
			return nil, err
		}
		if !set || (!isAtlas(p) && strings.TrimSpace(value) == "") {
			continue
		}
		var refused string
		switch {
		case isGCP(p):
			email, _, err := configured(appv1alpha1.GCPServiceAccountEmailEnv)
			if err != nil {
				return nil, err
			}
			gcp := appv1alpha1.NewManagedOIDCGCP(value, email)
			decision.GCP, refused = &gcp, gcp.Refused
		case isAtlas(p):
			atlas := appv1alpha1.NewManagedOIDCAtlas(value)
			decision.MongoDBAtlas, refused = &atlas, atlas.Refused
		}
		if refused == "" {
			decision.Providers = append(decision.Providers, p.Name)
		}
	}
	decision.PlanAllowed = app.Labels[appv1alpha1.LabelManagedOIDC] == appv1alpha1.ManagedOIDCEnabled
	return decision, nil
}

// recordManagedOIDCOf records the decision a restored template carries: a
// cancel over a served release re-applies that release's recorded template
// verbatim, so its mounts and its delivery, not a fresh decision, are what
// the pods read and what bex-api must keep signing for.
func recordManagedOIDCOf(app *appv1alpha1.App, tmpl corev1.PodTemplateSpec) {
	st := templateManagedOIDC(tmpl)
	if st == nil {
		st = &appv1alpha1.ManagedOIDCStatus{}
	}
	st.Generation = releaseGeneration(app)
	st.PlanAllowed = len(st.Providers) > 0
	app.Status.ManagedOIDC = st
}

// templateManagedOIDC reads a template's decision back from its token
// volume: the driver's volume records it in its attributes; the shared
// Secret's lists each provider's file, and the inputs annotations carry GCP's
// and Atlas's. nil for a template that mounts neither.
func templateManagedOIDC(tmpl corev1.PodTemplateSpec) *appv1alpha1.ManagedOIDCStatus {
	i := slices.IndexFunc(tmpl.Spec.Volumes, func(v corev1.Volume) bool { return v.Name == managedOIDCVolumeName })
	if i < 0 {
		return nil
	}
	volume := tmpl.Spec.Volumes[i]
	switch {
	case volume.CSI != nil && volume.CSI.Driver == appv1alpha1.ManagedOIDCCSIDriver:
		st, err := appv1alpha1.ManagedOIDCStatusFromCSIAttributes(volume.CSI.VolumeAttributes)
		if err != nil {
			return nil
		}
		return st
	case volume.Secret == nil:
		return nil
	}
	st := &appv1alpha1.ManagedOIDCStatus{}
	for _, p := range appv1alpha1.ManagedOIDCProviders {
		if slices.ContainsFunc(volume.Secret.Items, func(item corev1.KeyToPath) bool { return item.Path == p.File }) {
			st.RenderFileNames = true
			st.Providers = append(st.Providers, p.Name)
		} else if slices.ContainsFunc(volume.Secret.Items, func(item corev1.KeyToPath) bool { return item.Path == p.LegacyFile() }) {
			st.Providers = append(st.Providers, p.Name)
		}
	}
	if slices.Contains(st.Providers, appv1alpha1.ManagedOIDCGCPName) {
		var gcp appv1alpha1.ManagedOIDCGCP
		if json.Unmarshal([]byte(tmpl.Annotations[managedOIDCGCPAnnotation]), &gcp) == nil && gcp.WorkloadIdentityProvider != "" {
			st.GCP = &gcp
		}
	}
	if slices.Contains(st.Providers, appv1alpha1.ManagedOIDCMongoDBAtlasName) {
		var atlas appv1alpha1.ManagedOIDCAtlas
		if json.Unmarshal([]byte(tmpl.Annotations[managedOIDCAtlasAnnotation]), &atlas) == nil && atlas.Audience != "" {
			st.MongoDBAtlas = &atlas
		}
	}
	return st
}

// managedOIDCVolume is m's read-only token directory, or (nil, nil) when it
// mounts nothing. Either way a container does not start before its tokens
// exist: Render writes them "before the service ever starts". The driver's
// volume is published, with the pod's own files, before the kubelet starts
// a container; its attributes are what bex-api signs from, so they record
// the release's providers and inputs. The shared Secret is required and each
// provider's key is listed. Its mode is the API server's default, spelled out
// so a template built after its server defaults (cronPodSpec) compares equal
// to the stored one; it leaves every file readable by the container's user.
func managedOIDCVolume(app *appv1alpha1.App, m oidcMounts) (*corev1.Volume, *corev1.VolumeMount) {
	providers := m.providers
	if len(providers) == 0 {
		return nil, nil
	}
	mount := corev1.VolumeMount{Name: managedOIDCVolumeName, MountPath: appv1alpha1.ManagedOIDCMountPath, ReadOnly: true}
	if m.instanceTokens {
		names := make([]string, len(providers))
		for i, p := range providers {
			names[i] = p.Name
		}
		decision := appv1alpha1.ManagedOIDCStatus{Providers: names, PlanAllowed: true, GCP: m.gcp, MongoDBAtlas: m.atlas}
		vol := corev1.Volume{
			Name: managedOIDCVolumeName,
			VolumeSource: corev1.VolumeSource{CSI: &corev1.CSIVolumeSource{
				Driver:           appv1alpha1.ManagedOIDCCSIDriver,
				ReadOnly:         new(true),
				VolumeAttributes: decision.ManagedOIDCCSIAttributes(),
			}},
		}
		return &vol, &mount
	}
	var items []corev1.KeyToPath
	for _, p := range providers {
		items = append(items, corev1.KeyToPath{Key: p.File, Path: p.File})
		if p.Config != "" {
			items = append(items, corev1.KeyToPath{Key: p.RuntimeConfigKey(), Path: p.Config})
		}
	}
	vol := corev1.Volume{
		Name: managedOIDCVolumeName,
		VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{
			SecretName:  appv1alpha1.ManagedOIDCSecretName(app.Name),
			Items:       items,
			DefaultMode: ptr.To(corev1.SecretVolumeSourceDefaultMode),
		}},
	}
	return &vol, &mount
}

// withManagedOIDC sets each provider's file variable just before PORT, which
// appEnv always appends last. A value the service set itself gives way, as on
// Render, which sets the variable and tells users not to: the container entry
// replaces a literal of the same name and beats every envFrom key.
func withManagedOIDC(env []corev1.EnvVar, providers []appv1alpha1.ManagedOIDCProvider) []corev1.EnvVar {
	if len(providers) == 0 || len(env) == 0 {
		return env
	}
	owned := func(e corev1.EnvVar) bool {
		return slices.ContainsFunc(providers, func(p appv1alpha1.ManagedOIDCProvider) bool { return p.FileEnv == e.Name })
	}
	out := slices.DeleteFunc(slices.Clone(env[:len(env)-1]), owned)
	for _, p := range providers {
		out = append(out, corev1.EnvVar{Name: p.FileEnv, Value: p.FileEnvPath()})
	}
	return append(out, env[len(env)-1])
}

// withManagedOIDCPod adds m's token directory and file variables to tmpl's
// app container (an instance's or a cron run's pod template), and, on the
// shared Secret's, the inputs annotation of GCP and of MongoDB Atlas when it
// mounts their files; a template without them carries no such annotation.
func withManagedOIDCPod(tmpl *corev1.PodTemplateSpec, app *appv1alpha1.App, m oidcMounts) {
	delete(tmpl.Annotations, managedOIDCGCPAnnotation)
	delete(tmpl.Annotations, managedOIDCAtlasAnnotation)
	vol, mount := managedOIDCVolume(app, m)
	if vol == nil {
		return
	}
	spec := &tmpl.Spec
	i := slices.IndexFunc(spec.Containers, func(c corev1.Container) bool { return c.Name == appContainerName })
	if i < 0 {
		return
	}
	c := &spec.Containers[i]
	c.Env = withManagedOIDC(c.Env, m.providers)
	c.VolumeMounts = append(c.VolumeMounts, *mount)
	spec.Volumes = append(spec.Volumes, *vol)
	if m.instanceTokens {
		return
	}
	if m.gcp != nil {
		annotateOIDCInputs(tmpl, managedOIDCGCPAnnotation, m.gcp)
	}
	if m.atlas != nil {
		annotateOIDCInputs(tmpl, managedOIDCAtlasAnnotation, m.atlas)
	}
}

// annotateOIDCInputs records a provider's inputs on tmpl under key.
func annotateOIDCInputs(tmpl *corev1.PodTemplateSpec, key string, inputs any) {
	encoded, _ := json.Marshal(inputs) // a struct of strings always encodes
	if tmpl.Annotations == nil {
		tmpl.Annotations = map[string]string{}
	}
	tmpl.Annotations[key] = string(encoded)
}
