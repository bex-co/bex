# bex skills for AI agents

21 skills that teach AI coding agents how to deploy, operate and debug apps on [bex](https://bex.co). Each skill is a self-contained `SKILL.md`, with references, that any compatible agent can use.

## Install

With the [skills CLI](https://github.com/vercel-labs/skills), which needs Node.js and git:

```bash
npx skills add bex-co/skills
```

It asks which skills to install, for which agents, and whether for this project or for your user account. Run from an agent, it asks nothing and installs all 21 into the project.

Update or remove them later:

```bash
npx skills update
npx skills remove
```

### Other ways to install

- [bex CLI](https://bex.co/docs/cli#install-bex): `bex skills install`, which carries the same skills and needs no Node.js.
- Claude Code plugin: `/plugin marketplace add bex-co/bex-plugin-claude-code`, then `/plugin install bex@bex-plugins`. It also sets up the bex MCP server.
- Pi package: `pi install https://github.com/bex-co/bex-pi-plugin`. It also sets up the bex MCP server.
- OpenCode plugin: see [`bex-co/bex-opencode-plugin`](https://github.com/bex-co/bex-opencode-plugin#readme).
- By hand: copy any directory of `skills/` into your agent's skills directory, for example `~/.claude/skills/`.

### Prerequisites

- A bex account, and either the [bex MCP server](skills/bex-mcp/SKILL.md) or the [bex CLI](skills/bex-cli/SKILL.md), signed in or with an [API key](https://dashboard.bex.co/settings#api-keys) in `BEX_API_KEY`. To have your agent set bex up, give it `https://api.bex.co/agents.md`.
- For a skill that deploys from source, a Git repository.

## Skills

### Get started

| Skill | What it helps with |
| --- | --- |
| [`bex-mcp`](skills/bex-mcp/SKILL.md) | Set up and troubleshoot the bex MCP server |
| [`bex-cli`](skills/bex-cli/SKILL.md) | Install and use the bex CLI for deploys, logs, SSH and automation |
| [`bex-deploy`](skills/bex-deploy/SKILL.md) | Deploy applications to bex |
| [`bex-blueprints`](skills/bex-blueprints/SKILL.md) | Write and validate `render.yaml` Blueprints |

### Service types

| Skill | What it helps with |
| --- | --- |
| [`bex-web-services`](skills/bex-web-services/SKILL.md) | Configure public web services, health checks and TLS |
| [`bex-private-services`](skills/bex-private-services/SKILL.md) | Design internal-only services on the private network |
| [`bex-static-sites`](skills/bex-static-sites/SKILL.md) | Deploy static sites, SPAs, redirects and custom headers |
| [`bex-background-workers`](skills/bex-background-workers/SKILL.md) | Set up queue-based background workers and graceful shutdown |
| [`bex-cron-jobs`](skills/bex-cron-jobs/SKILL.md) | Configure scheduled jobs and cron expressions |

### Build and runtime

| Skill | What it helps with |
| --- | --- |
| [`bex-sandboxes`](skills/bex-sandboxes/SKILL.md) | Run untrusted or agent-generated code in isolated sandboxes |
| [`bex-docker`](skills/bex-docker/SKILL.md) | Build and deploy Docker-based services |
| [`bex-env-vars`](skills/bex-env-vars/SKILL.md) | Manage environment variables, secrets and environment groups |
| [`bex-disks`](skills/bex-disks/SKILL.md) | Attach and manage persistent disks |

### Networking

| Skill | What it helps with |
| --- | --- |
| [`bex-domains`](skills/bex-domains/SKILL.md) | Configure custom domains and troubleshoot TLS |
| [`bex-networking`](skills/bex-networking/SKILL.md) | Connect services over the private network |

### Data

| Skill | What it helps with |
| --- | --- |
| [`bex-postgres`](skills/bex-postgres/SKILL.md) | Operate managed PostgreSQL: connections, backups and replicas |
| [`bex-keyvalue`](skills/bex-keyvalue/SKILL.md) | Provision and tune Key Value |

### Operate and scale

| Skill | What it helps with |
| --- | --- |
| [`bex-monitor`](skills/bex-monitor/SKILL.md) | Check service health, metrics and logs |
| [`bex-debug`](skills/bex-debug/SKILL.md) | Diagnose failed deploys, startup problems and runtime errors |
| [`bex-scaling`](skills/bex-scaling/SKILL.md) | Configure autoscaling, instance sizes and their cost |
| [`bex-migrate-from-heroku`](skills/bex-migrate-from-heroku/SKILL.md) | Migrate Heroku apps to bex |

## Try it

Once the skills are installed, ask your agent:

- "Deploy my application to bex."
- "Debug why my bex service won't start."
- "Add a cron job that runs every night."
- "Migrate my Heroku app to bex."

## Contributing

This repository is a copy of [`lego/cli/internal/skills/pack`](https://github.com/bex-co/bex/tree/main/lego/cli/internal/skills/pack) in bex's repository, where its tests run, and each sync overwrites it. Open issues and pull requests there.

## License

MIT. The skills are adapted from Render's [`render-oss/skills`](https://github.com/render-oss/skills). See [LICENSE](LICENSE).
