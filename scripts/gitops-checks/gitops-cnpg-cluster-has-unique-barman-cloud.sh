#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/gitops-cnpg-cluster-has-unique-barman-cloud.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# Every Postgres cluster production deploys from Git archives its WAL
# through the Barman Cloud plugin, to an ObjectStore production has, under a
# serverName no other cluster uses in that destination. There are intentionally
# no exceptions. Reading the renders covers a kustomize patch too.
echo "==> every GitOps CNPG Cluster has a unique Barman Cloud archive identity"
problems="$(production_objects 'Cluster|ObjectStore' | jq -rs '
  def objects($kind; $group): map(select(.kind == $kind and (.apiVersion | startswith($group + "/"))));
  def id: "\(.metadata.namespace)/\(.metadata.name)";
  (objects("ObjectStore"; "barmancloud.cnpg.io") | map({key: id, value: (.spec.configuration.destinationPath // "")}) | from_entries) as $stores
  | objects("Cluster"; "postgresql.cnpg.io")
  | if . == [] then "the renders hold no Cluster, so this check looks at nothing" else empty end,
    (map([.spec.plugins[]? | select(.name == "barman-cloud.cloudnative-pg.io" and .enabled != false)] as $plugins
       | ($plugins[0].parameters // {}) as $to
       | "\(.metadata.namespace)/\($to.barmanObjectName)" as $store
       | {id: id, plugins: ($plugins | length), archives: $plugins[0].isWALArchiver,
          store: $store, destination: ($stores[$store] // ""), server: ($to.serverName // "")})
     | (.[]
        | if .plugins != 1 then "\(.id) needs exactly one enabled Barman Cloud plugin block; found \(.plugins)"
          else
            (select(.archives != true) | "\(.id) must set isWALArchiver: true"),
            (select(.server == "") | "\(.id) needs a serverName"),
            (select(.destination == "") | "\(.id) names ObjectStore \(.store), which no render holds with a destinationPath")
          end),
       (map(select(.plugins == 1 and .server != "" and .destination != "")) | group_by([.destination, .server])[] | select(length > 1)
        | "\(map(.id) | join(" and ")) share serverName \(.[0].server) in destination \(.[0].destination)"))
  | "FAIL: \(.)"')"
if [ -n "$problems" ]; then
  printf '%s\n' "$problems" >&2
  fail=1
fi
