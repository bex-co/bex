# Runbook: workspace-scoped registry and static-prefix identity migration

**Status:** finished; there is nothing left to run. Written 2026-08-18 (`w2/m75`), its last phase ran on production on 2026-10-29 ([ADR055](../ADR055-security-review-round4.md) F2/F3), and the tool and the operator code it used were deleted on 2026-12-25 (`w27/m1140`, commit `53700fc778`).

It moved Apps whose Zot repository, htpasswd user, pull Secret or static-site prefix was still named by the bare `metadata.name` onto the workspace-scoped names of [ADR074](../ADR074-workspace-scoped-artifact-identity.md), in four phases: inventory; copy, verify and tombstone; redeploy; delete the old repositories and objects.

## An installation that still has the old names

A self-hosted bex needs it only when an App that carries the `app.bex.co/workspace` label was last deployed by an operator older than 2026-08-18. Such an App's image reference has no workspace id in it:

```bash
kubectl get apps.app.bex.co -A -L app.bex.co/workspace \
  -o custom-columns=NS:.metadata.namespace,NAME:.metadata.name,PREFIX:.status.staticPrefix,IMAGE:.status.image
```

Deploy that App again right after the upgrade: its new build or publish goes under the workspace-scoped name, and until then its instances cannot pull the old image onto another node. To keep its earlier images or static files as well, run the migration from commit `1528a8dd18`, which still has `lego/operator/cmd/registry-migrate`, the operator's dual-read and the four phases with their checks:

```bash
git show 1528a8dd18:docs/runbooks/registry-static-identity-migration.md
```

An App without the label keeps its bare names on every version and is never migrated.
