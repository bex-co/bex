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

package logforward

import (
	"context"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Resource is a streamable resource of a workspace.
type Resource struct {
	// ID is the public id the settings are keyed by (srv-, dpg-, red-, or a
	// Postgres read replica's `<dpg- id>-ro-<key>`).
	ID string
	// Slug is the name the line carries: the syslog HOSTNAME, Loggly's
	// render_service and Coralogix's application_name.
	Slug string
	// Type is the type word of the line's app name.
	Type string
	// Parent is a read replica's Postgres, whose override the replica's lines
	// follow when the replica has none of its own; "" for any other resource.
	Parent string
}

// Kinds of Loki stream a resource is found by.
const (
	kindApp      = "app"
	kindDatabase = "database"
	kindKeyValue = "keyvalue"
)

// Directory is a workspace's resources by the Loki label that names them:
// workspace id, then kind + "/" + label value.
type Directory map[string]map[string]Resource

// Lister reads the resources of every workspace.
type Lister interface {
	Resources(ctx context.Context) (Directory, error)
}

func dirKey(kind, name string) string { return kind + "/" + name }

// resource finds the resource a Loki line belongs to, by the labels the log
// shipper put on its stream (log-shipper.yaml): `app` for an application,
// `database` for Postgres (a read replica's cluster name extends the
// database's), `keyvalue` for Key Value. A Postgres's lines are type app, as
// Render's are, since w6/326, and were type postgres before. A line of an
// application's sidecar or init container is not the application's own and
// is not streamed.
func (d Directory) resource(ws string, labels map[string]string) (Resource, bool) {
	byName := d[ws]
	typ := labels["type"]
	if typ == "app" && labels["database"] != "" {
		typ = "postgres"
	}
	switch typ {
	case "app":
		if c := labels["container"]; c != "" && c != core.AppContainer {
			return Resource{}, false
		}
		r, ok := byName[dirKey(kindApp, labels["app"])]
		return r, ok
	case "postgres":
		// A Postgres's and each read replica's CNPG cluster is a key of its
		// own; a cluster no key names (a replica being removed) is its
		// Postgres's, whose name it extends.
		name := labels["database"]
		if r, ok := byName[dirKey(kindDatabase, name)]; ok {
			return r, true
		}
		var best Resource
		for k, r := range byName {
			if id, ok := strings.CutPrefix(k, kindDatabase+"/"); ok && r.Parent == "" && strings.HasPrefix(name, id+"-") && len(id) > len(best.ID) {
				best = r
			}
		}
		return best, best.ID != ""
	case "keyvalue":
		r, ok := byName[dirKey(kindKeyValue, labels["keyvalue"])]
		return r, ok
	}
	return Resource{}, false
}

// K8sLister lists resources from the cluster's App, Database and KeyValue
// objects. Static sites emit no logs and are left out (ADR129 D2).
type K8sLister struct{ Client client.Reader }

var appTypeWords = map[string]string{
	"": "web", appv1alpha1.TypeWebService: "web", appv1alpha1.TypePrivateService: "pserv",
	appv1alpha1.TypeBackgroundWorker: "worker", appv1alpha1.TypeCronJob: "cron",
}

// Resources implements Lister.
func (k K8sLister) Resources(ctx context.Context) (Directory, error) {
	out := Directory{}
	add := func(ws, key string, r Resource) {
		if ws == "" || r.ID == "" {
			return
		}
		if out[ws] == nil {
			out[ws] = map[string]Resource{}
		}
		out[ws][key] = r
	}
	var apps appv1alpha1.AppList
	if err := k.Client.List(ctx, &apps); err != nil {
		return nil, err
	}
	// A build source carrier is built, never run, and has no logs to stream.
	apps.Items = core.ServiceApps(apps.Items)
	for i := range apps.Items {
		a := &apps.Items[i]
		word, ok := appTypeWords[a.Spec.Type]
		if !ok {
			continue
		}
		add(a.Labels[core.LabelTenant], dirKey(kindApp, a.Name), Resource{ID: core.AppPublicID(a), Slug: core.AppPublicName(a), Type: word})
	}
	var dbs appv1alpha1.DatabaseList
	if err := k.Client.List(ctx, &dbs); err != nil {
		return nil, err
	}
	for i := range dbs.Items {
		d := &dbs.Items[i]
		ws, slug := d.Labels[core.LabelTenant], datastoreSlug(d.Spec.Name, d.Name)
		add(ws, dirKey(kindDatabase, d.Name), Resource{ID: d.Name, Slug: slug, Type: "postgres"})
		// Each read replica is a resource of its own, so its override applies
		// to its lines and not to its Postgres's. Its slug is its Postgres's
		// and its own key, which a rename of the replica keeps (w6/m1160).
		for _, r := range d.Spec.ReadReplicas {
			replica := core.ReadReplicaID(d.Name, r.IDKey())
			add(ws, dirKey(kindDatabase, appv1alpha1.ReadReplicaClusterName(d.Name, r.IDKey())), Resource{
				ID: replica, Slug: hostnameOr(slug+"-"+r.IDKey(), replica), Type: "postgres", Parent: d.Name,
			})
		}
	}
	var kvs appv1alpha1.KeyValueList
	if err := k.Client.List(ctx, &kvs); err != nil {
		return nil, err
	}
	for i := range kvs.Items {
		kv := &kvs.Items[i]
		add(kv.Labels[core.LabelTenant], dirKey(kindKeyValue, kv.Name), Resource{ID: kv.Name, Slug: datastoreSlug(kv.Spec.Name, kv.Name), Type: "keyvalue"})
	}
	return out, nil
}

// datastoreSlug is the slug of a Postgres or Key Value: its name, which is
// whatever its owner typed (core.CheckTypedName) where a service's is a slug
// already, with a hyphen for each run of spaces.
func datastoreSlug(name, id string) string {
	return hostnameOr(strings.Join(strings.Fields(name), "-"), id)
}

// hostnameOr is slug, or id for a slug a syslog header cannot hold whole
// ("données", 300 characters, or none), since what header would leave of it
// names nothing.
func hostnameOr(slug, id string) string {
	if header(slug, 255) != slug {
		return id
	}
	return slug
}
