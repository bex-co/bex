# w3-routine · m835 — The create forms read a public repository's runtime, as Render's do

**Worker:** worker3 **Goal:** a customer who pastes a public repository's URL starts from its own runtime and commands, not from Node's **Status:** blocked (w3-routine/m835/t001 to w3-routine/m835/t005 done in `2db7db74cf`; w3-routine/m835/t006 reads production once the pin carries it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | `repoRuntimeDetection` answers for a public repository no connection covers — **DONE** | 45m | — |
| [t002](done/t002.md) | The Public Git URL tab, and New Build Source, start from the detected runtime — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 15m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 10m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 20m | t004 |
| [t006](t006.md) | Closeout | 10m | t005 |

## Definition of done

On production, New Web Service ▸ Public Git URL with `https://github.com/render-examples/flask-hello-world` and no branch typed offers Python 3 with its build and start commands. With `https://github.com/render-examples/express-hello-world` it offers Node. New Build Source does the same on both of its repository tabs. A runtime or command the customer has set is never replaced, and a repository bex cannot read leaves the form as it is today, with no error.

## Source + Goal linkage

- **Source:** `/qa-find-bugs w3-routine`, 2026-12-31, on `dashboard.bex.co` at pin `7b83507c8c7c`.
  - New Web Service ▸ Public Git URL with `render-examples/flask-hello-world`: the form stays on Node, `npm install` and `npm start`. It sends no request for the runtime. A customer who presses Deploy gets a build that fails on a Python repository.
  - New Build Source with the same URL: Node.
  - GraphQL `repoRuntimeDetection` answers `runtime: null` for `render-examples/express-hello-world` at `main`, in a workspace whose GitHub connection does not cover that account.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)), on the first form a new customer fills in.
- **Render:** one handler serves the list of connected repositories and the public repository's field (`NewServiceSourceCode-yGIp3FAK.js`), and the form starts on the repository's `repoSuggestion`: its runtime and its build command, read again when Root Directory changes (`FieldWithLabel-BTXvdiZg.js`). Read in the public bundle on 2026-12-31, not seen signed in.
- **Expected outcome:** the first deploy from a public repository in Python, Go, Ruby, Rust, Elixir or Docker does not need its runtime set by hand.
- **Why now:** [w2/m87](../../../w2/done/m87/README.md) built the detection for connected repositories only. A new customer without a GitHub connection meets the gap first.
