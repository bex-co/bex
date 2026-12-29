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

package agentsessions

import (
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// allocatedBy is every byte run allocates, freed or not.
func allocatedBy(run func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	run()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// peakHeap is the most heap run holds above what was live before it, sampled
// every half millisecond.
func peakHeap(run func()) int64 {
	base := liveHeap()
	done := make(chan struct{})
	go func() {
		defer close(done)
		run()
	}()
	peak := int64(0)
	for {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		peak = max(peak, int64(m.HeapAlloc)-base)
		select {
		case <-done:
			return peak
		case <-time.After(500 * time.Microsecond):
		}
	}
}

func skillWith(extra string) string {
	return "---\nname: a\ndescription: d\n" + extra + "\n---\nbody\n"
}

// nestedSkill is a document of about size bytes: lines inside flow sequences
// nested as deep as half of it allows.
func nestedSkill(size int, before, line, after string) string {
	depth := min(size/4, 9_000)
	lines := (size - 2*depth) / len(line)
	return skillWith("x: " + strings.Repeat("[", depth) + before + strings.Repeat(line, lines) + after + strings.Repeat("]", depth))
}

// Reading a skill document takes memory in proportion to the limits of a
// skill, whatever the document holds.
func TestParseSkillAllocatesWithinItsLimits(t *testing.T) {
	const limit = 64 << 20
	for name, content := range map[string]string{
		"20 KB nested, quoted lines":   nestedSkill(20_000, "'a", "\n\n", "'"),
		"20 KB nested, comment lines":  nestedSkill(20_000, "\n", "#\n", "a"),
		"32 KiB nested, quoted lines":  nestedSkill(maxSkillFrontmatterBytes-100, "'a", "\n\n", "'"),
		"32 KiB nested, comment lines": nestedSkill(maxSkillFrontmatterBytes-100, "\n", "#\n", "a"),
		"32 KiB flow sequence":         skillWith("x: [" + strings.Repeat("a,", maxSkillFrontmatterBytes/2-50) + "]"),
		"64 KB nested, quoted lines":   nestedSkill(64_000, "'a", "\n\n", "'"),
		"64 KB nested, comment lines":  nestedSkill(64_000, "\n", "#\n", "a"),
		"2 MiB flow mapping":           skillWith("x: {" + strings.Repeat("a,", 1<<20) + "}"),
		"2 MiB body":                   skillWith("x: 1") + strings.Repeat("b", 2<<20),
	} {
		t.Run(name, func(t *testing.T) {
			var err error
			got := allocatedBy(func() { _, err = parseSkill(content) })
			t.Logf("%d bytes: %d KiB allocated, %v", len(content), got>>10, err)
			if codeOf(err) != "AGENT_SKILL_INVALID" {
				t.Errorf("err = %v, want AGENT_SKILL_INVALID", err)
			}
			if got > limit {
				t.Errorf("allocated %d MiB, want at most %d", got>>20, limit>>20)
			}
		})
	}
}

// The costliest skill within every limit is mostly nesting. Many read or
// written at once hold little more than one does.
func TestSkillsAtOnceHoldLittleMoreThanOne(t *testing.T) {
	depth := (maxSkillExtraBytes - len("x: \n")) / 2
	content := skillWith("x: " + strings.Repeat("[", depth) + strings.Repeat("]", depth))
	doc, err := parseSkill(content)
	if err != nil {
		t.Fatalf("a skill at the extra keys' limit = %v", err)
	}
	row := store.AgentSkill{Name: doc.Name, Description: doc.Description, Body: doc.Body, Extra: doc.Extra, Triggers: defaultSkillTriggers}
	peak := peakHeap(func() {
		var running sync.WaitGroup
		for range 32 {
			running.Go(func() { _, _ = parseSkill(content) })
			running.Go(func() { renderSkill(row, "") })
		}
		running.Wait()
	})
	t.Logf("64 at once held %d MiB", peak>>20)
	if peak > 128<<20 {
		t.Errorf("64 at once held %d MiB, want at most 128", peak>>20)
	}
}

// The extra keys' limit is on what is stored, so the message names it rather
// than the YAML.
func TestSkillExtraFrontmatterLimit(t *testing.T) {
	key := "license: "
	fits := key + strings.Repeat("x", maxSkillExtraBytes-len(key)-1)
	if doc, err := parseSkill(skillWith(fits)); err != nil || doc.Extra != fits+"\n" {
		t.Fatalf("16 KiB of extra keys = %d bytes, %v", len(doc.Extra), err)
	}
	_, err := parseSkill(skillWith(fits + "x"))
	if codeOf(err) != "AGENT_SKILL_INVALID" || !strings.Contains(err.Error(), "other frontmatter is at most 16 KiB") {
		t.Fatalf("a byte more = %v", err)
	}
	_, err = parseSkill(skillWith("#" + strings.Repeat("x", maxSkillFrontmatterBytes)))
	if codeOf(err) != "AGENT_SKILL_INVALID" || !strings.Contains(err.Error(), "frontmatter is at most 32 KiB") {
		t.Fatalf("frontmatter past 32 KiB = %v", err)
	}
}

// A skill at every limit at once is saved, read back and saved again
// unchanged, in LF and in CRLF.
func TestLargestSkillRoundTrips(t *testing.T) {
	admin := caller("admin")
	key := "license: "
	for name, char := range map[string]string{"ASCII": "d", "CJK": "技", "emoji": "🚀"} {
		t.Run(name, func(t *testing.T) {
			svc := environmentService("tea-a", newFakeEnvironments())
			svc.Skills = newFakeSkills()
			largest := store.AgentSkill{
				Name:        strings.Repeat("n", maxSkillNameLen),
				Description: strings.Repeat(char, maxSkillDescriptionLen),
				Triggers:    []string{skillTriggerUser},
				Extra:       key + strings.Repeat("x", maxSkillExtraBytes-len(key)-1) + "\n",
				Body:        strings.Repeat("a line of text.\n", maxSkillBodyBytes/16),
			}
			content := renderSkill(largest, "")
			created, err := svc.CreateAgentSkill(admin, "tea-a", AgentSkillInput{Content: &content})
			if err != nil {
				t.Fatalf("create of %d bytes: %v", len(content), err)
			}
			if created.Content != content || created.Description != largest.Description || created.Body != largest.Body {
				t.Fatalf("created %d bytes, want the %d sent", len(created.Content), len(content))
			}
			crlf := strings.ReplaceAll(content, "\n", "\r\n")
			for _, again := range []string{created.Content, crlf} {
				saved, err := svc.UpdateAgentSkill(admin, "tea-a", created.ID, AgentSkillInput{Content: &again})
				if err != nil {
					t.Fatalf("save again: %v", err)
				}
				if saved.Version != created.Version || saved.Content != content {
					t.Fatalf("saved again as version %d, %d bytes; want version %d unchanged", saved.Version, len(saved.Content), created.Version)
				}
			}
		})
	}
}
