# Runbook: move the registry's images onto an encrypted volume

**Status:** written 2026-12-28 for [w4/m714/t004](../../.pm/w4/README.md). Every step has run on production: the cutover on 2026-12-29 at 13:23 UTC, with Zot down for 31 seconds, and step 6 on 2027-01-01.

A registry installed today starts encrypted: `deploy/gitops/base/zot.yaml` names the LUKS class, and the deploy mints the passphrase first ([ADR130 D6](../ADR130-registry-storage-ownership-and-capacity.md)). This runbook is for a registry whose claim `zot-pvc-zot-0` is still on a plain class. A claim's class is immutable and the CSI driver encrypts only a new volume, so the images are copied onto a new one, and the claim is made again on it under the same name.

**What it costs:** Zot is down for the cutover, 31 seconds on production (measured below). Running services keep running. An instance that starts in that time waits for its image, and a build that pushes in it retries. Everything before the cutover runs with Zot serving.

**What it keeps:** the old volume, whole, until you delete it in step 6.

Every command uses the admin kubeconfig (`bash scripts/ops/fetch-app-kubeconfig.sh <path outside the repo>`).

## 1. Make the encrypted volume

```bash
bash scripts/ops/registry-volume-secret.sh   # bex-registry/zot-pvc-zot-0-luks; kept if it exists
```

The volume is provisioned through a throwaway class that names that Secret outright, because `hcloud-volumes-luks` would name one after the temporary claim, and a volume's Secret reference can never change. `Retain` keeps the volume through the claims it passes between.

```bash
kubectl apply -f - <<'EOF'
apiVersion: storage.k8s.io/v1
kind: StorageClass
metadata:
  name: zot-volume-seed
provisioner: csi.hetzner.cloud
reclaimPolicy: Retain
volumeBindingMode: WaitForFirstConsumer
allowVolumeExpansion: true
parameters:
  csi.storage.k8s.io/node-publish-secret-name: zot-pvc-zot-0-luks
  csi.storage.k8s.io/node-publish-secret-namespace: bex-registry
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: zot-volume-copy
  namespace: bex-registry
spec:
  accessModes: [ReadWriteOnce]
  storageClassName: zot-volume-seed
  resources: {requests: {storage: 200Gi}} # the live claim's size
EOF
```

## 2. Copy while Zot serves

The pod runs on Zot's node, since both volumes attach to one server, and binds the live volume read-only. The claim source stays read-write: a read-only one makes the driver mount the device a second time, which the kernel refuses (`disk_backup.go`).

**While this pod exists, Zot can restart only on this node.** If `zot-0` goes `ContainerCreating` on another node, delete the copy pod at once.

```bash
kubectl apply -f - <<'EOF'
apiVersion: v1
kind: Pod
metadata:
  name: zot-volume-copy
  namespace: bex-registry
  labels: {bex.co/task: registry-volume-copy}
spec:
  restartPolicy: Never
  automountServiceAccountToken: false
  terminationGracePeriodSeconds: 5
  nodeSelector: {bex.co/pool: platform}
  tolerations:
    - {key: bex.co/platform, operator: Equal, value: "true", effect: NoSchedule}
  affinity:
    podAffinity:
      requiredDuringSchedulingIgnoredDuringExecution:
        - topologyKey: kubernetes.io/hostname
          labelSelector: {matchLabels: {app.kubernetes.io/name: zot}}
  containers:
    - name: copy
      image: docker.io/library/alpine:3.21@sha256:48b0309ca019d89d40f670aa1bc06e426dc0931948452e8491e3d65087abc07d
      command: [sh, -c, 'trap "exit 0" TERM; apk add --no-cache rsync >/dev/null && touch /tmp/ready; sleep infinity & wait']
      readinessProbe: {exec: {command: [test, -e, /tmp/ready]}, periodSeconds: 2}
      resources:
        requests: {cpu: 100m, memory: 128Mi}
        limits: {cpu: "1", memory: 512Mi}
      volumeMounts:
        - {name: old, mountPath: /old, readOnly: true}
        - {name: new, mountPath: /new}
  volumes:
    - {name: old, persistentVolumeClaim: {claimName: zot-pvc-zot-0}}
    - {name: new, persistentVolumeClaim: {claimName: zot-volume-copy}}
EOF
kubectl -n bex-registry wait pod/zot-volume-copy --for=condition=Ready --timeout=180s
```

Check that the new volume is encrypted before anything is written to it: `/new` must be a `/dev/mapper/…` device.

```bash
kubectl -n bex-registry exec zot-volume-copy -- grep -E ' /(old|new) ' /proc/mounts
```

Copy, at 60 MiB/s so that Zot keeps its share of the disk. `-H` matters: Zot stores a layer that several repositories share as hard links.

```bash
kubectl -n bex-registry exec zot-volume-copy -- sh -c \
  'nohup rsync -aHAX --numeric-ids --delete --exclude=/lost+found --stats --bwlimit=60m /old/ /new/ >/tmp/copy.log 2>&1 &'
```

## 3. Settle the volume's class

Once, after the first copy (done on production on 2026-12-29: `zot-volume-copy` is on `hcloud-volumes-luks`, so start at step 4). It takes the volume off the throwaway class, and it rehearses the rebind that the cutover repeats. Delete the copy pod first.

```bash
kubectl -n bex-registry delete pod zot-volume-copy --wait
new=$(kubectl -n bex-registry get pvc zot-volume-copy -o jsonpath='{.spec.volumeName}')
kubectl get pv "$new" -o jsonpath='{.spec.persistentVolumeReclaimPolicy}{"\n"}'   # must print Retain
kubectl -n bex-registry delete pvc zot-volume-copy --wait
kubectl patch pv "$new" --type merge -p '{"spec":{"storageClassName":"hcloud-volumes-luks","claimRef":{"namespace":"bex-registry","name":"zot-volume-copy","uid":null,"resourceVersion":null}}}'
kubectl apply -f - <<EOF
apiVersion: v1
kind: PersistentVolumeClaim
metadata: {name: zot-volume-copy, namespace: bex-registry}
spec:
  accessModes: [ReadWriteOnce]
  storageClassName: hcloud-volumes-luks
  volumeName: $new
  resources: {requests: {storage: 200Gi}}
EOF
kubectl -n bex-registry wait pvc/zot-volume-copy --for=jsonpath='{.status.phase}'=Bound --timeout=60s
kubectl delete storageclass zot-volume-seed
```

## 4. Cut over, in the quiet hour

**When:** 13:00–14:00 UTC. Read on production on 2026-12-28:

- Deploys, 42 days: 8 were created from 12:00 to 14:00 UTC, on 8 different days, against 30 from 03:00 to 04:00 UTC, the busiest hour.
- Registry pushes, 10 days: a mean of 1.9 manifests in the 13:00 UTC hour, the lowest of the day, against 7 to 20 in most others. Image pulls are lowest in that hour too.
- Sandbox and environment image builds, 14 days: none from 12:00 to 17:00 UTC.

Read it again if this is run months later: deploys by hour from `deploys.created_at`, pushes from Zot's access log in Loki (`{type="platform",service="zot"} |= "/manifests/" |= "\"method\":\"PUT\""`).

Start the copy pod again (step 2) and run the same `rsync` once more while Zot serves, so the last one has almost nothing to do. Start it at the top of the hour: on production it moved 16.3 GB in 265 s, nine hours after the first copy, and one sandbox snapshot pushed meanwhile was another 7 GB. Repeat it until a run moves next to nothing.

A platform deploy that is already building holds the checks below for up to half an hour. Push nothing to `main` yourself while you wait, since each push starts a run.

**Go only if all of these hold,** and check them again right before the block below. Otherwise wait, and if the hour ends, stop until the next day:

```bash
# No build, sandbox snapshot or image build is running: every count is 0.
kubectl get jobs -A -o json | jq '[.items[] | select((.metadata.namespace | test("^(bex-build|opensandbox-)")) or (.spec.template.spec.containers[0].command // [] | index("/usr/local/bin/image-committer"))) | .status.active // 0] | add // 0'
kubectl get builds.kpack.io -A -o json | jq '[.items[] | select(([.status.conditions[]? | select(.type == "Succeeded").status][0] // "Unknown") == "Unknown")] | length'
primary=$(kubectl -n bex-system get cluster.postgresql.cnpg.io bex-db -o jsonpath='{.status.currentPrimary}')
kubectl -n bex-system exec "$primary" -c postgres -- psql -U postgres -d bex -Atc "
  SELECT (SELECT count(*) FROM deploys WHERE finished_at IS NULL),
         (SELECT count(*) FROM agent_repo_environment_builds WHERE finished_at IS NULL),
         (SELECT count(*) FROM sandbox_builds WHERE finished_at IS NULL AND deleted_at IS NULL)"
# No platform deploy is running: prints nothing.
gh run list --workflow deploy.yml --limit 20 --json status,databaseId --jq '.[] | select(.status != "completed")'
# Zot is healthy and nobody has pushed in the last minute.
kubectl -n bex-registry get pod zot-0
kubectl -n bex-registry logs zot-0 --since=60s | grep -cE '"method":"(PUT|PATCH|POST)"'
```

Before the pause, keep the old volume and stop Argo CD from starting Zot again:

```bash
old=$(kubectl -n bex-registry get pvc zot-pvc-zot-0 -o jsonpath='{.spec.volumeName}')
new=$(kubectl -n bex-registry get pvc zot-volume-copy -o jsonpath='{.spec.volumeName}')
kubectl patch pv "$old" -p '{"spec":{"persistentVolumeReclaimPolicy":"Retain"}}'
kubectl get pv "$old" "$new" -o custom-columns=N:.metadata.name,P:.spec.persistentVolumeReclaimPolicy   # both Retain
kubectl -n argocd annotate application zot argocd.argoproj.io/skip-reconcile=true --overwrite
```

The pause, as one script (`bash cutover.sh "$old" "$new"`), so no step waits for a person. It stops at the first failure with both volumes whole; go to [Roll back](#roll-back).

```bash
set -euo pipefail
old=$1 new=$2 ns=bex-registry
date -u
kubectl -n $ns scale statefulset zot --replicas=0
kubectl -n $ns wait pod/zot-0 --for=delete --timeout=60s
kubectl -n $ns exec zot-volume-copy -- sh -ec '
  rsync -aHAX --numeric-ids --delete --exclude=/lost+found /old/ /new/
  for f in /old/*.db; do cmp "$f" "/new/${f##*/}"; done
  test -z "$(rsync -aHAXni --numeric-ids --delete --exclude=/lost+found /old/ /new/)"
  sync'
kubectl -n $ns delete pod zot-volume-copy --wait
kubectl -n $ns delete pvc zot-volume-copy zot-pvc-zot-0 --wait
kubectl patch pv "$new" --type merge -p '{"spec":{"claimRef":{"namespace":"bex-registry","name":"zot-pvc-zot-0","uid":null,"resourceVersion":null}}}'
kubectl apply -f - <<EOF
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: zot-pvc-zot-0
  namespace: $ns
  labels: {app.kubernetes.io/instance: zot, app.kubernetes.io/name: zot}
spec:
  accessModes: [ReadWriteOnce]
  storageClassName: hcloud-volumes-luks
  volumeName: $new
  resources: {requests: {storage: 200Gi}}
EOF
kubectl -n $ns wait pvc/zot-pvc-zot-0 --for=jsonpath='{.status.phase}'=Bound --timeout=60s
kubectl -n $ns scale statefulset zot --replicas=1
kubectl -n $ns rollout status statefulset/zot --timeout=180s
date -u
```

Production's pause, on 2026-12-29 with 43 GiB in 4,300 files, was 31 s from the scale-down (13:23:19 UTC) to Zot ready (13:23:50): Zot stopped in 3 s, the last `rsync` and the comparison took 4 s, the pod and claim swap 7 s, and Zot's start with the volume's attach 17 s. The first copy, that morning, had taken 974 s at 60 MiB/s with Zot serving.

**If the pause passes five minutes,** roll back: the approval covers a short one, and `ZotRegistryNotReady` pages at five.

## 5. Verify, then hand Zot back to Argo CD

- `/var/lib/registry` is encrypted: on `zot-0`'s node, `cryptsetup status scsi-0HC_Volume_<volumeHandle>` in the `hcloud-csi-node` pod reads `LUKS1`, `aes-xts-plain64`, `512 [bits]`.
- An image from before the move pulls on a node that does not hold it, and a new build of a first-party service pushes and deploys.
- No deploy failed in the pause: none with `status = 'build_failed'` and a `finished_at` inside it.

The StatefulSet's claim template still names no class. Deleting the StatefulSet without its pod lets Argo CD make it again from Git, and it adopts the running pod:

```bash
kubectl -n bex-registry delete statefulset zot --cascade=orphan
kubectl -n argocd annotate application zot argocd.argoproj.io/skip-reconcile- argocd.argoproj.io/refresh=normal
kubectl -n bex-registry get statefulset zot -o jsonpath='{.spec.volumeClaimTemplates[0].spec.storageClassName}{"\n"}'   # hcloud-volumes-luks
```

## 6. Delete the old volume

Only after step 5 holds, and only with the owner's agreement: it is the one copy of the images as they were before the move, and there is no way back after it.

1. Show that the stored passphrase opens the new volume: `cryptsetup open --test-passphrase` on its raw device in the `hcloud-csi-node` pod, with the Secret's value on stdin and never on a command line or in a file, exits 0. A wrong passphrase exits 2.
2. Show that the volume opens again after it was closed: in the quiet hour and with [§ 4](#4-cut-over-in-the-quiet-hour)'s checks clear, record every tag's digest and delete the pod `zot-0` once. The `hcloud-csi-node` log has `closing LUKS device` and then `opening LUKS device` for the volume. Every tag must resolve to the digest it had, and a pull and a push must work.
3. Show that nothing uses the old volume: no claim names it, no VolumeAttachment does, Hetzner lists it with no server, and Zot's claim names the other one.
4. Set its policy back to `Delete`. The driver then deletes the Hetzner volume, and the PersistentVolume with it.

On production, on 2027-01-01, the restart had Zot down for 33 s, and the volume was gone at Hetzner within 10 s of the policy change.

## Roll back

Both volumes are `Retain`, so this works from any point of step 4 and until step 6. Images pushed after the cutover are only on the new volume: past the first new push, prefer fixing forward.

```bash
kubectl -n bex-registry scale statefulset zot --replicas=0
kubectl -n bex-registry delete pod zot-volume-copy --ignore-not-found --wait
kubectl -n bex-registry delete pvc zot-pvc-zot-0 --ignore-not-found --wait
kubectl patch pv "$old" --type merge -p '{"spec":{"claimRef":{"namespace":"bex-registry","name":"zot-pvc-zot-0","uid":null,"resourceVersion":null}}}'
# Apply step 4's claim with volumeName "$old" and storageClassName hcloud-volumes, then:
kubectl -n bex-registry scale statefulset zot --replicas=1
kubectl -n argocd annotate application zot argocd.argoproj.io/skip-reconcile-
```
