# Runbook: GitHub App deliveries bex refused (GitWebhookDeliveryRejected)

**What it is:** bex-api answered one or more deliveries of the GitHub App's webhook (`POST /v1/webhooks/git`) with a 4xx. GitHub records that answer and never sends a 4xx again, and bex's redelivery pass leaves it too, since the refusal was bex's own ([ADR026 § 7c](../ADR026-github-integration.md#7c-a-failed-delivery-is-redelivered-w37m1141)). A push among them deployed none of its services and synced no Blueprint. The pass reads bex's answer to every App delivery and counts each refused one once in `bex_api_git_webhook_rejected_deliveries_total{status}` (w2/m1207); the alert fires for the hour after one, labelled with the status.

## Find the deliveries

Each refused delivery has one bex-api log line from the replica that ran the pass:

```bash
kubectl -n bex-system logs -l app.kubernetes.io/name=bex-api --tail=-1 --prefix | grep 'bex answered'
# git webhook redelivery: bex answered push delivery <guid> with 401 at <time>; GitHub will not send it again
```

Open the GitHub App's settings → Advanced → Recent Deliveries and find the guid. It shows the repository, the event and bex's answer, whose body names the refusal (`invalid or missing signature`, `request body exceeds 26214400 bytes`, …).

## By status

- **401 `invalid or missing signature`.** The signature did not verify against `BEX_GITHUB_WEBHOOK_SECRET`.
  - Every delivery refused: the App's webhook secret and the bex-api secret differ, usually after a rotation that changed one side. Set them equal (the App's settings → Webhook secret, and `BEX_GITHUB_WEBHOOK_SECRET` through `scripts/gh-secrets.sh` and a deploy).
  - Only some refused, all of them large: something between GitHub and bex-api cut the body. bex reads up to 25 MiB; Cloudflare and Traefik set no lower limit today. Check whether one was added.
- **413 `request body exceeds 26214400 bytes`.** A body over 25 MiB. GitHub sends no payload over 25 MB, so the sender is not GitHub, or GitHub raised its cap: compare [GitHub's payload cap](https://docs.github.com/en/webhooks/webhook-events-and-payloads) with `apps.MaxWebhookBody`.
- **429.** The webhook rate limiter (`BEX_WEBHOOK_RATE_LIMIT`, per client address) shed GitHub's own address during a burst. Raise the limit if GitHub's deliveries alone reach it.
- **400.** A payload bex could not read as its event (`malformed push payload`, `payload shape does not match a push event`). File it with the guid: it is a parsing gap.
- **403 `manual webhook key disabled in multitenant mode`.** The delivery verified under `BEX_WEBHOOK_SECRET`, not the App's secret. Both secrets hold the same value; set them apart.

## Recover the pushes

After fixing the cause, redeliver from Recent Deliveries (the **Redeliver** button), within GitHub's three days, only the newest refused push of each branch that no later push has deployed: a redelivery made there reaches bex as a first delivery, and an older push would deploy its commit over the later one. A redelivery bex answers 2xx deploys the push once. Past three days, deploy each affected service's latest commit by hand.
