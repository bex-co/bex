# w8-routine · m998 — Blueprint files Render syncs validate on bex: an unquoted Postgres version, an env group with no variables, an unknown key on a variable, an empty build command on Docker

**Worker:** worker8 **Goal:** `bex blueprints validate`, create, plan and sync accept four shapes of `render.yaml` that Render accepts, each shown by Render's own public deployment records. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | An unquoted number in a field that wants a string is its text, so `postgresMajorVersion: 16` is `"16"` — **DONE** | 45m | — |
| [t002](done/t002.md) | An env group with no `envVars` is an empty group — **DONE** | 20m | — |
| [t003](done/t003.md) | An unknown key on an `envVars` entry or in its `fromService` is ignored with a warning — **DONE** | 45m | — |
| [t004](done/t004.md) | An empty `buildCommand` on a Docker or prebuilt-image service is no build command — **DONE** | 20m | — |
| [t005](done/t005.md) | The corpora, ADR049 and the two capture notes carry what Render's deployment records show — **DONE** | 30m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

## Definition of done

- On production, `bex blueprints validate <file> -o json` answers `"valid": true` and exits 0 for each file under [Repro](#repro). The controls keep their answers: `postgresMajorVersion: 99` and `"99"` are refused by the version enum, and `buildCommand: npm install` on a Docker service keeps today's refusal.
- A plan of the `prefix` and `transform` files carries one `warning` per ignored key, located at the key, and the variable's value is the referenced service's plain host.
- The 4,080-file corpus of the sweep loses no file that validated before (t005 says how to rebuild it). Read 2026-12-31: none of the 1,471 compared did, and [t005](done/t005.md) says why the other 2,609 were not read again and cannot.

## Repro

Released `bex` v0.12.0 (Render CLI v2.46.1), production pin `7b83507c8c7c`, workspace `bex-canary`, human device login, 2026-12-31. Each ran as `bex blueprints validate <file> -o json` and took 0.3–0.9 s. Validate creates nothing.

| File | bex | Control that validates |
| --- | --- | --- |
| `databases: [{name: qa-pg, plan: basic-256mb, postgresMajorVersion: 16, ipAllowList: []}]` | exit 1, `databases[0].postgresMajorVersion`: "at '/databases/0/postgresMajorVersion': got number, want string" | the same with `"16"` |
| `envVarGroups: [{name: qa-group}]` beside a web service with `fromGroup: qa-group` | exit 1, `envVarGroups[0]`: "missing property 'envVars'" | the same with a bare `envVars:` or `envVars: []` |
| a web service's `fromService: {type: web, name: qa-api, property: host, prefix: "https://", suffix: "/api"}` | exit 1, twice: `…envVars[0].fromService.prefix` and `.suffix`, "additional properties … not allowed" | the same without the two keys |
| `transform: https://${host}/api` beside `key` and `fromService` | exit 1, `…envVars[0].transform`: "additional properties 'transform' not allowed" | the same without it |
| `runtime: docker` with `buildCommand: ""` and `startCommand: ""` | exit 1, `services[0].buildCommand`: "buildCommand requires a native runtime …" | the same without both |

## Evidence from Render

**The oracle.** For a service or database of a Blueprint, Render's GitHub App writes a GitHub deployment on the repository, creator `render[bot]`, environment `<branch> - <resource name>`, `sha` the commit it deployed. Anyone can read them on a public repository: `gh api repos/<owner>/<repo>/deployments`. Two kinds prove that Render took the `render.yaml` at that commit:

- one for a **database**, which has no repository of its own, so only a Blueprint ties it to one;
- one for a service whose name is the file's name plus four characters, `-gdqr`, the suffix a second set of a Blueprint's resources gets, on two services of the file one second apart.

This sweep indexed 10,059 public repositories with a `render.yaml` through GitHub code search. 107 hold Render deployments. `lego/backend/internal/apps` (`main` at `5796dbaeac`) judged the file at each deployed commit.

| Shape | Render took it |
| --- | --- |
| `postgresMajorVersion: 16`, unquoted | `viniciusadrian1/deliveryhub`: in the three hours after its first version the owner changed the file three times to get past other refusals (a retired database plan, then the plans, then a pre-deploy command on Free), with the unquoted `16` in every version. `db4564b0` was committed 2026-05-14 03:55:33Z, and `main - deliveryhub-postgres` was deployed at 03:56:35Z. `uufkkgkg-netizen/project@c491906f`: `15`, `main - femcare-prod-db`, 2026-06-11. `dulanitrading-web/patientplex-ai@4f7e341a`: `16`, `patientplex-staging-web-47h0`, 2026-12-06, the morning after the file last changed (one service only, so weaker). |
| an env group with only a `name` | `chandan-droid/ITEA_Dept-Portal@d9e56af0`: three services take the group with `fromGroup`. `idp-service-gdqr` and `itea-dept-portal-frontend-gdqr` were deployed 2026-07-21 07:05:45Z and :46Z, four minutes after the commit. |
| `prefix` and `suffix` in `fromService` | a public repository, not named or described here because its file also holds a credential. Render refused earlier versions of the file for settings bex refuses too, then took a version with both keys, and later created its services again under suffixed names. |
| `transform` on an `envVars` entry, and `buildCommand: ''` with `startCommand: ''` on Docker | `pramod213/pramod-portfolio@a37f7ada`: `portfolio-frontend-os06` and `portfolio-backend-os06`, 2026-09-26 18:51:08Z and :09Z. |

**Render ignores the unknown keys.** In both repositories the owner later replaced the reference with the full URL as a literal, which a working `prefix` or `transform` would have made needless. No record shows the value itself.

**What the same records confirm bex already does as Render:** `plan` and `region` on a static site are refused (`render-examples/vibe-code-demo-apps@29095990e1`).

## Source + Goal linkage

- **Source:** routine `cli-qa`, sweep `d31a`, 2026-12-31. It answers the first shape of [w8-routine/470](../../blocked/470.md) and the `fromService` half of [w8-routine/474](../../blocked/474.md), both parked on a Render API key.
- **Severity:** major for t001, minor for the rest. Of 4,080 public Blueprints, 569 name a Postgres version and 83 of those leave it unquoted. bex refuses 76 of the 4,080 for nothing but these four shapes, 52 of them for the version alone.
- **Attribution:** server (`lego/backend/internal/apps`). The pinned CLI posts the file as it is.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); a `render.yaml` that works on Render works on bex.
- **Expected outcome:** a customer who moves one of these repositories to bex gets a plan instead of a refusal of the whole file.
- **Why now:** the capture these shapes waited for exists, and needs no Render account.

## Unblocked and closed 2026-12-31

- **Unblocked (`/pm unblock`, verified evidence):** production's pin `8f3f6ddb2044` (`chore(deploy)` `54ed4263ed`) carries `dd03ca8e5c`: `git merge-base --is-ancestor dd03ca8e5c 8f3f6ddb2044` exits 0, and the `deploy` job that rolled it succeeded at 12:19:51Z (run `52959951408`). No other gate was left.
- **Definition of done, on that pin:** the first point holds for every file and control. The second holds for the warnings on production; the variable's value rests on the warning's text and on a test of the deployed commit, because the plans stayed unapproved. The third was read when the code shipped. [t006](done/t006.md) has the tables, the one deviation and the cleanup.
