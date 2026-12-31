# Capture — Render New Service runtime inference (w2/m87)

**Captured:** 2026-09-02 · **Method:** inspection of the public production dashboard JavaScript linked by `dashboard.render.com`, cross-checked against Render's public language, Docker, monorepo, and deploy documentation. An authenticated Render account was not required to inspect this client control flow.

## Captured production assets

The login shell referenced these content-addressed assets at capture time:

| Asset | SHA-256 |
| --- | --- |
| [`index-CQyw6QAr.js`](https://dashboard.render.com/assets/index-CQyw6QAr.js) | `bb6608520f0c06daa9994a4c829c5ac1f67f56228ecd0908312b1f389fb165bd` |
| [`SignInOutcome-CCgvEdPU.js`](https://dashboard.render.com/assets/SignInOutcome-CCgvEdPU.js) | `b495f771439e4b92a90a76e5589ad86c52a356d0243241a5de9abef11e21dfd8` |

The observations below paraphrase client behavior; no production source is vendored in this repository.

## Observed behavior

- On repository selection, Render initializes the environment, build command, and start command from the repository's `primarySuggestion`.
- Root Directory is normalized on blur. Render then makes a no-cache request to its private dashboard GraphQL `rootDirSuggestion` operation with repository, provider, owner, branch, and root-directory inputs.
- Before applying a root-directory suggestion, the form checks whether the runtime/environment, build command, start command, or static publish path has been touched. A later suggestion does not replace an explicit edit. A shared update helper additionally guards each suggested command with its own touched state.
- The client receives one `primarySuggestion`; it does not contain the server-side manifest-ranking algorithm. Render's public [language-support](https://render.com/docs/language-support), [Docker](https://render.com/docs/docker), and [monorepo](https://render.com/docs/monorepo-support) documentation establishes supported runtime and Root Directory behavior but does not specify how conflicting manifests are ranked.

## Two languages in one repository (read 2026-12-31, w3-routine/359)

**Not known:** which language Render's form offers for a repository whose root names two, such as a Rails app with a `package.json`. The choice is made by its server. It takes a signed-in look at a few repositories, listed in [w3-routine/359](../../.pm/w3-routine/blocked/359.md).

What the public bundle does say (`FieldWithLabel-BTXvdiZg.js`, sha256 `b2c8a8b28a42…`; `languages-9XK9Q66u.js`, sha256 `d0a4e28488b8…`):

- The server's answer, `suggestion(serviceType, directory, ref)`, holds one `primarySuggestion` and a list, `environmentSuggestions`. The form takes its language from the first only, and the variables of the whole list. The list suggests that the server can see several languages and still names one.
- The form knows six languages by their id in that answer: Docker, static, Node, Python 3, Ruby and Go. For no suggestion, or another one, it goes on to the repository's own `languages`, a field beside the suggestion and not in it:

  1. `Dockerfile` in the list: Docker.
  2. `Go` in the list: Go.
  3. The first in the list that one of the form's languages has in its name.
  4. None of them: Docker. An empty list: static where the form offers it, else the form's first language.

- That is the fallback's order, not the suggestion's. Nothing public says when the server suggests nothing, so it settles no pair.

Searched without an answer: Render's docs (`llms-full.txt`) and changelog, its public repositories (CLI, MCP server, SDK, skills), and its feedback and community sites. The docs have the customer choose the language. The `render.yaml` of an example repository says what its authors chose, not what the form offers.

## bex parity decision

bex follows the same semantic lifecycle: repository selection produces a suggestion, changing Root Directory re-runs inference, and an explicit runtime, build-command, start-command, or Dockerfile-path edit prevents a later result from rewriting the coupled build fields. bex requests after a 400 ms Root Directory debounce instead of Render's blur trigger, so the result appears while typing rather than after focus leaves the field.

Because Render's multi-manifest ranking remains server-side and unpublished, bex uses a deterministic conservative rule: `Dockerfile` wins; exactly one native runtime wins; conflicting native runtimes return no suggestion. Python's `requirements.txt` and `pyproject.toml` count as two signals for the same runtime, not a conflict. Returning no suggestion preserves manual selection and does not block creation.

Since w3-routine/m835 (2026-12-31) both create forms ask, on both of their repository tabs, and a public repository no connection covers has an answer as well. bex reads it without the GitHub App: a HEAD for each manifest on GitHub's raw CDN, all at once within the probe's five seconds, on the branch given or on the one the Git advertisement names. The conservative rule is the same. One read without an answer makes the whole result unknown, since the missing manifest could be the one that decides.

Since w3-routine/358 (2026-12-31) a public repository on gitlab.com or bitbucket.org has an answer too, under the same rule and time limit. How each is asked follows what it allows an anonymous client, whose budget every workspace shares, on that day:

| Host | Asked | Allowed, from one address |
| --- | --- | --- |
| gitlab.com | one GraphQL question for the eight manifests | 240 an hour for GraphQL alone; 60 an hour for the web pages and REST together ([limits](https://docs.gitlab.com/user/gitlab_com/rate_limits/)) |
| bitbucket.org | a HEAD for each on `/raw/<ref>/<file>` | 60 an hour for the API ([limits](https://support.atlassian.com/bitbucket-cloud/docs/api-request-limits/)); none is given for an anonymous raw file, 5,000 an hour with an account |

Neither answers for a repository it does not show, private or missing alike. GitLab's GraphQL does not follow a moved project's old path, as a clone does, so that one is unknown.

The operation remains dashboard-only GraphQL. Render's corresponding operation is private dashboard GraphQL, and its public REST API and MCP server do not publish a runtime-inference contract. Adding public REST or MCP adapters would invent a surface rather than close a Render parity gap.
