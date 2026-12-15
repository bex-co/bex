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

package main

import (
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
)

// The agent image's layers across deploys (w22/m1173). A sandbox node pulls
// every layer a deploy changed before the next session on it starts, and a
// deploy used to change 0.75 GB of the image's 2.4 GB, because the commit was a
// build argument above the apt layer. These tests read the Dockerfile the way
// BuildKit's cache does and check which layers each kind of change rebuilds.

// dockerInstr is one instruction, continuation lines joined.
type dockerInstr struct {
	op    string   // the keyword, upper case
	flags []string // the leading --flags
	args  []string // the rest
	text  string
}

func (in dockerInstr) flag(name string) (string, bool) {
	for _, f := range in.flags {
		if f == "--"+name {
			return "", true
		}
		if v, ok := strings.CutPrefix(f, "--"+name+"="); ok {
			return v, true
		}
	}
	return "", false
}

type dockerStage struct {
	name, base string
	instrs     []dockerInstr
}

type dockerfile struct {
	stages []*dockerStage
	byName map[string]*dockerStage
	// args are the global ARGs' defaults, which a stage's bare ARG inherits.
	args map[string]string
}

func parseDockerfile(src string) (*dockerfile, error) {
	df := &dockerfile{byName: map[string]*dockerStage{}, args: map[string]string{}}
	var logical []string
	var current strings.Builder
	for _, line := range strings.Split(src, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if cont, ok := strings.CutSuffix(trimmed, "\\"); ok {
			current.WriteString(cont + " ")
			continue
		}
		current.WriteString(trimmed)
		logical = append(logical, current.String())
		current.Reset()
	}
	for _, text := range logical {
		fields := strings.Fields(text)
		in := dockerInstr{op: strings.ToUpper(fields[0]), text: text}
		rest := fields[1:]
		for len(rest) > 0 && strings.HasPrefix(rest[0], "--") {
			in.flags, rest = append(in.flags, rest[0]), rest[1:]
		}
		in.args = rest
		switch {
		case in.op == "FROM":
			if len(rest) == 0 {
				return nil, fmt.Errorf("FROM without an image: %q", text)
			}
			stage := &dockerStage{base: rest[0]}
			if len(rest) == 3 && strings.EqualFold(rest[1], "AS") {
				stage.name = rest[2]
				df.byName[stage.name] = stage
			}
			df.stages = append(df.stages, stage)
		case len(df.stages) == 0:
			if in.op == "ARG" {
				name, def, _ := argDefault(in)
				df.args[name] = def
			}
		default:
			last := df.stages[len(df.stages)-1]
			last.instrs = append(last.instrs, in)
		}
	}
	if len(df.stages) == 0 {
		return nil, fmt.Errorf("no FROM")
	}
	return df, nil
}

// argDefault reads `ARG NAME[=default]`.
func argDefault(in dockerInstr) (name, def string, hasDefault bool) {
	spec := strings.TrimSpace(in.text[len("ARG"):])
	name, def, hasDefault = strings.Cut(spec, "=")
	return name, strings.Trim(def, `"`), hasDefault
}

// keyedOnContent are stages that a later step reads by content, and whose
// content depends on something outside the build context: apt-plan lists
// the .debs Debian serves today. That step is rebuilt when the outside thing
// changes, not each time the stage runs again.
var keyedOnContent = map[string]string{"apt-plan": "a Debian update"}

// imageChange is what differs between two builds besides the per-build
// arguments: build-context files, relative to lego/, and outside things.
type imageChange struct {
	paths   []string
	outside string
}

type imageLayer struct {
	instr   dockerInstr
	rebuilt bool
}

// buildCache models BuildKit's cache for one change. A step is rebuilt when
// its own inputs changed: the context files a COPY or a RUN's bind mount
// reads, the stage a COPY --from or a mount takes, or, for a RUN, an
// argument in scope that has no default and so is set per build (deploy.yml
// passes the commit). A step that is not --link is also rebuilt when any step
// before it in its stage was, or its base stage changed: its cache key
// includes everything below it. A stage changed when any of its steps was
// rebuilt. A COPY --from that names no stage is an image, which is pinned.
type buildCache struct {
	df     *dockerfile
	change imageChange
	memo   map[string]bool
}

func (c *buildCache) stageChanged(name string) bool {
	if outside, ok := keyedOnContent[name]; ok {
		return c.change.outside == outside
	}
	if changed, ok := c.memo[name]; ok {
		return changed
	}
	_, changed := c.layers(c.df.byName[name])
	c.memo[name] = changed
	return changed
}

func (c *buildCache) fromChanged(ref string) bool {
	if _, ok := c.df.byName[ref]; ok {
		return c.stageChanged(ref)
	}
	return false
}

func (c *buildCache) contextChanged(source string) bool {
	source = strings.TrimSuffix(source, "/")
	for _, p := range c.change.paths {
		if matched, _ := path.Match(source, p); matched || strings.HasPrefix(p, source+"/") {
			return true
		}
	}
	return false
}

func (c *buildCache) layers(stage *dockerStage) (layers []imageLayer, changed bool) {
	chain := c.fromChanged(stage.base)
	perBuild := false
	for _, in := range stage.instrs {
		own := false
		switch in.op {
		case "ARG":
			name, def, hasDefault := argDefault(in)
			if !hasDefault {
				def = c.df.args[name]
			}
			if def == "" && !strings.HasPrefix(name, "TARGET") && !strings.HasPrefix(name, "BUILD") {
				perBuild = true
			}
			continue
		case "RUN":
			own = perBuild
			for _, f := range in.flags {
				mount, ok := strings.CutPrefix(f, "--mount=")
				if !ok {
					continue
				}
				opts := map[string]string{}
				for _, kv := range strings.Split(mount, ",") {
					k, v, _ := strings.Cut(kv, "=")
					opts[k] = v
				}
				if from, ok := opts["from"]; ok {
					own = own || c.fromChanged(from)
				} else if opts["type"] == "bind" {
					own = own || c.contextChanged(opts["source"])
				}
			}
		case "COPY", "ADD":
			if from, ok := in.flag("from"); ok {
				own = c.fromChanged(from)
			} else {
				for _, source := range in.args[:len(in.args)-1] {
					own = own || c.contextChanged(source)
				}
			}
			if _, linked := in.flag("link"); linked {
				layers = append(layers, imageLayer{in, own})
				chain = chain || own
				continue
			}
		default:
			continue
		}
		rebuilt := chain || own
		layers = append(layers, imageLayer{in, rebuilt})
		chain = rebuilt
	}
	return layers, chain
}

// finalLayers is the image's own layers, as one change leaves them.
func (df *dockerfile) finalLayers(change imageChange) []imageLayer {
	c := &buildCache{df: df, change: change, memo: map[string]bool{}}
	layers, _ := c.layers(df.stages[len(df.stages)-1])
	return layers
}

// The image's heavy layers, each found by a word of its instruction.
var heavyLayers = map[string]string{
	"the apt layer":                "apt-get install",
	"the Go toolchain":             "--from=go-toolchain",
	"the agent CLIs":               "--from=agent-profiles",
	"the warm Go dependency cache": "--from=go-deps",
	"the driver's packages":        "--from=driver-deps",
}

// driverLayers is the most layers a driver change may rebuild: the driver
// itself, the profile manifest and the check after them.
const driverLayers = 3

func layerProblems(src string) []string {
	df, err := parseDockerfile(src)
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	// heavyAt is where each heavy layer sits in the final stage.
	heavyAt := map[string]int{}
	for i, l := range df.finalLayers(imageChange{}) {
		for name, word := range heavyLayers {
			if strings.Contains(l.instr.text, word) {
				heavyAt[name] = i
			}
		}
	}
	for name, word := range heavyLayers {
		if _, ok := heavyAt[name]; !ok {
			problems = append(problems, fmt.Sprintf("the final stage has no layer for %s (%q)", name, word))
		}
	}
	for scenario, check := range map[string]struct {
		change imageChange
		// rebuilds names the heavy layers the change rebuilds; it keeps the
		// others.
		rebuilds []string
	}{
		"a build with no change": {},
		"a driver change":        {change: imageChange{paths: []string{"agent-image/driver/src/session.ts"}}},
		"a profile change": {
			change:   imageChange{paths: []string{"backend/internal/agentsession/agent-profiles.json"}},
			rebuilds: []string{"the agent CLIs"},
		},
		"a Debian update": {
			change:   imageChange{outside: "a Debian update"},
			rebuilds: []string{"the apt layer"},
		},
	} {
		layers := df.finalLayers(check.change)
		for name, i := range heavyAt {
			if want := slices.Contains(check.rebuilds, name); layers[i].rebuilt != want {
				problems = append(problems, fmt.Sprintf("%s: %s rebuilt = %v, want %v", scenario, name, layers[i].rebuilt, want))
			}
		}
		var rebuilt []string
		lastReused := -1
		for i, l := range layers {
			if l.rebuilt {
				rebuilt = append(rebuilt, l.instr.text)
			} else {
				lastReused = i
			}
		}
		switch scenario {
		case "a build with no change":
			if len(rebuilt) > 0 {
				problems = append(problems, fmt.Sprintf("a build with no change rebuilds %d layers, from %q", len(rebuilt), rebuilt[0]))
			}
		case "a driver change":
			if len(rebuilt) > driverLayers || !strings.Contains(strings.Join(rebuilt, "\n"), "--from=driver-build") {
				problems = append(problems, fmt.Sprintf("a driver change rebuilds %d layers, want the driver's, %d at most:\n  %s", len(rebuilt), driverLayers, strings.Join(rebuilt, "\n  ")))
			}
			if len(rebuilt) > 0 && lastReused > len(layers)-1-len(rebuilt) {
				problems = append(problems, fmt.Sprintf("a driver change rebuilds %q below the reused %q: bex's own code must come last", rebuilt[0], layers[lastReused].instr.text))
			}
		}
	}
	slices.Sort(problems)
	return problems
}

// A deploy that changes only driver code rebuilds only the driver's last few
// layers; a profile change rebuilds the agent CLIs and a Debian update the
// apt layer, and neither touches the other heavy layers.
func TestADriverChangeRebuildsOnlyTheDriversLayers(t *testing.T) {
	raw, err := os.ReadFile(agentDockerfile)
	if err != nil {
		t.Fatal(err)
	}
	dockerfile := string(raw)
	if problems := layerProblems(dockerfile); len(problems) > 0 {
		t.Fatalf("lego/agent-image/Dockerfile:\n%s", strings.Join(problems, "\n"))
	}
	// The guard itself: each edit puts a heavy layer back on the deploy path.
	for name, edit := range map[string][2]string{
		"the commit above the apt layer": {
			"ARG AGENT_APT_PACKAGES\n# The first layer",
			"ARG AGENT_APT_PACKAGES\nARG AGENT_REBUILD=\n# The first layer",
		},
		"the installer built from all of the driver": {
			"COPY agent-image/driver/src/install-profiles.ts agent-image/driver/src/profiles.ts agent-image/driver/src/fs-util.ts ./src/",
			"COPY agent-image/driver/src ./src",
		},
		"the agent CLIs unlinked":   {"COPY --link --from=agent-profiles", "COPY --from=agent-profiles"},
		"the Go toolchain unlinked": {"COPY --link --from=go-toolchain", "COPY --from=go-toolchain"},
		"the driver copied early": {
			"COPY --link --from=driver-deps",
			"COPY --from=driver-build /opt/bex-agent-driver/dist /opt/bex-agent-driver/dist\nCOPY --link --from=driver-deps",
		},
	} {
		edited := strings.Replace(dockerfile, edit[0], edit[1], 1)
		if edited == dockerfile {
			t.Errorf("%s: %q is not in the Dockerfile", name, edit[0])
		} else if len(layerProblems(edited)) == 0 {
			t.Errorf("%s is not caught", name)
		}
	}
}
