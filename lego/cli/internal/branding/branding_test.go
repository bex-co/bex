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

package branding

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/render-oss/cli/cmd"
	"github.com/spf13/cobra"
)

func TestLoginOutputPreservesDeviceData(t *testing.T) {
	const data = " with code: Render Dashboard\nhttps://example.test/Render Dashboard?user_code=render.yaml\n"
	var out bytes.Buffer
	w := loginOutput{&out}
	prompt := []byte("Complete login in the Render Dashboard" + data)
	n, err := w.Write(prompt)
	if err != nil || n != len(prompt) {
		t.Fatalf("Write = %d, %v", n, err)
	}
	if want := "Complete login in the Bex dashboard" + data; out.String() != want {
		t.Fatalf("prompt = %q, want %q", out.String(), want)
	}
	out.Reset()
	if _, err := w.Write([]byte(data)); err != nil {
		t.Fatal(err)
	}
	if out.String() != data {
		t.Fatalf("non-prompt output changed: %q", out.String())
	}
}

func TestRewriteTextPreservesRenderYAML(t *testing.T) {
	in := "Validate a render.yaml Blueprint, then run:\n  render blueprints validate ./render.yaml"
	got := RewriteText(in)
	if !strings.Contains(got, "render.yaml") {
		t.Fatalf("render.yaml was corrupted: %q", got)
	}
	if strings.Contains(got, "bex.yaml") {
		t.Fatalf("invented bex.yaml: %q", got)
	}
	if !strings.Contains(got, "bex blueprints validate") {
		t.Fatalf("bare command not rewritten: %q", got)
	}
}

func TestRewriteTextBrandingPhrases(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"Use the Render CLI to manage resources on Render.", "Use the bex CLI to manage resources on Bex."},
		{"Open the Render Dashboard", "Open the Bex dashboard"},
		{"Connect to Render Postgres", "Connect to Bex Postgres"},
		{"Manage Render Key Value instances", "Manage Bex Key Value instances"},
		{"Install Render agent skills", "Install Bex agent skills"},
		{"Log out of Render", "Log out of Bex"},
		{"run `render login` later", "run `bex login` later"},
		{"  render services\n  render login", "  bex services\n  bex login"},
		{"Visit https://render.com/docs/ssh", "Visit https://render.com/docs/ssh"},
		{"bex.yml is a filename alias", "bex.yml is a filename alias"},
		{"'render workspace set <name|ID>'", "'bex workspace set <name|ID>'"},
		{"groups with \"render sandbox-groups\".", "groups with \"bex sandbox-groups\"."},
		{"Manage sandboxes for your Render workspace.", "Manage sandboxes for your Bex workspace."},
		{"validate \"render.yaml\" and \"bex.yml\"", "validate \"render.yaml\" and \"bex.yml\""},
		{"render.yaml bex.yml ~/.render/skills https://render.com RENDER_HOST renderer", "render.yaml bex.yml ~/.render/skills https://render.com RENDER_HOST renderer"},
		// v2.34.0/v2.35.0 help: piped examples, quoted references, the
		// blueprint manual-env-var state path and config-dir input.
		{"  echo \"$T\" | render sandbox-groups images import ghcr.io/a/b:1", "  echo \"$T\" | bex sandbox-groups images import ghcr.io/a/b:1"},
		{"(e.g., 'render workflows tasks list --local')", "(e.g., 'bex workflows tasks list --local')"},
		{"Render reads the pushed repository", "Bex reads the pushed repository"},
		{"at ~/.render/state/manual-env-vars/<id>.json", "at ~/.bex/state/manual-env-vars/<id>.json"},
		{"Set RENDER_CLI_CONFIG_DIR to use a different config directory.", "Set BEX_CLI_CONFIG_DIR to use a different config directory."},
		{"--local stores in .render/objects/ (RENDER_REGION)", "--local stores in .render/objects/ (RENDER_REGION)"},
		// v2.41.0 help: a command named mid-sentence, after "with".
		{"Create a shared filesystem with render shared-filesystems create --name NAME,", "Create a shared filesystem with bex shared-filesystems create --name NAME,"},
		{"with render.yaml", "with render.yaml"},
	}
	for _, tc := range cases {
		if got := RewriteText(tc.in); got != tc.want {
			t.Errorf("RewriteText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestApplySetsUseAndHelpChrome(t *testing.T) {
	root := &cobra.Command{
		Use:     "render",
		Short:   "Interact with resources on Render",
		Long:    "Welcome! Use the Render CLI on Render.",
		Example: "  render services",
	}
	root.SetHelpTemplate(cmd.CustomHelpTemplate)
	docs := &cobra.Command{
		Use:   "docs",
		Short: "Open the Render docs in your browser",
		RunE: func(_ *cobra.Command, _ []string) error {
			t.Fatal("upstream docs RunE must not run")
			return nil
		},
	}
	root.AddCommand(docs)
	ungrouped := &cobra.Command{Use: "upgrade", Short: "Update bex"}
	root.AddCommand(ungrouped)

	Apply(root, "1.2.3")

	if root.Use != "bex" {
		t.Errorf("Use = %q, want bex", root.Use)
	}
	if root.Short != "Interact with resources on Bex" {
		t.Errorf("Short = %q", root.Short)
	}
	if !strings.Contains(root.Example, "bex services") || strings.Contains(root.Example, "render services") {
		t.Errorf("Example = %q", root.Example)
	}
	if !strings.Contains(root.Long, "bex CLI") || strings.Contains(root.Long, "Render CLI") {
		t.Errorf("Long = %q", root.Long)
	}
	if !strings.Contains(root.HelpTemplate(), `(eq .CommandPath "bex")`) {
		t.Errorf("help template missing bex CommandPath check:\n%s", root.HelpTemplate())
	}
	if docs.Short != "Open the Bex docs in your browser" {
		t.Errorf("docs Short = %q", docs.Short)
	}
	if docs.Example != "  # Open Bex documentation\n  bex docs" {
		t.Errorf("docs Example = %q", docs.Example)
	}
	if docs.Long != "Open the Bex docs in your browser." {
		t.Errorf("docs Long = %q", docs.Long)
	}
	// `render docs` opens Render's public docs site; `bex docs` opens Bex's,
	// never a source file in the repository (w32/005).
	if DocsURL != "https://bex.co/docs" {
		t.Errorf("DocsURL = %q, want the public Bex docs site", DocsURL)
	}
}

func TestHelpFuncRebrandsLateAddedCommands(t *testing.T) {
	root := &cobra.Command{Use: "render", Short: "on Render"}
	root.SetHelpTemplate(cmd.CustomHelpTemplate)
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	Apply(root, "9.9.9")

	late := &cobra.Command{
		Use:     "postgres",
		Short:   "Manage Render Postgres databases",
		Example: "  render postgres list",
	}
	root.AddCommand(late)

	// HelpFunc re-walks after upstream setupCommands-style late AddCommand.
	root.HelpFunc()(root, nil)

	if late.Short != "Manage Bex Postgres databases" {
		t.Errorf("late Short = %q", late.Short)
	}
	if !strings.Contains(late.Example, "bex postgres list") {
		t.Errorf("late Example = %q", late.Example)
	}
}

func TestUsageFuncRebrandsLateAddedCommands(t *testing.T) {
	root := &cobra.Command{Use: "render", Short: "on Render"}
	root.SetHelpTemplate(cmd.CustomHelpTemplate)
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	Apply(root, "9.9.9")

	late := &cobra.Command{
		Use:     "services",
		Short:   "Manage Render services",
		Example: "  render services update my-service --name my-new-name",
	}
	update := &cobra.Command{
		Use:     "update",
		Short:   "Update a service on Render",
		Example: "  render services update my-service --name my-new-name\n  render services update srv-abc123 --plan 2c-4g",
	}
	update.Flags().String("workspace", "", "set via 'render workspace set'")
	late.AddCommand(update)
	root.AddCommand(late)

	usage := update.UsageString()
	if strings.Contains(usage, "render ") {
		t.Fatalf("usage still contains unbranded render command:\n%s", usage)
	}
	if !strings.Contains(usage, "bex services update") {
		t.Fatalf("usage missing bex-branded examples:\n%s", usage)
	}
	if got := update.Flags().Lookup("workspace").Usage; got != "set via 'bex workspace set'" {
		t.Fatalf("flag usage = %q", got)
	}
}

func TestBrandTreeFlagHelpIsIdempotent(t *testing.T) {
	root := &cobra.Command{Use: "bex"}
	root.PersistentFlags().String("workspace", "", "Set via 'render workspace set'")
	child := &cobra.Command{Use: "child"}
	child.Flags().String("file", "render.yaml", "Read render.yaml or bex.yml")
	root.AddCommand(child)
	// Cobra may merge inherited flags into Flags while preparing help.
	child.InheritedFlags()
	for i := 0; i < 2; i++ {
		brandTree(root)
		if got := child.InheritedFlags().Lookup("workspace").Usage; got != "Set via 'bex workspace set'" {
			t.Fatalf("walk %d: inherited flag usage = %q", i, got)
		}
		file := child.Flags().Lookup("file")
		if file.Usage != "Read render.yaml or bex.yml" || file.DefValue != "render.yaml" {
			t.Fatalf("walk %d changed file metadata: %+v", i, file)
		}
	}
}

// loggedOut answers, without a request, only where upstream's LoginView would
// certainly ask for a login; every other stored token is LoginView's to check.
func TestLoggedOutNeedsNoRequest(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	for _, tc := range []struct {
		name   string
		envKey string
		config string
		want   bool
	}{
		{name: "no config", want: true},
		{name: "no stored token", config: "version: 1\nworkspace: tea-x\n", want: true},
		{name: "environment key", envKey: "rnd_key", want: false},
		{name: "valid token", config: "api:\n  key: tok\n  expires_at: 1800003600\n", want: false},
		{name: "token without expiry", config: "api:\n  key: tok\n", want: false},
		{name: "expired with refresh token", config: "api:\n  key: tok\n  expires_at: 1799996400\n  refreshtoken: ref\n", want: false},
		{name: "expired without refresh token", config: "api:\n  key: tok\n  expires_at: 1799996400\n", want: true},
		{name: "unreadable config", config: "api: [", want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "cli.yaml")
			if tc.config != "" {
				if err := os.WriteFile(path, []byte(tc.config), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("RENDER_CLI_CONFIG_PATH", path)
			t.Setenv("RENDER_API_KEY", tc.envKey)
			if got := loggedOut(now); got != tc.want {
				t.Errorf("loggedOut() = %v, want %v", got, tc.want)
			}
		})
	}
}
