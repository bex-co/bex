// Command bex runs the upstream Render CLI against a Bex control plane.
//
// The launcher owns only process configuration. Command parsing, output, and
// API client behavior remain in github.com/render-oss/cli so that a Bex CLI
// upgrade is an explicit upstream dependency update rather than a fork.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/cli/internal/agent"
	"github.com/bex-co/bex/lego/cli/internal/branding"
	"github.com/bex-co/bex/lego/cli/internal/bridge"
	"github.com/bex-co/bex/lego/cli/internal/desktop"
	"github.com/bex-co/bex/lego/cli/internal/disclosure"
	"github.com/bex-co/bex/lego/cli/internal/output"
	"github.com/bex-co/bex/lego/cli/internal/pgtrust"
	"github.com/bex-co/bex/lego/cli/internal/s3"
	"github.com/bex-co/bex/lego/cli/internal/skills"
	"github.com/bex-co/bex/lego/cli/internal/telemetry"
	"github.com/bex-co/bex/lego/cli/internal/update"
	"github.com/bex-co/bex/lego/cli/internal/upgrade"
	"github.com/bex-co/bex/lego/cli/internal/usage"
	"github.com/render-oss/cli/cmd"
	"github.com/render-oss/cli/pkg/analytics"
	"github.com/render-oss/cli/pkg/cfg"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/validate"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// bexVersion is bex's own release identity, injected by
// scripts/ops/bex-cli-build.sh from the bex-cli/vX.Y.Z tag. It is deliberately
// separate from cfg.Version, the pinned upstream release that also names the
// User-Agent — the server-side compatibility ledger depends on that staying
// truthful.
var bexVersion = "dev"

func main() {
	if err := bridge.Apply(); err != nil {
		fmt.Fprintf(os.Stderr, "bex: %v\n", err)
		os.Exit(1)
	}
	// Bex owns the telemetry disclosure (ADR113 D5): until the Bex notice was
	// shown on this machine (or in CI), this run sends nothing. Must follow
	// Apply, which places the state directory and maps the Bex opt-out, and
	// precede cmd.Execute, which builds upstream's sender.
	gate := disclosure.Begin(bridge.FilledFromBex())
	// Must follow Apply, which resolves the control-plane host this stamps
	// against. It covers the detached analytics sender too: that subprocess
	// re-executes this binary, so it runs main and installs the same wrapper.
	bridge.InstallControlPlaneHeaders(bexVersion)
	// The Bex-native commands are additions to the imported command tree; the
	// upstream commands remain untouched.
	cmd.RootCmd.AddCommand(nativeCommands(bexVersion)...)
	// Upstream's `skills` installs Render's skills (w8/m143); bex's own tree
	// takes its place with the same subcommands and flags.
	replaceCommand(cmd.RootCmd, skills.Command())
	// Branding mutates exported cobra metadata (Use/help/docs) after native
	// commands attach so ungrouped Bex commands keep their help section.
	branding.Apply(cmd.RootCmd, bexVersion)
	branding.NameBexInputs(bridge.FilledFromBex())
	// `bex <path>` is `bex edit <path>`; rewritten before cobra and the
	// os.Args readers below. A path-shaped argument never names a command.
	args, err := desktop.Shorthand(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "bex: %v\n", err)
		os.Exit(1)
	}
	os.Args = append([]string{os.Args[0]}, args...)
	// releaseTrust removes any temporary Postgres CA created before psql/pgcli
	// executes. Kept in main scope so both normal exit and a TUI panic clean up.
	releaseTrust := func() {}
	defer func() { releaseTrust() }()
	// Brands the children upstream Execute registers after Apply before any
	// command, including __complete, runs (w2/043). The BEX_WORKSPACE name
	// resolves here too, once the complete tree can name the invoked command:
	// cobra skips initializers for --help/--version, and workspaceUse spares
	// the commands that never read the active workspace (w8/064). Postgres
	// trust provisioning follows workspace resolution so `psql`/`pgcli` by
	// database name lists against the resolved workspace ID (w8-routine/466).
	// Upstream's sender exists by now, so the disclosure gate hands the command
	// the user's own consent environment, and `analytics notice`, also registered
	// during Execute, prints Bex's notice.
	cobra.OnInitialize(func() {
		// Upstream keeps the OS name of its User-Agent in an unguarded variable
		// that the first request fills, and `services list` starts with several
		// requests at once. Fill it while nothing else runs.
		cfg.AddUserAgent(http.Header{})
		gate.Release()
		bridge.RestoreUpdateNotifier()
		gate.AdoptNoticeCommand(cmd.RootCmd)
		branding.Refresh(cmd.RootCmd)
		if err := bridge.ResolveWorkspaceName(workspaceUse(cmd.RootCmd, os.Args[1:])); err != nil {
			fmt.Fprintf(os.Stderr, "bex: %v\n", err)
			os.Exit(1)
		}
		if tailsLogs(cmd.RootCmd, os.Args[1:]) {
			if err := bridge.CheckAddress(context.Background()); err != nil {
				fmt.Fprintf(os.Stderr, "bex: %v\n", err)
				os.Exit(1)
			}
		}
		bridge.EnsureDashboardURL(opensDashboard(cmd.RootCmd, os.Args[1:]))
		// Own the Postgres session paths: a bex external connection string pins
		// sslmode=verify-full against a private CA, which upstream cannot
		// provision because it has no notion of the bex CA field.
		release, err := provisionPostgresTrust(os.Args[1:])
		if err != nil {
			fmt.Fprintf(os.Stderr, "bex: %v\n", err)
			os.Exit(1)
		}
		releaseTrust = release
	})

	// Own the version path: upstream's handler compares against
	// render-oss/cli releases (const cfg.RepoURL) and would direct bex users
	// to Render's upgrade docs.
	if update.IsRootVersionRequest(os.Args[1:], cmd.RootCmd.PersistentFlags()) {
		startedAt := time.Now()
		printVersion(os.Stdout)
		// This path exits without reaching cmd.Execute(), so upstream's
		// post-run analytics hook never sees it.
		telemetry.EmitVersion(cmd.RootCmd.CommandPath(), startedAt, os.Stderr)
		os.Exit(0)
	}

	// bex's release notice takes the place of upstream's post-command notice,
	// which the bridge turns off because it names Render CLI releases.
	notice := startUpdateCheck()
	exitCode := cmd.Execute()
	// Where upstream draws its own notices: after the command's output,
	// before anything else the launcher prints.
	disclosed := gate.ShowIfNeeded(cmd.RootCmd, os.Args[1:], os.Stderr, stderrIsTTY())
	releaseTrust()
	finishUpdateCheck(notice, disclosed)
	os.Exit(exitCode)
}

// nativeCommands are bex's own commands: self-update, `bex edit`, Cloud Agents
// and `bex s3`, a native client of bex object storage (ADR112 D3) whose
// commands return through Cobra, so upstream's post-run hook reports each of
// them. A wrong command line of any of them exits 2 (w8/368), and output that
// could not be written exits 1 (w8-routine/624). `skills`, which takes the
// place of upstream's command, is not among them: it keeps the Render CLI's
// codes, and returns its own write errors.
func nativeCommands(bexVersion string) []*cobra.Command {
	commands := append(s3.Commands(), upgrade.Command(bexVersion), desktop.Command(), agent.Command())
	for _, c := range commands {
		usage.Guard(c)
		output.Guard(c)
	}
	return commands
}

// replaceCommand swaps the root's child named like replacement.
func replaceCommand(root, replacement *cobra.Command) {
	for _, child := range root.Commands() {
		if child.Name() == replacement.Name() {
			root.RemoveCommand(child)
		}
	}
	root.AddCommand(replacement)
}

// provisionPostgresTrust points a `psql`/`pgcli` invocation at its database's
// TLS server CA. It resolves the target command through cobra's own lookup, so
// which invocations count is decided by the upstream command tree rather than
// by a second parser that could disagree with it.
//
// The returned release is never nil; it removes the temporary CA once the
// delegated command has exited.
func provisionPostgresTrust(args []string) (func(), error) {
	target, rest, err := cmd.RootCmd.Find(args)
	if err != nil || target == nil || !pgtrust.IsProvisionedTool(target.Name()) {
		return func() {}, nil
	}
	arity := pgtrust.ArityOf(cmd.RootCmd.PersistentFlags(), target.InheritedFlags(), target.Flags())
	if pgtrust.HelpRequested(rest, arity) {
		return func() {}, nil // cobra prints help before any session (w8/065)
	}
	// Budgeted: this read sits in front of an interactive session, so a stalled
	// control plane must not hang the terminal — it falls back to today's
	// behavior, where the delegated command reports the failure itself.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return pgtrust.Provision(ctx, pgtrust.Options{
		Tool:   target.Name(),
		Args:   rest,
		Arity:  arity,
		Fetch:  pgtrust.NewFetcher(),
		Lookup: os.LookupEnv,
		Setenv: os.Setenv,
		Home:   os.UserHomeDir,
	})
}

// printVersion prints bex's identity and, when permitted, the result of an
// explicit (synchronous) update check against bex's own release channel, as
// `render --version` does: after a blank line, as one line when stdout is not
// a terminal.
func printVersion(w *os.File) {
	_, _ = fmt.Fprintf(w, "bex v%s\n", bexVersion)
	_, _ = fmt.Fprintf(w, "compatible with Render CLI v%s\n", cfg.Version)
	// The user asked, so no terminal gate — but CI stays silent and a dev
	// build has nothing to compare.
	if !update.Allowed(bexVersion, os.LookupEnv) {
		return
	}
	release, err := update.NewChecker(os.LookupEnv).Latest()
	if err != nil || release.Version == "" {
		return
	}
	stream := command.NewStream(w)
	line := !term.IsTerminal(int(w.Fd()))
	_, _ = fmt.Fprintf(stream, "\n%s\n", update.RenderStatus(stream, bexVersion, release, upgrade.Install().Command, line))
}

// startUpdateCheck begins the release lookup behind the post-command notice
// concurrently with the command, under Render's conditions (cmd/root.go
// startUpdateCheck): a person at a terminal, or an AI agent outside CI, and
// neither opt-out set. nil shows nothing. The detached analytics sender
// re-executes this binary with stderr on the null device, so it never checks:
// a notice it "showed" would hold the real one back a day. `bex upgrade`
// reports the newest release itself, as `--version` does, for which Render's
// CLI starts no check either.
func startUpdateCheck() *update.Check {
	if analytics.IsSendSubprocess() {
		return nil
	}
	if target, _, err := cmd.RootCmd.Find(os.Args[1:]); err == nil && target.Parent() == cmd.RootCmd && target.Name() == "upgrade" {
		return nil
	}
	signals, err := command.DetectRuntimeSignals()
	if err != nil {
		return nil
	}
	return update.Start(update.Conditions{
		Interactive: signals.SupportsInteractive(),
		Agent:       len(analytics.DetectAgentSignals()) > 0 && !signals.CI,
		Disabled:    update.OptedOut(os.LookupEnv) || bridge.UpdateNotifierDisabled(),
	}, update.NewChecker(os.LookupEnv), bexVersion, upgrade.Install)
}

// finishUpdateCheck shows the notice by Render's post-command rule
// (cmd/execution.go onExecutionComplete): one notice per command, so a run
// that printed the telemetry notice leaves it to a later run, and JSON or YAML
// output stays clean for whatever parses it, even when stdout and stderr
// share a terminal.
func finishUpdateCheck(check *update.Check, disclosed bool) {
	if disclosed || structuredOutput(cmd.RootCmd, os.Args[1:]) {
		check.Cancel()
		return
	}
	check.Show(os.Stderr)
}

// structuredOutput reports whether the command args ran printed JSON or YAML:
// the format the root's pre-run resolved from -o, BEX_OUTPUT or RENDER_OUTPUT
// into the command's context. A command that failed before resolving it has
// none.
func structuredOutput(root *cobra.Command, args []string) bool {
	target, _, err := root.Find(args)
	if err != nil || target == nil {
		return false
	}
	format := command.GetFormatFromContext(target.Context())
	return format != nil && (*format == command.JSON || *format == command.YAML)
}

func stderrIsTTY() bool {
	return term.IsTerminal(int(os.Stderr.Fd()))
}

// workspaceIndependent lists paths that skip startup workspace resolution:
// inventory, identity, an explicit selection, auth, shell completion (agent
// suggestions resolve on demand), Bex's own self-update, local tooling (`skills`,
// `edit`, `docs`, `analytics notice`/`send`), and local-only workflow
// scaffolding/dev server (`workflows init`, `workflows dev`).
var workspaceIndependent = []string{
	"workspaces", "workspace set", "whoami", "login", "logout", "help",
	"completion", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd, "upgrade",
	"skills", "edit", "docs", "analytics notice", "analytics send",
	"workflows init", "workflows dev",
}

func boolFlagTrue(c *cobra.Command, name string) bool {
	flag := c.Flags().Lookup(name)
	return flag != nil && flag.Value.String() == "true"
}

func stringFlagValue(c *cobra.Command, name string) string {
	flag := c.Flags().Lookup(name)
	if flag == nil {
		return ""
	}
	return flag.Value.String()
}

// usesDirectResourceAddress reports whether path (below the root) addresses a
// resource directly — by typed ID, service-instance ID, Postgres ID, --group
// sandbox-group ID, or agent session URL — without reading the active workspace
// (ownerId). Commands that read config.WorkspaceID() even with a typed ID —
// sandboxes, sandboxes snapshots, ea objects, s3, agent
// automations/skills/secrets, sandbox-groups environment set,
// postgres/keyvalues with --project or --environment, and sandbox-groups
// images/builds/credentials without a typed --group sbg-… ID — return false so
// a stale BEX_WORKSPACE name fails fast instead of leaking as a raw ownerId
// (w32/117, w32/118).
func usesDirectResourceAddress(path string, target *cobra.Command, arg string) bool {
	switch path {
	case "sandbox-groups credentials list", "sandbox-groups credentials create",
		"sandbox-groups credentials get", "sandbox-groups credentials update",
		"sandbox-groups credentials delete", "sandbox-groups credentials versions",
		"sandbox-groups credentials restore",
		"sandbox-groups images list", "sandbox-groups images import",
		"sandbox-groups images get", "sandbox-groups images delete",
		"sandbox-groups builds create", "sandbox-groups builds get":
		group := strings.TrimSpace(stringFlagValue(target, "group"))
		return strings.HasPrefix(group, "sbg-") && typedResourceID.MatchString(group)
	case "ssh":
		return typedResourceID.MatchString(arg) || validate.IsServiceInstanceID(arg)
	case "agent get", "agent logs", "agent files", "agent send", "agent wait",
		"agent cancel", "agent stop", "agent archive", "agent unarchive",
		"agent delete", "agent tags", "agent tree", "agent cost", "agent open",
		"agent pickup", "agent ssh", "agent update", "agent chat":
		return agent.IsSessionRef(arg)
	case "psql", "pgcli", "restart":
		return typedResourceID.MatchString(arg) || validate.IsPostgresID(arg)
	case "postgres get", "postgres update", "postgres suspend", "postgres resume", "postgres delete":
		return stringFlagValue(target, "project") == "" && stringFlagValue(target, "environment") == "" &&
			(typedResourceID.MatchString(arg) || validate.IsPostgresID(arg))
	case "keyvalues get", "keyvalues update", "keyvalues suspend", "keyvalues resume", "keyvalues delete":
		return stringFlagValue(target, "project") == "" && stringFlagValue(target, "environment") == "" &&
			typedResourceID.MatchString(arg)
	case "services update", "services delete", "services instances",
		"deploys list", "deploys create", "deploys cancel",
		"jobs list", "jobs create", "jobs cancel",
		"kv-cli", "environments",
		"ea blueprints plan", "ea blueprints approve", "ea blueprints update",
		"blueprints plan", "blueprints approve", "blueprints update",
		"sandbox-groups delete", "sandbox-groups default set", "sandbox-groups environment remove":
		return typedResourceID.MatchString(arg)
	default:
		return false
	}
}

// typedResourceID matches Render's typed ids (srv-…, dpg-…, red-…); it mirrors
// upstream pkg/validate/id.go's per-prefix ^<prefix>-[a-z0-9]{20}$.
var typedResourceID = regexp.MustCompile(`^[a-z]{3}-[0-9a-z]{20}$`)

// opensDashboard reports whether args invoke a hosting command with a
// Dashboard action: the services list (alias service), deploys list and
// `agent open`, which falls back to the session's dashboard page.
// cobra's own lookup resolves aliases, so no second parser can disagree.
func opensDashboard(root *cobra.Command, args []string) bool {
	target, _, err := root.Find(args)
	if err != nil || target == nil || !target.Runnable() {
		return false
	}
	switch strings.TrimPrefix(target.CommandPath(), root.Name()+" ") {
	case "services", "deploys list", "agent open":
		return true
	}
	return false
}

// tailsLogs reports whether args stream logs, which upstream reads from a
// WebSocket of its own rather than through http.DefaultTransport.
func tailsLogs(root *cobra.Command, args []string) bool {
	target, _, err := root.Find(args)
	return err == nil && target.CommandPath() == root.Name()+" logs" && boolFlagTrue(target, "tail")
}

// workspaceUse classifies the invoked command for ResolveWorkspaceName (w8/064).
// A group command that only prints help, a nonempty --workspace/-w selection,
// the workspace-independent commands above, `workflows … --local` targeting the
// local dev server, and `s3` S3-protocol commands with explicit env credentials
// need no active workspace; a command addressing a resource directly by typed
// ID, service-instance ID, Postgres ID, `--group sbg-…`, or agent session URL
// reaches its route without an active workspace (w32/117, w32/118). Everything
// else consumes it.
func workspaceUse(root *cobra.Command, args []string) bridge.WorkspaceUse {
	target, rest, err := root.Find(args)
	if err != nil || target == nil {
		return bridge.WorkspaceRequired
	}
	if !target.Runnable() || usage.HelpOnly(target) {
		return bridge.WorkspaceUnused
	}
	path := strings.TrimPrefix(target.CommandPath(), root.Name()+" ")
	for _, independent := range workspaceIndependent {
		if path == independent || strings.HasPrefix(path, independent+" ") {
			return bridge.WorkspaceUnused
		}
	}
	if (path == "workflows" || strings.HasPrefix(path, "workflows ")) && boolFlagTrue(target, "local") {
		return bridge.WorkspaceUnused
	}
	if s3.UsesEnvCredentials(path, target.Flags().Args(), os.LookupEnv) {
		return bridge.WorkspaceUnused
	}
	// Initializers run after cobra parses flags, so this is the final value:
	// an empty one (`--workspace=`, `-w ""`, or an ID then an empty repeat)
	// falls back to the active workspace upstream, which must then resolve
	// (w8/078).
	if stringFlagValue(target, "workspace") != "" {
		return bridge.WorkspaceUnused
	}
	arity := pgtrust.ArityOf(root.PersistentFlags(), target.InheritedFlags(), target.Flags())
	if usesDirectResourceAddress(path, target, pgtrust.DatabaseArg(rest, arity)) {
		return bridge.WorkspaceIfResolvable
	}
	return bridge.WorkspaceRequired
}
