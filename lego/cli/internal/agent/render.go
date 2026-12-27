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

package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	rstrings "github.com/render-oss/cli/pkg/strings"
	"gopkg.in/yaml.v3"
)

// format is the resolved --output: JSON and YAML print the API's own answer;
// text (and upstream's interactive default) prints a human summary.
type format string

const (
	formatText format = "text"
	formatJSON format = "json"
	formatYAML format = "yaml"
)

func parseFormat(value string) (format, error) {
	switch strings.ToLower(value) {
	case "", "interactive", "text":
		return formatText, nil
	case "json":
		return formatJSON, nil
	case "yaml":
		return formatYAML, nil
	}
	return "", usageError("--output must be json, yaml or text, not %q", value)
}

// minuteLayout is how text output shows a time.
const minuteLayout = "2006-01-02 15:04"

// decodeExact decodes one JSON value keeping every number's digits, and
// refuses data after it.
func decodeExact(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("the API answer has data after its JSON value")
	}
	return nil
}

// writeValue prints v, encoded as JSON, as writeRaw would print an answer.
func writeValue(w io.Writer, f format, v any) error {
	encoded, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeRaw(w, f, encoded)
}

// table is a two-column label/value block that skips empty values.
type table struct{ *tabwriter.Writer }

func newTable(w io.Writer) table { return table{tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)} }

func (t table) row(label, value string) {
	if value != "" {
		_, _ = fmt.Fprintf(t, "%s\t%s\n", label, value)
	}
}

// bindingWord words a `gh` binding (w10/m561): "on", "off", or "" when it
// inherits.
func bindingWord(b *bool) string {
	switch {
	case b == nil:
		return ""
	case *b:
		return "on"
	}
	return "off"
}

// repoBranch is "owner/repo @ branch" (or just the repo).
func repoBranch(repo, branch string) string {
	return strings.TrimSpace(repo + " " + branchSuffix(branch))
}

// sessionTitle is the session's title, else its task's first line.
func sessionTitle(s session) string { return firstNonEmpty(s.Title, firstLine(s.AgentConfig.Task)) }

// prURL is the pull request the session opened, if any.
func prURL(s session) string {
	if o := s.Outcome; o != nil && o.PullRequest != nil && o.PullRequest.URL != "" {
		return o.PullRequest.URL
	}
	return s.PRURL
}

// failureCode is the code the session's last turn failed with.
func failureCode(s session) string {
	if s.Outcome != nil && s.Outcome.FailureReasonCode != "" {
		return s.Outcome.FailureReasonCode
	}
	return s.FailureReasonCode
}

// failureLabel is the failure code with a failed start's cause:
// "SANDBOX_START_FAILED (pool_full)".
func failureLabel(s session) string {
	code := failureCode(s)
	if code != "" && s.FailureCause != "" {
		return code + " (" + s.FailureCause + ")"
	}
	return code
}

// waitingFor says what a session waits for and for how long, to follow
// "waiting" (ADR047 § w10/m497); "" when it does not wait.
func waitingFor(s session, now time.Time) string {
	if s.WaitingFor == "" {
		return ""
	}
	line := "for a sandbox machine"
	if s.WaitingSince != nil {
		line += " for " + now.Sub(*s.WaitingSince).Round(time.Second).String()
	}
	return line + ": the sandbox pool is full, and the session starts by itself when a machine frees"
}

// waitingNotice prints a waiting session's line once per wait, as a poll
// reads it.
type waitingNotice struct {
	w    io.Writer
	now  func() time.Time
	seen map[string]bool
}

func (n *waitingNotice) observe(s session) {
	if n == nil {
		return
	}
	line := waitingFor(s, n.now())
	if line == "" {
		return
	}
	key := s.ID
	if s.WaitingSince != nil {
		key += "@" + s.WaitingSince.String()
	}
	if n.seen[key] {
		return
	}
	if n.seen == nil {
		n.seen = map[string]bool{}
	}
	n.seen[key] = true
	_, _ = fmt.Fprintf(n.w, "%s waiting %s\n", s.ID, line)
}

// costUSD is the session's total cost so far, "" when none is reported.
func costUSD(s session) string {
	if s.Outcome != nil && s.Outcome.Cost != nil {
		return s.Outcome.Cost.TotalUSD
	}
	return ""
}

// showAs prints an API answer: the answer itself for -o json/yaml, else
// decoded as T and written by text.
func showAs[T any](inv *invocation, raw []byte, what string, text func(io.Writer, T) error) error {
	if inv.format != formatText {
		return writeRaw(inv.out, inv.format, raw)
	}
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if err := text(inv.out, v); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// writeRaw prints an API answer (or a JSON array of them) as JSON or YAML.
func writeRaw(w io.Writer, f format, raw []byte) error {
	if f == formatYAML {
		var value any
		if err := decodeExact(raw, &value); err != nil {
			return err
		}
		out, err := yaml.Marshal(yamlValue(value))
		if err != nil {
			return err
		}
		_, err = w.Write(out)
		return err
	}
	var buf bytes.Buffer
	// json.Indent keeps the whitespace that ends its input, and bex-api ends
	// every body with a newline: untrimmed, the output would end with a blank
	// line.
	if err := json.Indent(&buf, bytes.TrimRight(raw, " \t\r\n"), "", "  "); err != nil {
		return err
	}
	buf.WriteByte('\n')
	_, err := w.Write(buf.Bytes())
	return err
}

// yamlValue prepares a decoded API answer for yaml.Marshal. Decoded the usual
// way every JSON number is a float64, which yaml.v3 prints in exponent form
// from 1e6 up and which cannot hold every integer above 2^53: a 2 MiB file was
// `size: 2.097152e+06`, and a 16-digit id came out as a different number
// (w32/011). An integer is emitted with the API's own digits instead; a
// number with a fraction or exponent stays a float.
func yamlValue(v any) any {
	switch v := v.(type) {
	case map[string]any:
		for key, item := range v {
			v[key] = yamlValue(item)
		}
	case []any:
		for i, item := range v {
			v[i] = yamlValue(item)
		}
	case json.Number:
		if strings.ContainsAny(v.String(), ".eE") {
			if f, err := v.Float64(); err == nil {
				return f
			}
			// Outside float64's range: keep the literal, like an integer.
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Value: v.String()}
	}
	return v
}

// rawArray joins API answers into one JSON array.
func rawArray(items [][]byte) []byte {
	if len(items) == 0 {
		return []byte("[]")
	}
	return append(append([]byte("["), bytes.Join(items, []byte(","))...), ']')
}

func writeSession(w io.Writer, s session) {
	headline := s.ID + " · " + s.State
	if s.Outcome != nil && s.Outcome.Turn > 0 {
		headline += fmt.Sprintf(" (turn %d)", s.Outcome.Turn)
	}
	if s.AgentConfig.Agent != "" {
		headline += " · " + s.AgentConfig.Agent
	}
	_, _ = fmt.Fprintln(w, headline)
	tw := newTable(w)
	row := tw.row
	row("Title", s.Title)
	if s.Repo != "" {
		row("Repo", repoBranch(s.Repo, s.Branch))
	}
	row("Sandbox", s.AgentConfig.Template)
	// The session's own gh binding (w10/m561), and inherit for a repo session
	// that names none (w10/m599: `bex agent update --github-cli` changes it);
	// a repo-less session has no gh to inherit.
	if binding := bindingWord(s.AgentConfig.GitHubCLI); binding != "" || s.Repo != "" {
		row("GitHub CLI", firstNonEmpty(binding, "inherit"))
	}
	o := s.Outcome
	if o == nil {
		o = &outcome{}
	}
	pr := prURL(s)
	if s.PRState != "" {
		pr += " (" + s.PRState + ")"
	}
	row("PR", pr)
	row("Waiting", waitingFor(s, time.Now()))
	row("Delivery", o.DeliveryNote)
	if t := s.stopped; t != nil {
		label := "Changes"
		if t.Interrupted {
			label = "Stopped"
		}
		row(label, turnNote(*t))
	}
	if c := o.Cost; c != nil {
		switch {
		case c.TotalUSD != "":
			row("Cost", fmt.Sprintf("$%s (model $%s, compute $%s)", c.TotalUSD, c.ModelUSD, c.ComputeUSD))
		case c.ModelUSD != "": // a server from before computeUSD
			row("Cost", "$"+c.ModelUSD)
		}
	}
	if code := failureLabel(s); code != "" || s.FailureReason != "" {
		row("Failure", strings.TrimSpace(strings.TrimSuffix(code+": "+s.FailureReason, ": ")))
	}
	_ = tw.Flush()
	if o.Summary != "" {
		_, _ = fmt.Fprintf(w, "\nSummary\n%s\n", indent(o.Summary))
	}
	if len(o.Files) > 0 {
		_, _ = fmt.Fprintln(w, "\nFiles")
		for _, f := range o.Files {
			_, _ = fmt.Fprintf(w, "  %s  %s  %s\n", f.ID, f.Name, humanBytes(f.Size))
		}
	}
	if len(o.Result) > 0 && string(o.Result) != "null" {
		var buf bytes.Buffer
		if json.Indent(&buf, o.Result, "", "  ") == nil {
			_, _ = fmt.Fprintf(w, "\nResult\n%s\n", indent(buf.String()))
		}
	}
}

func writeSessionList(w io.Writer, sessions []session) {
	if len(sessions) == 0 {
		_, _ = fmt.Fprintln(w, "No agent sessions.")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tSTATE\tAGENT\tREPO\tTITLE\tCREATED")
	for _, s := range sessions {
		created := ""
		if !s.CreatedAt.IsZero() {
			created = s.CreatedAt.Local().Format(minuteLayout)
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", s.ID, s.State, s.AgentConfig.Agent, s.Repo, clip(s.Title, 48), created)
	}
	_ = tw.Flush()
}

func writeAttachments(w io.Writer, files []attachment) {
	if len(files) == 0 {
		_, _ = fmt.Fprintln(w, "No files.")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tTURN\tDIRECTION\tNAME\tSIZE")
	for _, f := range files {
		_, _ = fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t%s\n", f.ID, f.Turn, f.Direction, f.Name, humanBytes(f.Size))
	}
	_ = tw.Flush()
}

// uiPart is the AI SDK UI message part a transcript row carries (ADR051).
type uiPart struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ToolName  string          `json:"toolName"`
	State     string          `json:"state"`
	Input     json.RawMessage `json:"input"`
	ErrorText string          `json:"errorText"`
	Filename  string          `json:"filename"`
}

// partPrinter renders transcript parts as terminal text, once each. A row's
// identity is (turn, partIndex); a partial row is the item the stream ended
// inside of, superseded by its complete copy under a later seq (ADR051), so
// add holds it and flush shows it only if no complete copy arrived.
type partPrinter struct {
	w         io.Writer
	jsonLines bool
	reasoning bool
	prompts   map[int]string
	printed   map[partKey]bool
	held      []transcriptPart
	lastTurn  int
	// stopped are the turns a person stopped (ADR047 D12), as last read, and
	// ended the ones whose ending has been printed.
	stopped map[int]transcriptTurn
	ended   map[int]bool
}

type partKey struct {
	turn  int
	index int64
}

func newPartPrinter(w io.Writer, jsonLines, reasoning bool) *partPrinter {
	return &partPrinter{w: w, jsonLines: jsonLines, reasoning: reasoning, prompts: map[int]string{}, printed: map[partKey]bool{},
		stopped: map[int]transcriptTurn{}, ended: map[int]bool{}}
}

func (p *partPrinter) turns(turns []transcriptTurn) {
	for _, t := range turns {
		p.prompts[t.Turn] = t.Prompt
		if t.noted() {
			p.stopped[t.Turn] = t
		}
	}
}

// add prints a complete row and holds a partial one.
func (p *partPrinter) add(part transcriptPart) {
	if part.Partial {
		p.held = append(p.held, part)
		return
	}
	p.print(part)
}

// flush prints the held partial rows that no complete copy replaced.
func (p *partPrinter) flush() {
	for _, part := range p.held {
		p.print(part)
	}
	p.held = nil
	p.endTurn(p.lastTurn)
}

func (p *partPrinter) print(part transcriptPart) {
	key := partKey{part.Turn, part.PartIndex}
	if p.printed[key] {
		return
	}
	p.printed[key] = true
	if p.jsonLines {
		p.enterTurn(part.Turn)
		_, _ = fmt.Fprintf(p.w, "%s\n", compactJSON(part.raw))
		return
	}
	var ui uiPart
	if json.Unmarshal(part.Part, &ui) != nil {
		p.turnHeader(part.Turn)
		return
	}
	p.printItem(part.Turn, ui)
}

func (p *partPrinter) setPrompt(turn int, prompt string) { p.prompts[turn] = prompt }

// toolError reports a tool call's failure on its own line: the stream shows
// a call when it starts, before its outcome is known.
func (p *partPrinter) toolError(turn int, name, text string) {
	p.turnHeader(turn)
	_, _ = fmt.Fprintf(p.w, "  ✗ %s: %s\n", name, clip(errorLine(text), 120))
}

// turnError reports an error the turn itself ended with.
func (p *partPrinter) turnError(turn int, text string) {
	p.turnHeader(turn)
	_, _ = fmt.Fprintf(p.w, "error: %s\n", clip(firstLine(text), 200))
}

// enterTurn moves the printer to turn, ending the turn before it, and reports
// whether it was not there already.
func (p *partPrinter) enterTurn(turn int) bool {
	if turn == p.lastTurn {
		return false
	}
	p.endTurn(p.lastTurn)
	p.lastTurn = turn
	return true
}

// endTurn closes a turn a person stopped, once, with what became of its
// unpushed work (w22/m413): the sentence the dashboard shows under the same
// turn, or with -o json the turn as the API sent it. A turn that was not
// stopped has no ending of its own.
func (p *partPrinter) endTurn(turn int) {
	t, ok := p.stopped[turn]
	if !ok || p.ended[turn] {
		return
	}
	p.ended[turn] = true
	if p.jsonLines {
		_, _ = fmt.Fprintf(p.w, "%s\n", compactJSON(t.raw))
		return
	}
	_, _ = fmt.Fprintf(p.w, "■ %s\n", turnNote(t))
}

// turnHeader opens turn with its prompt, once.
func (p *partPrinter) turnHeader(turn int) {
	if !p.enterTurn(turn) {
		return
	}
	_, _ = fmt.Fprintf(p.w, "── turn %d ──\n", turn)
	if prompt := strings.TrimSpace(p.prompts[turn]); prompt != "" {
		_, _ = fmt.Fprintf(p.w, "> %s\n", clip(strings.ReplaceAll(prompt, "\n", " "), 200))
	}
}

// printItem renders one complete transcript item of turn: the agent's text,
// its reasoning (with --reasoning), a line per tool call, a shared file.
func (p *partPrinter) printItem(turn int, ui uiPart) {
	p.turnHeader(turn)
	switch {
	case ui.Type == "text":
		if text := strings.TrimRight(ui.Text, "\n"); text != "" {
			_, _ = fmt.Fprintln(p.w, text)
		}
	case ui.Type == "reasoning":
		if p.reasoning && strings.TrimSpace(ui.Text) != "" {
			_, _ = fmt.Fprintf(p.w, "(thinking) %s\n", strings.TrimSpace(ui.Text))
		}
	case ui.Type == "dynamic-tool" || strings.HasPrefix(ui.Type, "tool-"):
		name := ui.ToolName
		if name == "" {
			name = strings.TrimPrefix(ui.Type, "tool-")
		}
		line := "▸ " + name
		if summary := inputSummary(ui.Input); summary != "" {
			line += " " + summary
		}
		switch ui.State {
		case "output-error":
			line += " — error: " + clip(errorLine(ui.ErrorText), 120)
		case "output-denied":
			line += " — denied"
		}
		_, _ = fmt.Fprintln(p.w, line)
	case ui.Type == "file":
		_, _ = fmt.Fprintf(p.w, "file: %s\n", ui.Filename)
	}
}

// errorLine is the first line of a tool error that says something: tools
// often wrap their output in a markdown fence.
func errorLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" && strings.Trim(line, "`~") != "" {
			return line
		}
	}
	return strings.TrimSpace(text)
}

// inputSummary is the one argument that says what a tool call did.
func inputSummary(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var fields map[string]any
	if json.Unmarshal(raw, &fields) == nil {
		for _, key := range []string{"command", "file_path", "path", "url", "pattern", "query"} {
			if value, ok := fields[key].(string); ok && value != "" {
				return clip(strings.Join(strings.Fields(value), " "), 120)
			}
		}
	}
	return clip(string(compactJSON(raw)), 120)
}

func compactJSON(raw []byte) []byte {
	var buf bytes.Buffer
	if json.Compact(&buf, raw) != nil {
		return raw
	}
	return buf.Bytes()
}

func branchSuffix(branch string) string {
	if branch == "" {
		return ""
	}
	return "@ " + branch
}

func indent(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for i, line := range lines {
		lines[i] = "  " + line
	}
	return strings.Join(lines, "\n")
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return line
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// clip shortens text to at most n runes, marking the cut. It counts only what
// a terminal shows: control sequences and colors are dropped first, so a cut
// never leaves half of one open in front of what follows.
func clip(text string, n int) string {
	text = rstrings.SanitizeTerminalPlain(text)
	runes := []rune(text)
	if len(runes) <= n {
		return text
	}
	return string(runes[:n-1]) + "…"
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
