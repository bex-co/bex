# Runtime-version fixtures

Native-runtime builds pick their toolchain from Render's documented signals: an env var, then a version file, then (Node only) `package.json` `engines.node`. Each service here carries **only** a version signal, set to something other than the default, so a build log proves it was honored. See w8-routine/m51 and `lego/operator/internal/build/nativeversion.go`.

| Directory | Signal | Expected build narration |
| --- | --- | --- |
| `python/` | `.python-version` = `3.12` | `==> Using Python version 3.12.<patch> via …/.python-version` |
| `python-minor/` | `.python-version` = `3.14`, Render's default line but its newest patch, 3.14.11 or later | `==> Using Python version 3.14.<patch> via …/.python-version` |
| `node/` | `.nvmrc` = `22` | `==> Using Node.js version 22.<minor>.<patch> via …/.nvmrc` |
| `node-range/` | `package.json` `engines.node` = `^24.24.0` | `==> Using Node.js version 24.24.0 via …/package.json`, or the newest release in the range |
| `ruby/` | `.ruby-version` = `4.1.0` | `==> Using Ruby version 4.1.0 via …/.ruby-version` |

`node-range/`, `python-minor/` and `ruby/` answer a request with the release they run on.

Create any of them as a native service with the repo pointed at this checkout and the root directory set to the fixture. For example, with the bex CLI:

```sh
bex services create --name rv-python --type web_service --runtime python \
  --repo https://github.com/bex-co/bex --branch main \
  --root-directory examples/runtime-version/python \
  --build-command "python --version && pip install -r requirements.txt" \
  --start-command "python main.py"
```

For Node, use `--runtime node`, `--root-directory examples/runtime-version/node`, `--build-command "node --version"` and `--start-command "node main.js"`. For Ruby, use `--runtime ruby`, `--build-command "ruby --version"` and `--start-command "ruby main.rb"`. Don't set `PYTHON_VERSION` or `NODE_VERSION`, because they would take precedence over the file.
