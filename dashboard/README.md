# bex dashboard

A Render-style dashboard for bex — the human-facing client of [`bex-api`](../docs/ADR006-bex-api.md)'s GraphQL adapter (`docs/ADR006-bex-api.md` calls it "Render dashboard compatible"). Scaffolded from a mature TanStack Start + Apollo + shadcn/Radix app, stripped down to an empty shell with one sample route.

Per [`docs/ADR008-vision.md`](../docs/ADR008-vision.md) pillar 1 ("API-first — no dashboard-only features, ever"), this app is a pure client of actions already exposed via bex-api's REST/GraphQL/MCP surfaces — it never grows capabilities the API doesn't already have.

## Stack

- [TanStack Start](https://tanstack.com/start) + [TanStack Router](https://tanstack.com/router) (file-based routing, SSR)
- [Apollo Client](https://www.apollographql.com/docs/react) + [GraphQL Codegen](https://the-guild.dev/graphql/codegen) — live against bex-api's `/graphql` (the home page and metrics pages; see `codegen.ts` and [Development](#development))
- [shadcn/ui](https://ui.shadcn.com/) on Radix primitives, Tailwind CSS v4
- [Ory Elements](https://www.ory.com/docs/elements) (`@ory/elements-react`) + [`@ory/client-fetch`](https://www.npmjs.com/package/@ory/client-fetch) — renders Ory Kratos's login/registration/recovery/settings flows (see [Authentication](#authentication) below)
- Vitest + Testing Library

## Authentication

Auth is [Ory Kratos](../docs/ADR012-auth.md) (`auth.bex.co` in prod) — a self-service, session-cookie identity API, not a custom backend. This dashboard doesn't hand-roll login/registration forms: `@ory/elements-react`'s `<Login>`/`<Registration>`/`<Recovery>`/`<Settings>` components render whatever fields/methods Kratos's flow actually returns, inside this app's own two-column page shell (`src/features/auth/components/auth-page-shell`) so it still looks like part of the dashboard rather than a bolted-on auth vendor's UI.

- `src/common/lib/ory/` — Kratos config (`config.ts`) and the `@ory/client-fetch` `FrontendApi` factory (`frontend.ts`), SSR-cookie-aware (see `common/server-fn/session.ts`).
- `src/common/hooks/use-ory-flow.ts` — client-side flow management that keeps the flow id out of the address bar: mints flows via AJAX (Kratos's `/self-service/*/browser` endpoints return JSON to `Accept: application/json` callers instead of 303-redirecting with `?flow=`), holds them in React state + per-tab `sessionStorage` (so a mid-form reload — or recovery's email → code hop — resumes the same flow), and consumes-then-strips any inbound `?flow=` (recovery/verification email links, OIDC round trips, stale bookmarks; a dead id silently self-heals into a fresh flow).
- `src/routes/auth.{login,sign-up,forgot-password,reset-password,logout}.tsx`, `src/routes/settings.tsx` — the pages themselves.
- Root route's `beforeLoad` calls Kratos's `sessions/whoami` once per navigation and passes the session down via router context (`common/lib/auth/auth.ts`'s `requireAuth` guards routes on it).
- After sign-up → email verification, a new user lands on the **payment wall** (`src/routes/setup.payment.tsx`, `src/features/onboarding/`) — hosted bex requires a card on file before any resource use ([ADR075](../docs/ADR075-user-onboarding.md) D7). An emailed invite link's invitation opens Render's invite dialog over the dashboard home, and over the wall itself, so the invitee answers it before paying; Join and Go to workspace select the invited workspace before billing readiness is evaluated (ADR024 § Invitation journey). The wall forwards straight through when the workspace needs no card (gate off, exempt, already bound), and `PaymentSetupGate` sends a still-unbound workspace back to it from any app route.

**Local dev** (against the local mock cluster's Kratos, `docs/ADR012-auth.md` §5): Traefik/`auth.bex.local` isn't reachable from a laptop-run dev server, so reach Kratos directly via a port-forward instead:

```sh
kubectl -n auth port-forward service/kratos-public 4433:80
VITE_KRATOS_PUBLIC_URL=http://localhost:4433 yarn dev
```

This has been verified end-to-end (registration → session → dashboard, logout → login) two ways: against `yarn dev` above, and against the actually-deployed container (`deploy/`, below) port-forwarded to the same `localhost:5173`.

**Local dev against prod** (production's Kratos, at `https://dashboard.bex.co/kratos`): the browser can't call it from a `localhost` page directly — Kratos answers no other origin (it has no CORS), and its cookies are the dashboard host's own. `server/dev-proxy.ts` holds a dev-only `/kratos` proxy that tunnels Kratos under the dev server's own origin and stores its cookies host-only on `localhost`. The session cookie, `__Host-ory_kratos_session`, keeps `Secure`, which Chrome and Firefox accept from `http://localhost` and Safari does not, so sign in with one of those. The same file holds a matching `/graphql` proxy so the browser can reach prod **bex-api** (same CORS + host-only-cookie problem). Both answer 403 to a request whose `Origin` is not the dev server's own, so open the dashboard on the host and port these URLs name. With both, point `VITE_API_URL` at the tunnel too:

```sh
VITE_KRATOS_PUBLIC_URL=http://localhost:5173/kratos \
VITE_API_URL=http://localhost:5173/graphql \
  yarn dev
```

You're then registering/logging in against **real prod identities** and seeing your **real Apps** on `/`. Two caveats: prod Kratos's `allowed_return_urls` must include `http://localhost:5173` (`deploy/gitops/base/values/kratos.values.yaml` — already in git; needs Argo to have synced it), and the Ory card's cross-links ("Sign up", "Recover Account") are absolute Kratos URLs, so they used to bounce you to the prod dashboard — `features/auth/lib/kratos-link-target.ts` now resolves them to the in-app route and the click stays on your dev origin.

## Deployment

`deploy/` is this app's own kustomize base (Deployment + Service + Ingress at `dashboard.bex.co`, namespace `dashboard`) — see [`docs/ADR012-auth.md` §5](../docs/ADR012-auth.md) for the full mechanics (CI build/push, Argo Application, the SSR-vs-browser Kratos/bex-api URL split, a real `runAsNonRoot` gotcha this surfaced). Locally (no Argo on the mock cluster):

```sh
docker buildx build --load \
  --build-context graphql-schema=../lego/backend/internal/api/testdata \
  --build-arg VITE_KRATOS_PUBLIC_URL=http://localhost:4433 \
  --build-arg VITE_KRATOS_SSR_URL=http://kratos-public.auth.svc:80 \
  -t dashboard:local .
kind load docker-image dashboard:local --name bex
kubectl apply -k deploy/
kubectl -n dashboard set image deployment/dashboard dashboard=dashboard:local
kubectl -n dashboard patch deployment dashboard --type=json \
  -p '[{"op":"replace","path":"/spec/template/spec/containers/0/imagePullPolicy","value":"IfNotPresent"}]'
kubectl -n dashboard port-forward service/dashboard 5173:80
```

## Development

```sh
yarn install
yarn dev            # http://localhost:5173
yarn typecheck       # generate the GraphQL code and routes + tsc -b
yarn lint            # typecheck + ESLint + unused file/dependency analysis
yarn build
yarn test            # vitest run
yarn codegen         # generate src/graphql/ alone
```

`src/graphql/` is generated and not committed, its tests aside. Every command above writes it first, from the `src/**/*.graphql` files and the backend's checked-in schema (`lego/backend/internal/api/testdata/schema.graphql`), and a running `yarn dev` or `yarn test:watch` writes it again when a `.graphql` file changes. After the backend's schema changes, run `yarn codegen` for a server that is already running. A query the schema refuses stops the command and is named with its file and line.

## Status

Auth (login/registration/recovery/settings/logout) is real, deployed, and verified end-to-end against Ory Kratos. The home route (`/`) and the metrics pages are **live** GraphQL clients of bex-api: `/` lists the operator's real Apps (Render-shaped `services` query) with working suspend/resume/restart row actions (w5/m4).

## Errors in production

The pod's log is where to look. A failed render or bex-api read logs `level: error`. The browser reports its own (`src/common/lib/client-errors.ts`, `POST /api/client-errors`) as `level: warn`, at most 30 `client_error` and 30 `csp_refused` lines a minute per pod, at most 10 of each for one client (an address, or an IPv6 /64), and then how many it dropped. The reports no alert counts (`chunk` crashes, and refusals with no `in`) have the same limits apart from these, so they never take a counted report's line:

- `client_error route|chunk|script <class> at <asset>:<line>:<column>` with the route template in `path`: an error screen, a file of the build that would not load, or another uncaught error. `React31` is React's minified code; `React418text` and `React418HTML` are a page whose server and browser drew different text, or different elements. No message, id or person is recorded. Three in a day raise `ClientErrorsReported` ([ADR010](../docs/ADR010-observability.md#client-errors)).
- `client_error route|script <class> in <function> at <bundle>:<line>:<column> on ios|android <version>`: the same from the mobile app (`mobile/src/common/client-errors.ts`), whose bundle keeps its functions' names, so `git grep` the function at the tag `bex-mobile/v<version>`. `route` is a page lost to the error screen, and `script` any other error: the app closes on one, unless only a chart was lost.
- `csp_refused <directive> <origin or keyword> in <source>`: the content security policy blocked something the dashboard itself asked for, so it is broken for everyone who does the same. `<source>` is `<asset>:<line>:<column>`, the origin of another party's script when the policy's `script-src` names its host (`https://js.stripe.com`), or `document` for an address on the dashboard's own origin in its HTML. Allow the origin in `server/security-headers.ts`, or stop asking for it. Three in a day raise `DashboardPolicyRefusals` ([ADR010](../docs/ADR010-observability.md#dashboard-policy-refusals)).
- `csp_refused <directive> <origin or keyword>` with no `in`: nothing shows the dashboard asked for it. A visitor's browser put it in the page, as Quark does with its own statistics (`inline`, then `connect-src https://px.wpk.quark.cn`), or a script from a host `script-src` does not name asked for it: `'strict-dynamic'` lets a script that any other script adds run, a browser extension's included. Nothing counts these.

## Environment variables

See `.env.example`. `VITE_API_URL`/`VITE_KRATOS_PUBLIC_URL` are the browser-facing bex-api/Kratos endpoints (defaults: local dev instances; in production bex-api's is `https://dashboard.bex.co/graphql`, which the edge routes to bex-api, and `VITE_PUBLIC_API_URL` is the `https://api.bex.co` the code samples show). `VITE_SSR_API_URL`/`VITE_KRATOS_SSR_URL` are the in-cluster equivalents the SSR server uses instead, once deployed (see Deployment above) — all four are Vite **build-time** values, baked into the image; changing them means rebuilding.
