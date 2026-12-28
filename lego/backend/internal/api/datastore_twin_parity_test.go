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
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// twinWrites counts the write verbs a datastore service issues, so a test can
// assert HOW a setter writes rather than only what it wrote.
type twinWrites struct{ patches, updates int }

// twinRace stands in for whatever writes a datastore between a verb's read and
// its write: change runs once, against the stored object, before the verb's
// first write goes through, and while conflicts lasts each write answers the
// 409 an optimistic-lock patch gets for a stale resourceVersion.
type twinRace struct {
	change    func(ctx context.Context, c client.Client, stored client.Object) error
	conflicts int
}

func (r *twinRace) before(ctx context.Context, c client.Client, obj client.Object) error {
	if r == nil {
		return nil
	}
	if change := r.change; change != nil {
		r.change = nil
		stored := obj.DeepCopyObject().(client.Object)
		if err := c.Get(ctx, client.ObjectKeyFromObject(obj), stored); err != nil {
			return err
		}
		if err := change(ctx, c, stored); err != nil {
			return err
		}
	}
	if r.conflicts > 0 {
		r.conflicts--
		return apierrors.NewConflict(schema.GroupResource{Group: "app.bex.co"}, obj.GetName(), errors.New("the object has been modified"))
	}
	return nil
}

func recordingClient(rec *twinWrites, objs ...client.Object) client.Client {
	return racingTwinClient(rec, nil, objs...)
}

func racingTwinClient(rec *twinWrites, race *twinRace, objs ...client.Object) client.Client {
	return fake.NewClientBuilder().
		WithScheme(testScheme()).
		WithObjects(objs...).
		WithInterceptorFuncs(interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
				rec.patches++
				if err := race.before(ctx, c, obj); err != nil {
					return err
				}
				return c.Patch(ctx, obj, p, opts...)
			},
			Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				rec.updates++
				if err := race.before(ctx, c, obj); err != nil {
					return err
				}
				return c.Update(ctx, obj, opts...)
			},
		}).
		Build()
}

// concurrentWrite is a write that lands between a verb's read and its write,
// as the operator's status does: one that must survive the verb's.
func concurrentWrite(ctx context.Context, c client.Client, stored client.Object) error {
	annotations := stored.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations["test.bex.co/concurrent"] = "kept"
	stored.SetAnnotations(annotations)
	return c.Update(ctx, stored)
}

// deleteStore deletes the datastore between a verb's read and its write.
func deleteStore(ctx context.Context, c client.Client, stored client.Object) error {
	return c.Delete(ctx, stored)
}

func twinObjects(name string) (*appv1alpha1.Database, *appv1alpha1.KeyValue) {
	meta := metav1.ObjectMeta{Name: name, Namespace: "default", Labels: map[string]string{core.LabelTenant: "user-a"}}
	return &appv1alpha1.Database{ObjectMeta: meta}, &appv1alpha1.KeyValue{ObjectMeta: *meta.DeepCopy()}
}

// twinCase is one write verb, the same call on both twins.
type twinCase struct {
	verb string
	pg   func(context.Context, *postgres.Service) error
	kv   func(context.Context, *keyvalue.Service) error
}

const twinName = "twin"

// twinPlacementCases are the project and environment placement writes the
// environments and projects fan-outs call on both twins, each run on a store in
// project prj-existing and environment evm-existing.
var twinPlacementCases = []twinCase{
	{
		verb: "SetProjectID",
		pg: func(ctx context.Context, s *postgres.Service) error {
			return s.SetProjectID(ctx, twinName, "evm-existing", "prj-1")
		},
		kv: func(ctx context.Context, s *keyvalue.Service) error {
			return s.SetProjectID(ctx, twinName, "evm-existing", "prj-1")
		},
	},
	{
		verb: "SetProjectID (clearing)",
		pg: func(ctx context.Context, s *postgres.Service) error {
			return s.SetProjectID(ctx, twinName, "evm-existing", "")
		},
		kv: func(ctx context.Context, s *keyvalue.Service) error {
			return s.SetProjectID(ctx, twinName, "evm-existing", "")
		},
	},
	{
		verb: "RepairProjectID",
		pg: func(ctx context.Context, s *postgres.Service) error {
			return s.RepairProjectID(ctx, twinName, "evm-existing", "prj-1")
		},
		kv: func(ctx context.Context, s *keyvalue.Service) error {
			return s.RepairProjectID(ctx, twinName, "evm-existing", "prj-1")
		},
	},
	{
		verb: "ClearProjectID",
		pg: func(ctx context.Context, s *postgres.Service) error {
			return s.ClearProjectID(ctx, twinName, "prj-existing")
		},
		kv: func(ctx context.Context, s *keyvalue.Service) error {
			return s.ClearProjectID(ctx, twinName, "prj-existing")
		},
	},
	{
		verb: "SetEnvironmentID",
		pg: func(ctx context.Context, s *postgres.Service) error {
			return s.SetEnvironmentID(ctx, twinName, "evm-existing", "evm-1")
		},
		kv: func(ctx context.Context, s *keyvalue.Service) error {
			return s.SetEnvironmentID(ctx, twinName, "evm-existing", "evm-1")
		},
	},
	{
		verb: "ClearEnvironmentID",
		pg: func(ctx context.Context, s *postgres.Service) error {
			return s.ClearEnvironmentID(ctx, twinName, "evm-existing")
		},
		kv: func(ctx context.Context, s *keyvalue.Service) error {
			return s.ClearEnvironmentID(ctx, twinName, "evm-existing")
		},
	},
	{
		verb: "Ungroup",
		pg:   func(ctx context.Context, s *postgres.Service) error { return s.Ungroup(ctx, twinName, "evm-existing") },
		kv:   func(ctx context.Context, s *keyvalue.Service) error { return s.Ungroup(ctx, twinName, "evm-existing") },
	},
	{
		verb: "SetEnvironmentIPAllowList",
		pg: func(ctx context.Context, s *postgres.Service) error {
			return s.SetEnvironmentIPAllowList(ctx, twinName, "evm-existing", []string{"10.0.0.0/8"})
		},
		kv: func(ctx context.Context, s *keyvalue.Service) error {
			return s.SetEnvironmentIPAllowList(ctx, twinName, "evm-existing", []string{"10.0.0.0/8"})
		},
	},
	{
		verb: "SetEnvironmentIsolation",
		pg: func(ctx context.Context, s *postgres.Service) error {
			return s.SetEnvironmentIsolation(ctx, twinName, "evm-existing", true)
		},
		kv: func(ctx context.Context, s *keyvalue.Service) error {
			return s.SetEnvironmentIsolation(ctx, twinName, "evm-existing", true)
		},
	},
}

// twinSuspendCases are the lifecycle verbs both twins answer. from is
// spec.suspended on a store the verb changes.
var twinSuspendCases = []struct {
	twinCase
	from bool
}{
	{twinCase{
		verb: "Suspend",
		pg:   func(ctx context.Context, s *postgres.Service) error { _, err := s.Suspend(ctx, twinName); return err },
		kv:   func(ctx context.Context, s *keyvalue.Service) error { _, err := s.Suspend(ctx, twinName); return err },
	}, false},
	{twinCase{
		verb: "Resume",
		pg:   func(ctx context.Context, s *postgres.Service) error { _, err := s.Resume(ctx, twinName); return err },
		kv:   func(ctx context.Context, s *keyvalue.Service) error { _, err := s.Resume(ctx, twinName); return err },
	}, true},
}

// twinMethodsApart are the exported methods both services have that no case
// above runs, each with why. A method both gain later fails
// TestDatastoreTwinWritesAllHaveACase until it has a case or a line here.
var twinMethodsApart = map[string]string{
	"ActionCapabilities":      "a read: the actions a caller may take",
	"GetIPAllowList":          "a read",
	"GraphQLMutation":         "wiring: the GraphQL schema's fields",
	"GraphQLQuery":            "wiring: the GraphQL schema's fields",
	"InstanceTypes":           "a read: the plan catalog",
	"RegisterMCP":             "wiring: the MCP tools",
	"RegisterREST":            "wiring: the REST routes",
	"SetIPAllowList":          "a setting write, apart on purpose: Key Value locks, Postgres sends a plain merge patch (w22/149, w1/m1205)",
	"SetPlan":                 "a setting write, apart on purpose: Postgres's plan change carries its own free-slot and storage checks (w22/149)",
	"SetPlanDryRun":           "SetPlan's preview, which writes nothing",
	"SetWorkspaceIPAllowList": "one core.PatchEach fan-out on both (w9/m388)",
}

// twinRun is what a verb left on one twin: its answer, the write calls it
// issued, the audit rows it recorded and the stored object, nil once deleted.
type twinRun struct {
	err    error
	writes twinWrites
	audit  fakeAuditSink
	stored client.Object
}

// twinSetup places a store before a verb runs on it.
type twinSetup func(labels map[string]string, suspended *bool)

func inPlacement(labels map[string]string, _ *bool) {
	labels[core.LabelProject] = "prj-existing"
	labels[core.LabelEnvironment] = "evm-existing"
}

// runTwins runs c on a Postgres and a Key Value placed alike by setup, each
// against its own client and, when race is set, its own copy of the race.
func runTwins(t *testing.T, ctx context.Context, c twinCase, setup twinSetup, race *twinRace) (pg, kv twinRun) {
	t.Helper()
	db, store := twinObjects(twinName)
	setup(db.Labels, &db.Spec.Suspended)
	setup(store.Labels, &store.Spec.Suspended)

	run := func(obj client.Object, call func(*core.Base) error) twinRun {
		var r twinRun
		var raceCopy *twinRace
		if race != nil {
			copied := *race
			raceCopy = &copied
		}
		cl := racingTwinClient(&r.writes, raceCopy, obj)
		r.err = call(&core.Base{Client: cl, Namespace: "default", Audit: &r.audit})
		stored := obj.DeepCopyObject().(client.Object)
		switch err := cl.Get(ctx, client.ObjectKeyFromObject(obj), stored); {
		case err == nil:
			r.stored = stored
		case !apierrors.IsNotFound(err):
			t.Fatalf("reading back %s: %v", c.verb, err)
		}
		return r
	}
	pg = run(db, func(b *core.Base) error { return c.pg(ctx, &postgres.Service{Base: b}) })
	kv = run(store, func(b *core.Base) error { return c.kv(ctx, &keyvalue.Service{Base: b}) })
	return pg, kv
}

// twinPlacement is a stored datastore's placement: what the placement writes
// change, read the same way on both twins.
type twinPlacement struct {
	project, environment, isolation string
	environmentIPs                  []string
}

func placementOf(obj client.Object) twinPlacement {
	labels := obj.GetLabels()
	p := twinPlacement{project: labels[core.LabelProject], environment: labels[core.LabelEnvironment], isolation: labels[core.LabelNetworkIsolation]}
	switch o := obj.(type) {
	case *appv1alpha1.Database:
		p.environmentIPs = o.Spec.EnvironmentIPAllowList
	case *appv1alpha1.KeyValue:
		p.environmentIPs = o.Spec.EnvironmentIPAllowList
	}
	return p
}

func suspendedOf(obj client.Object) bool {
	switch o := obj.(type) {
	case *appv1alpha1.Database:
		return o.Spec.Suspended
	case *appv1alpha1.KeyValue:
		return o.Spec.Suspended
	}
	return false
}

// twinReply is the public answer a verb's error gets, its kind's name written
// <kind>, so the two twins' answers compare equal when they say the same thing
// about their own kind. resource is the kind a not-found names.
type twinReply struct {
	status        int
	message, code string
	resource      string
}

func replyOf(err error, kind string) twinReply {
	status, message, code := core.ErrorReply(err)
	resource := core.NotFoundResource(err)
	if resource == kind {
		resource = "<kind>"
	}
	return twinReply{status: status, message: strings.ReplaceAll(message, kind, "<kind>"), code: code, resource: resource}
}

// TestDatastoreTwinsShareWriteMechanics holds Postgres and Key Value to the same
// write semantics for the verbs the environments/projects fan-out calls on both.
// They are the same product shape implemented twice and had already drifted:
// Postgres merge-patched while Key Value sent a whole-object Update, so the
// identical operation carried last-writer-wins semantics on one resource and
// targeted-merge semantics on the other, against an operator that writes status
// concurrently.
//
// This lives at the composition root because it is a claim about the two
// features together — neither package can make it alone.
func TestDatastoreTwinsShareWriteMechanics(t *testing.T) {
	for _, c := range twinPlacementCases {
		t.Run(c.verb, func(t *testing.T) {
			pg, kv := runTwins(t, t.Context(), c, inPlacement, nil)
			for _, w := range []struct {
				resource string
				run      twinRun
			}{{"postgres", pg}, {"keyvalue", kv}} {
				if w.run.err != nil {
					t.Fatalf("%s %s: %v", w.resource, c.verb, w.run.err)
				}
				if w.run.writes.updates != 0 {
					t.Errorf("%s %s issued %d whole-object Update(s); the fan-out verbs must merge-patch",
						w.resource, c.verb, w.run.writes.updates)
				}
				if w.run.writes.patches == 0 {
					t.Errorf("%s %s wrote nothing", w.resource, c.verb)
				}
			}
			if got, want := placementOf(kv.stored), placementOf(pg.stored); !reflect.DeepEqual(got, want) {
				t.Errorf("%s left Key Value at %+v and Postgres at %+v; the twins must land alike", c.verb, got, want)
			}
		})
	}
}

// TestDatastoreTwinsAnswerARaceAlike pins w22/149: the twins' conflict retry was
// written twice and had drifted, so a store deleted in the middle of a move
// answered "not found" on a Key Value and "Postgres not found" on a Postgres,
// and one that kept losing named itself "key value" on one and "Postgres" on
// the other. Each placement write, on each twin, must take one lost race in its
// stride, give up on races that keep coming in one conflict, and answer a store
// deleted meanwhile as its kind's lookup does.
func TestDatastoreTwinsAnswerARaceAlike(t *testing.T) {
	for _, c := range twinPlacementCases {
		t.Run(c.verb+" retries one lost race", func(t *testing.T) {
			calm, _ := runTwins(t, t.Context(), c, inPlacement, nil)
			pg, kv := runTwins(t, t.Context(), c, inPlacement, &twinRace{change: concurrentWrite, conflicts: 1})
			for _, w := range []struct {
				resource string
				run      twinRun
			}{{"postgres", pg}, {"keyvalue", kv}} {
				if w.run.err != nil {
					t.Fatalf("%s %s after one lost race: %v", w.resource, c.verb, w.run.err)
				}
				if got := w.run.stored.GetAnnotations()["test.bex.co/concurrent"]; got != "kept" {
					t.Errorf("%s %s overwrote the write that won the race", w.resource, c.verb)
				}
				if got, want := placementOf(w.run.stored), placementOf(calm.stored); !reflect.DeepEqual(got, want) {
					t.Errorf("%s %s after a lost race left %+v, want %+v as without one", w.resource, c.verb, got, want)
				}
			}
		})
		t.Run(c.verb+" answers races that keep coming alike", func(t *testing.T) {
			pg, kv := runTwins(t, t.Context(), c, inPlacement, &twinRace{conflicts: 1000})
			pgReply, kvReply := replyOf(pg.err, "Postgres"), replyOf(kv.err, "Key Value")
			if pgReply.status != http.StatusConflict || apierrors.IsConflict(pg.err) || apierrors.IsConflict(kv.err) {
				t.Fatalf("%s: Postgres answered %v, Key Value %v; want a public 409 conflict, never the raw Kubernetes one", c.verb, pg.err, kv.err)
			}
			if kvReply != pgReply {
				t.Errorf("%s: Key Value answered %+v, Postgres %+v", c.verb, kvReply, pgReply)
			}
		})
		t.Run(c.verb+" answers a store deleted meanwhile as its lookup does", func(t *testing.T) {
			pg, kv := runTwins(t, t.Context(), c, inPlacement, &twinRace{change: deleteStore, conflicts: 1})
			pgReply, kvReply := replyOf(pg.err, "Postgres"), replyOf(kv.err, "Key Value")
			if pgReply.status != http.StatusNotFound || pgReply.resource != "<kind>" {
				t.Fatalf("%s on a Postgres deleted meanwhile = %v (%+v), want the not-found that names its kind", c.verb, pg.err, pgReply)
			}
			if kvReply != pgReply {
				t.Errorf("%s: Key Value answered %+v, Postgres %+v", c.verb, kvReply, pgReply)
			}
		})
	}
}

// TestDatastoreTwinsSuspendBesideAnotherWrite: a Suspend or a Resume sends a
// merge patch of spec.suspended alone on both twins, so a write that lands
// between its read and its write (the operator's status) neither fails it nor
// is overwritten by it. A whole-object Update loses to it, which each
// package's own tests did not notice on Postgres.
func TestDatastoreTwinsSuspendBesideAnotherWrite(t *testing.T) {
	for _, c := range twinSuspendCases {
		t.Run(c.verb, func(t *testing.T) {
			from := func(_ map[string]string, suspended *bool) { *suspended = c.from }
			pg, kv := runTwins(t, t.Context(), c.twinCase, from, &twinRace{change: concurrentWrite})
			for _, w := range []struct {
				resource string
				run      twinRun
			}{{"postgres", pg}, {"keyvalue", kv}} {
				if w.run.err != nil {
					t.Fatalf("%s %s beside a concurrent write: %v", w.resource, c.verb, w.run.err)
				}
				if w.run.writes.updates != 0 {
					t.Errorf("%s %s issued %d whole-object Update(s); it must merge-patch spec.suspended", w.resource, c.verb, w.run.writes.updates)
				}
				if got := w.run.stored.GetAnnotations()["test.bex.co/concurrent"]; got != "kept" {
					t.Errorf("%s %s overwrote the concurrent write", w.resource, c.verb)
				}
				if suspendedOf(w.run.stored) == c.from {
					t.Errorf("%s %s did not land", w.resource, c.verb)
				}
			}
		})
	}
}

// TestDatastoreTwinsRecordOneRowPerSuspendThatChangesSomething: a Suspend of a
// suspended store, or a Resume of a running one, changes nothing and records
// no audit row on either twin, as a service's does (w22/149: a Key Value
// recorded one). One that changes the store records exactly one, under its
// own verb.
func TestDatastoreTwinsRecordOneRowPerSuspendThatChangesSomething(t *testing.T) {
	ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "client-1", Method: "session"})
	for _, c := range twinSuspendCases {
		for _, changes := range []bool{false, true} {
			name := c.verb + " that changes nothing"
			if changes {
				name = c.verb + " that changes the store"
			}
			t.Run(name, func(t *testing.T) {
				from := func(_ map[string]string, suspended *bool) { *suspended = c.from == changes }
				pg, kv := runTwins(t, ctx, c.twinCase, from, nil)
				for _, w := range []struct {
					resource, verb, target string
					run                    twinRun
				}{
					{"postgres", "postgres." + c.verb, core.DatabaseTarget(twinName), pg},
					{"keyvalue", "keyvalue." + c.verb, core.KeyValueTarget(twinName), kv},
				} {
					if w.run.err != nil {
						t.Fatalf("%s %s: %v", w.resource, c.verb, w.run.err)
					}
					var allowed []core.AuditEvent
					for _, ev := range w.run.audit.events {
						if ev.Outcome == core.AuditAllowed {
							allowed = append(allowed, ev)
						}
					}
					switch {
					case !changes && len(allowed) != 0:
						t.Errorf("%s %s that changes nothing recorded %+v, want no row", w.resource, c.verb, allowed)
					case changes && (len(allowed) != 1 || allowed[0].Verb != w.verb || allowed[0].Target != w.target ||
						allowed[0].Relation != core.RelCanOperate):
						t.Errorf("%s %s recorded %+v, want one %s row on %s", w.resource, c.verb, allowed, w.verb, w.target)
					}
				}
			})
		}
	}
}

// TestDatastoreTwinWritesAllHaveACase: every exported method both services
// have is run on both by a case above, or says in twinMethodsApart why not.
// A write added to both without one is a third copy nobody holds alike.
func TestDatastoreTwinWritesAllHaveACase(t *testing.T) {
	own := func(v any) map[string]bool {
		promoted := map[string]bool{}
		for m := range reflect.TypeFor[*core.Base]().Methods() {
			promoted[m.Name] = true
		}
		out := map[string]bool{}
		for m := range reflect.TypeOf(v).Methods() {
			if !promoted[m.Name] {
				out[m.Name] = true
			}
		}
		return out
	}
	pg, kv := own(&postgres.Service{}), own(&keyvalue.Service{})
	covered := map[string]bool{}
	for _, c := range twinPlacementCases {
		covered[strings.Fields(c.verb)[0]] = true
	}
	for _, c := range twinSuspendCases {
		covered[c.verb] = true
	}
	var shared []string
	for name := range pg {
		if kv[name] {
			shared = append(shared, name)
		}
	}
	slices.Sort(shared)
	for _, name := range shared {
		reason, apart := twinMethodsApart[name]
		switch {
		case covered[name] && apart:
			t.Errorf("%s has a case and a line in twinMethodsApart; drop the line", name)
		case !covered[name] && reason == "":
			t.Errorf("both datastore services have %s, but no twin case runs it on both; add one, or say why not in twinMethodsApart", name)
		}
	}
	for name := range twinMethodsApart {
		if !pg[name] || !kv[name] {
			t.Errorf("twinMethodsApart names %s, which is not a method of both services", name)
		}
	}
	for name := range covered {
		if !pg[name] || !kv[name] {
			t.Errorf("a twin case runs %s, which is not a method of both services", name)
		}
	}
}

// TestDatastoreTwinsSkipUnchangedEnvironmentAllowList keeps the short-circuit
// that avoids resourceVersion churn when the projected layer is already
// correct, on both twins.
func TestDatastoreTwinsSkipUnchangedEnvironmentAllowList(t *testing.T) {
	cidrs := []string{"10.0.0.0/8"}
	db, kv := twinObjects(twinName)
	db.Labels[core.LabelEnvironment] = "evm-existing"
	kv.Labels[core.LabelEnvironment] = "evm-existing"
	db.Spec.EnvironmentIPAllowList = cidrs
	kv.Spec.EnvironmentIPAllowList = cidrs

	var pgWrites twinWrites
	pgClient := recordingClient(&pgWrites, db)
	if err := (&postgres.Service{Base: &core.Base{Client: pgClient, Namespace: "default"}}).
		SetEnvironmentIPAllowList(t.Context(), twinName, "evm-existing", cidrs); err != nil {
		t.Fatal(err)
	}

	var kvWrites twinWrites
	kvClient := recordingClient(&kvWrites, kv)
	if err := (&keyvalue.Service{Base: &core.Base{Client: kvClient, Namespace: "default"}}).
		SetEnvironmentIPAllowList(t.Context(), twinName, "evm-existing", cidrs); err != nil {
		t.Fatal(err)
	}

	if pgWrites != (twinWrites{}) || kvWrites != (twinWrites{}) {
		t.Fatalf("an unchanged allowlist wrote: postgres%+v keyvalue%+v", pgWrites, kvWrites)
	}
}
