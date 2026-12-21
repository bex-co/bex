/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package branding overlays Bex product identity onto the exported upstream
// cobra RootCmd without forking or vendoring render-oss/cli. Every pin bump
// must re-diff these seams — see lego/cli/UPSTREAM_RENDER_CLI.md.
package branding

import (
	"io"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/render-oss/cli/cmd"
	"github.com/render-oss/cli/pkg/cfg"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/config"
	"github.com/render-oss/cli/pkg/dashboard"
	"github.com/render-oss/cli/pkg/style"
	"github.com/render-oss/cli/pkg/tui"
	"github.com/render-oss/cli/pkg/tui/views"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/bex-co/bex/lego/cli/internal/usage"
)

// DocsURL is opened by the overridden `bex docs` command: the public Bex docs
// site, as `render docs` opens render.com/docs. It is the same site the skills
// pack points Render docs links at (internal/skills/packgen).
const DocsURL = "https://bex.co/docs"

const (
	renderYAMLToken = "\x00RENDER_YAML\x00"
	bexYAMLAlias    = "\x00BEX_YAML\x00"
)

// helpDocsLinks are the render.com/docs links in the help of commands bex
// serves, each with the Bex page on the same topic, keyed by the command's
// path below the root. Hostnames are never rewritten globally (a render.com
// URL in data must survive), so a link changes for its own command only
// (w32/008). TestNoHelpLinksRenderDocs fails when a pin bump adds one.
var helpDocsLinks = map[string]struct{ render, bex string }{
	"ssh":           {"https://render.com/docs/ssh#ssh-setup", DocsURL + "/platform/ssh#register-a-public-key"},
	"ea blueprints": {"https://render.com/docs/infrastructure-as-code", DocsURL + "/platform/blueprints"},
}

// regionHelp ends the --region flag help of each regionHelpCommands command:
// bex accepts a Render region so Render's commands and scripts work unchanged,
// and runs every resource in its one data center (ADR128, w10/m1021). The
// CLI imports no lego module (.golangci.yml), so the place is a literal copy
// of lego/types/datacenters' Default().Name, which lego/backend's
// TestCLIRegionHelpNamesTheDataCenter holds to the catalog.
const regionHelp = "Accepted for Render compatibility; bex runs every resource in its data center in Falkenstein, Germany."

// regionHelpCommands are the create commands, by path below the root, of the
// resources that run in a data center: a service, Postgres and Key Value.
var regionHelpCommands = map[string]bool{
	"services create":  true,
	"postgres create":  true,
	"keyvalues create": true,
}

// Apply mutates root in place: Use/examples/Short/Long read as Bex, help
// chrome uses bexVersion, and `docs` opens DocsURL. Upstream setupCommands
// adds more children during Execute (after this returns), so HelpFunc and
// UsageFunc re-walk the tree before help or usage output (see Refresh for
// completion). Explicit login output is wrapped, as are run-time command
// references (runtime.go); only `docs` replaces the upstream command runner.
func Apply(root *cobra.Command, bexVersion string) {
	if root == nil {
		return
	}

	cobra.AddTemplateFunc("cliVersion", func() string {
		return style.SubtleText.Faint(true).Render("bex CLI v" + bexVersion)
	})
	cobra.AddTemplateFunc("agentSkillsHelp", agentSkillsHelp)
	cobra.AddTemplateFunc("subcommandOptional", subcommandOptional)
	root.SetHelpTemplate(strings.NewReplacer(
		`(eq .CommandPath "render")`, `(eq .CommandPath "bex")`,
		`{{if .Runnable}} [subcommand]`, `{{if subcommandOptional .}} [subcommand]`,
	).Replace(cmd.CustomHelpTemplate))
	root.Use = "bex"

	brandTree(root)
	overrideDocs(root)
	brandLoginOutput(root)
	loginBeforeTUI(root)
	brandRuntimeOutput(root)

	prevHelp := root.HelpFunc()
	root.SetHelpFunc(func(c *cobra.Command, args []string) {
		Refresh(root)
		prevHelp(c, args)
	})
	// Flag/arg errors call UsageFunc (UsageString), not HelpFunc — without this
	// wrapper late-added setupCommands children still print `render …` examples.
	prevUsage := root.UsageFunc()
	root.SetUsageFunc(func(c *cobra.Command) error {
		Refresh(root)
		return prevUsage(c)
	})
}

// subcommandOptional is what upstream's help reads from Runnable: a group
// that does something itself takes "[subcommand]", one that does not
// "<subcommand>". A bex-native group runs only to refuse a word that is not
// a subcommand (usage.Guard), so its help still says "<subcommand>".
func subcommandOptional(c *cobra.Command) bool {
	return c.Runnable() && !usage.HelpOnly(c)
}

// agentSkillsHelp replaces upstream's root-help "Start here (for AI agents)"
// block (v2.29), which names `render skills install` and Render's skills; the
// launcher's `skills` installs the bex pack (w8/m143). Same layout: wrapped to
// the terminal (at most 80 columns), indented two spaces.
func agentSkillsHelp(c *cobra.Command) string {
	width := maxHelpTextWidth
	if c != nil {
		if w := command.NewStream(c.OutOrStdout()).Width(); w > 0 {
			width = min(w, maxHelpTextWidth)
		}
	}
	// lipgloss wraps on words but pads every line to the width.
	lines := strings.Split(lipgloss.NewStyle().Width(max(1, width-2)).Render(
		"Install bex agent skills for deployment, debugging, and monitoring workflows. Use these skills to guide your work with the CLI."), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return style.GroupHeader.Render("Start here (for AI agents):") + "\n  " +
		style.CommandKey.Render("bex skills install --output json") + "\n\n  " +
		strings.Join(lines, "\n  ")
}

// maxHelpTextWidth is upstream's help wrap bound (cmd/helptemplate.go).
const maxHelpTextWidth = 80

// Refresh re-applies the branding walk to commands upstream added after Apply.
// The launcher registers it once as a cobra initializer so successful shell
// completion — which reads Short directly and calls neither HelpFunc nor
// UsageFunc — also sees Bex descriptions for setupCommands children (w2/043).
// The walk is idempotent, and wraps the late children's run-time output
// before cobra runs them (initializers run before RunE).
func Refresh(root *cobra.Command) {
	if root == nil {
		return
	}
	brandTree(root)
	overrideDocs(root)
	brandRuntimeOutput(root)
	brandPreRunOutput(root)
}

func brandTree(root *cobra.Command) {
	// Flags may already include inherited persistent flags after rendering help.
	// Visit each flag pointer once per walk, including persistent-only flags.
	seen := make(map[*pflag.Flag]bool)
	rewriteFlag := func(f *pflag.Flag) {
		if !seen[f] {
			f.Usage = RewriteText(f.Usage)
			seen[f] = true
		}
	}
	walk(root, func(c *cobra.Command) {
		if c.Name() == "set" && c.Parent() != nil && c.Parent().Name() == "workspace" && c.Parent().Parent() == root {
			c.Long = `Set the CLI's active workspace. All CLI commands run against the active workspace.

The active workspace is saved in $HOME/.bex/cli.yaml by default, with
persistent state under $HOME/.bex/state. Set BEX_CLI_CONFIG_DIR to relocate
both (cli.yaml and state/), or BEX_CLI_CONFIG_PATH to use an exact file path
(takes precedence over BEX_CLI_CONFIG_DIR for the config file; state still
follows the directory). An explicit, non-empty RENDER_CLI_CONFIG_PATH or
RENDER_CLI_CONFIG_DIR overrides the corresponding Bex input. Empty values are
treated as unset.`
		}
		// `jobs create` cites render.com's one-off-job plan list; Bex has no
		// such page and hostnames are deliberately never rewritten globally, so
		// the comment is dropped narrowly (w7/045, w2/044). The example commands
		// below it still go through RewriteText.
		if c.Name() == "create" && c.Parent() != nil && c.Parent().Name() == "jobs" && c.Parent().Parent() == root {
			c.Example = strings.ReplaceAll(c.Example,
				"  # See https://render.com/docs/one-off-jobs for available job plans\n", "")
		}
		path := strings.TrimPrefix(c.CommandPath(), root.CommandPath()+" ")
		if link, ok := helpDocsLinks[path]; ok {
			c.Long = strings.ReplaceAll(c.Long, link.render, link.bex)
		}
		c.Flags().VisitAll(rewriteFlag)
		c.PersistentFlags().VisitAll(rewriteFlag)
		// Upstream's own text (and its list of Render's regions) stays first.
		if f := c.Flags().Lookup("region"); f != nil && regionHelpCommands[path] && !strings.HasSuffix(f.Usage, regionHelp) {
			f.Usage = strings.TrimSuffix(f.Usage, ".") + ". " + regionHelp
		}
		c.Example = RewriteText(c.Example)
		c.Short = RewriteText(c.Short)
		c.Long = RewriteText(c.Long)
		// cobra prints Deprecated at run time ("use `render workflows tasks
		// runs` instead"), part of the run-time copy class (runtime.go).
		c.Deprecated = RewriteText(c.Deprecated)
	})
}

func overrideDocs(root *cobra.Command) {
	for _, c := range root.Commands() {
		if c.Name() != "docs" {
			continue
		}
		c.Short = "Open the Bex docs in your browser"
		c.Long = "Open the Bex docs in your browser."
		c.Example = "  # Open Bex documentation\n  bex docs"
		c.RunE = func(_ *cobra.Command, _ []string) error {
			return dashboard.Open(DocsURL)
		}
		return
	}
}

func brandLoginOutput(root *cobra.Command) {
	for _, c := range root.Commands() {
		if c.Name() != "login" || c.RunE == nil {
			continue
		}
		run := c.RunE
		c.RunE = func(c *cobra.Command, args []string) error {
			return runLogin(c, func() error { return run(c, args) })
		}
		return
	}
}

// runLogin runs login with c's stdout branded by loginOutput.
func runLogin(c *cobra.Command, login func() error) error {
	out := c.OutOrStdout()
	c.SetOut(loginOutput{out})
	defer c.SetOut(out)
	return login()
}

// loginBeforeTUI runs the device login an interactive command needs before
// upstream's root post-run starts its full-screen TUI, the way `bex login`
// runs it. Upstream draws that login (views.LoginView) inside the TUI, whose
// renderer cuts every line at the terminal width and counts the URL's leading
// tab as no columns: on a terminal narrower than the prompt, `bex services`
// showed "Opening your bro" and a verification URL without the end of its
// user_code, and the copy named the Render Dashboard. Printed as plain text
// the terminal wraps the URL instead, and loginOutput brands the prompt.
// LoginView then finds the CLI authenticated and lets the command's TUI run.
func loginBeforeTUI(root *cobra.Command) {
	post := root.PersistentPostRunE
	if post == nil {
		return
	}
	root.PersistentPostRunE = func(c *cobra.Command, args []string) error {
		if startsTUILogin(c) && loggedOut(time.Now()) {
			if err := runLogin(c, func() error { return views.NonInteractiveLogin(c) }); err != nil {
				return err
			}
		}
		return post(c, args)
	}
}

// startsTUILogin mirrors upstream's root post-run (cmd/root.go): it wraps a
// non-empty interactive stack in a LoginView unless the command is `login` or
// runs with --local.
func startsTUILogin(c *cobra.Command) bool {
	ctx := c.Context()
	if !command.GetFormatFromContext(ctx).Interactive() || tui.GetStackFromContext(ctx).IsEmpty() {
		return false
	}
	if local, err := c.Flags().GetBool("local"); err == nil && local {
		return false
	}
	return c.Name() != "login"
}

// loggedOut reports, without a request, the cases in which LoginView asks the
// user to log in: no API key in the environment, and no stored token, or one
// that expired with no refresh token left (upstream's client setup, which
// runs before this, refreshes a token that is about to expire and drops the
// refresh token when that fails). Any other stored token is left to
// LoginView's own check against the API.
func loggedOut(now time.Time) bool {
	if cfg.GetAPIKey() != "" {
		return false
	}
	stored, err := config.OAuthConfig()
	if err != nil {
		return false
	}
	if stored.Key == "" {
		return true
	}
	return stored.ExpiresAt > 0 && stored.ExpiresAt <= now.Unix() && stored.RefreshToken == ""
}

type loginOutput struct{ io.Writer }

func (w loginOutput) Write(p []byte) (int, error) {
	const prompt = "Complete login in the Render Dashboard"
	if !strings.HasPrefix(string(p), prompt) {
		return w.Writer.Write(p)
	}
	// Upstream prints the entire prompt in one Write. Limit the rewrite to its
	// fixed prefix so the device code and verification URL remain byte-exact.
	return writeBranded(w.Writer, p, []byte("Complete login in the Bex dashboard"+string(p[len(prompt):])))
}

// writeBranded writes branded in place of p and reports the write in terms of
// p, as io.Writer requires: len(p) once all of branded is written, otherwise
// a short count with an error.
func writeBranded(w io.Writer, p, branded []byte) (int, error) {
	n, err := w.Write(branded)
	if n == len(branded) {
		return len(p), err
	}
	if err == nil {
		err = io.ErrShortWrite
	}
	return min(n, len(p)), err
}

func walk(c *cobra.Command, fn func(*cobra.Command)) {
	fn(c)
	for _, child := range c.Commands() {
		walk(child, fn)
	}
}

// RewriteText applies safe, ordered branding replacements. render.yaml and
// the bex.yml filename alias are preserved; command examples that invoke
// `render` become `bex`.
func RewriteText(s string) string {
	if s == "" {
		return s
	}
	out := s
	out = strings.ReplaceAll(out, "render.yaml", renderYAMLToken)
	out = strings.ReplaceAll(out, "bex.yml", bexYAMLAlias)

	for _, pair := range []struct{ old, new string }{
		{"Render CLI", "bex CLI"},
		{"Render Dashboard", "Bex dashboard"},
		{"Render Postgres", "Bex Postgres"},
		{"Render Key Value", "Bex Key Value"},
		{"Render Workflows", "Bex Workflows"},
		{"Render agent skills", "Bex agent skills"},
		{"Render skills", "Bex skills"},
		{"Log out of Render", "Log out of Bex"},
		{"Log in to Render", "Log in to Bex"},
		{"logged out of Render", "logged out of Bex"},
		{"on Render", "on Bex"},
		{"to Render", "to Bex"},
		{"of Render", "of Bex"},
		{"with Render", "with Bex"},
		{"from Render", "from Bex"},
		{"the Render ", "the Bex "},
		{"your Render ", "your Bex "},
		{"Render reads ", "Bex reads "},
		{"`render ", "`bex "},
		{"\"render ", "\"bex "},
		{"`render`", "`bex`"},
		{"'render ", "'bex "},
		// A piped example (`echo … | render sandbox-groups images import`,
		// v2.34.0) starts mid-line, so rewriteBareCommand never sees it.
		{"| render ", "| bex "},
		// v2.41.0's `shared-filesystems` help names its create mid-sentence:
		// "Create a shared filesystem with render shared-filesystems create".
		{"with render ", "with bex "},
		// The v2.35.0 `ea blueprints` help cites upstream's default state dir
		// and config-dir input; bex's config.StateDir() is $HOME/.bex/state
		// and its config-dir input is BEX_CLI_CONFIG_DIR (bridge, w8/018).
		{"~/.render/state/", "~/.bex/state/"},
		{"RENDER_CLI_CONFIG_DIR to use a different", "BEX_CLI_CONFIG_DIR to use a different"},
	} {
		out = strings.ReplaceAll(out, pair.old, pair.new)
	}

	out = rewriteBareCommand(out)

	out = strings.ReplaceAll(out, renderYAMLToken, "render.yaml")
	out = strings.ReplaceAll(out, bexYAMLAlias, "bex.yml")
	return out
}

// rewriteBareCommand turns leading "render " on a line into "bex " without
// touching hostnames (render.com) or the protected yaml tokens.
func rewriteBareCommand(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		pad := line[:len(line)-len(trimmed)]
		switch {
		case strings.HasPrefix(trimmed, "render "):
			lines[i] = pad + "bex " + trimmed[len("render "):]
		case trimmed == "render":
			lines[i] = pad + "bex"
		}
	}
	return strings.Join(lines, "\n")
}
