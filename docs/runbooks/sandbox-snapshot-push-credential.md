# Sandbox snapshot push credential

The snapshot commit Jobs save a sandbox's disk to Zot as `bex-sandbox-committer`, a user that acts on `snapshots/**` only ([ADR042 D5](../ADR042-sandbox-cluster-substrate.md#d5--snapshot-semantics-v1-is-rootfs-only-memory-hibernation-is-a-watch-item)). The operator owns all of it when `BEX_SANDBOX_METER_CREDS=1` (`lego/operator/internal/registry/snapshot_push_creds.go`), so an install or a rebuild needs no step here:

- the password, in `bex-registry/bex-sandbox-registry` (`committer-username`, `committer-password`);
- the user's hash and grants, in `zot-htpasswd` and `zot-config`;
- the Jobs' docker config, `opensandbox-snapshot/bex-snapshot-push`, written once Zot accepts the user.

It checks them when it starts and every 10 minutes, and every 30 seconds while something is missing. Without that variable nothing is minted, and `bex-snapshot-push` is yours to create.

## Check it

Names the user, never the password:

```bash
kubectl -n opensandbox-snapshot get secret bex-snapshot-push -o json |
  jq -r '.data[".dockerconfigjson"] | @base64d | fromjson | .auths | map_values(.username)'
```

Anything but `bex-sandbox-committer` means the operator has not finished. Its log says why (`ensuring the sandbox meter registry credentials failed`): `zot does not accept bex-sandbox-committer on … yet` passes within a minute or two of the first start, and `secrets "bex-snapshot-push" is forbidden` lasts until the controller's chart has made the RoleBinding `bex-operator-snapshot-push`.

## Before you roll the operator back

An operator from before 2026-12-28 does not know this user and takes its grant off every workspace's `snapshots/<ns>/**` pattern as it starts, while `bex-snapshot-push` still names it. Every suspension and snapshot in those workspaces then fails with a 403 until the Secret names a user that operator keeps. Give the Jobs the importer's credential, which has the same scope and no delete, right after the rollback:

```bash
kubectl -n bex-registry get secret bex-sandbox-registry -o json | jq '
  (.data["importer-username"] | @base64d) as $user | (.data["importer-password"] | @base64d) as $password |
  {auths: {"zot.bex-registry.svc:5000": {username: $user, password: $password, auth: ($user + ":" + $password | @base64)}}} as $config |
  {apiVersion: "v1", kind: "Secret", type: "kubernetes.io/dockerconfigjson",
   metadata: {name: "bex-snapshot-push", namespace: "opensandbox-snapshot"},
   data: {".dockerconfigjson": ($config | tojson | @base64)}}' | kubectl replace -f -
```

Without delete, a save of a sandbox with Docker's data logs `Could not delete the tag pending-…` and succeeds; the leftover tags leave with the sandbox. Do not use `bex-builder` here: its grant is every repository.

Nothing undoes this by hand. The next operator that knows `bex-sandbox-committer` grants it again and puts it back in the Secret.

## Rotate it

Remove the password, and the operator's next pass makes a new one and writes it to all three places:

```bash
kubectl -n bex-registry patch secret bex-sandbox-registry --type json -p '[{"op": "remove", "path": "/data/committer-password"}]'
kubectl -n bex-system rollout restart deployment bex-controller-manager # or wait up to 10 minutes
```

A save that starts in the seconds between the new hash and the new Secret is refused at login, and the controller tries it again. `scripts/registry-secrets.sh`, which rotates `bex-builder`, keeps this user and the operator's other ones.
