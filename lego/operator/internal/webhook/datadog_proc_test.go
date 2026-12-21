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

package webhook

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// procFixture is a /proc as the reader sees it in an instance Pod's shared
// process namespace: the pause process, CloudNativePG's instance manager and
// a postgres process it started, each with the cgroup its container sees.
type procFixture struct {
	t        *testing.T
	proc     string
	out      string
	millicpu int
}

const fixtureMiB = 1 << 20

func newProcFixture(t *testing.T, millicpu int) *procFixture {
	t.Helper()
	f := &procFixture{t: t, proc: t.TempDir(), out: filepath.Join(t.TempDir(), "proc"), millicpu: millicpu}
	f.write("uptime", "1000.00 9000.00\n")
	f.write("stat", "cpu  9000 0 9000 900000 0 0 0 0 0 0\ncpu0 4500 0 4500 450000 0 0 0 0 0 0\nintr 7 1 2\nctxt 123456\nbtime 1765000000\nprocesses 4242\nprocs_running 2\nprocs_blocked 0\n")
	f.write("cpuinfo", "processor\t: 0\nmodel name\t: Node CPU\nflags\t\t: fpu\n\nprocessor\t: 1\nmodel name\t: Node CPU\nflags\t\t: fpu\n\n")
	f.write("meminfo", "MemTotal:       32808040 kB\n")
	for _, dir := range []string{"net", "sys"} {
		if err := os.MkdirAll(filepath.Join(f.proc, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f.process(1, "pause", 0)
	f.process(45, "manager", 0)
	f.process(123, "postgres", 45)
	f.cgroup(45, 300*fixtureMiB, 100*fixtureMiB, 0, 0)
	f.cgroup(123, 0, 0, 0, 0)
	return f
}

func (f *procFixture) write(name, body string) {
	f.t.Helper()
	path := filepath.Join(f.proc, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *procFixture) process(pid int, comm string, parent int) {
	f.write(fmt.Sprintf("%d/comm", pid), comm+"\n")
	f.write(fmt.Sprintf("%d/stat", pid), fmt.Sprintf("%d (%s) S %d %d 0 0\n", pid, comm, parent, pid))
}

// cgroup writes the cgroup pid's container sees: memory.current, the page
// cache's inactive part, and the CPU it has used.
func (f *procFixture) cgroup(pid int, current, inactiveFile, userUsec, systemUsec int64) {
	dir := fmt.Sprintf("%d/root/sys/fs/cgroup/", pid)
	f.write(dir+"memory.current", strconv.FormatInt(current, 10)+"\n")
	f.write(dir+"memory.stat", fmt.Sprintf("anon %d\nfile %d\ninactive_file %d\nshmem %d\nslab %d\nslab_reclaimable %d\nslab_unreclaimable %d\npagetables %d\n",
		current-inactiveFile, inactiveFile+8*fixtureMiB, inactiveFile, 4*fixtureMiB, 2*fixtureMiB, fixtureMiB, fixtureMiB, fixtureMiB))
	f.write(dir+"cpu.stat", fmt.Sprintf("usage_usec %d\nuser_usec %d\nsystem_usec %d\nnr_periods 0\n", userUsec+systemUsec, userUsec, systemUsec))
}

func (f *procFixture) env() []string {
	return append(os.Environ(), "DATADOG_PROC_SOURCE="+f.proc, "DATADOG_PROC_DIR="+f.out,
		"DATADOG_PLAN_MEMORY="+strconv.Itoa(256*fixtureMiB), "DATADOG_PLAN_CPU="+strconv.Itoa(f.millicpu))
}

// run runs the reader's functions, then commands, in a shell of its own.
func (f *procFixture) run(commands string) {
	f.t.Helper()
	cmd := exec.Command("sh", "-c", datadogProcFunctions+commands)
	cmd.Env = f.env()
	if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
		f.t.Fatalf("reader: %v\n%s", err, out)
	}
}

// read is the field of a file the reader wrote: a meminfo field in kB, or
// the stat cpu line's.
func (f *procFixture) read(file string) string {
	f.t.Helper()
	body, err := os.ReadFile(filepath.Join(f.out, file))
	if err != nil {
		f.t.Fatal(err)
	}
	return string(body)
}

func (f *procFixture) meminfo(field string) int64 {
	f.t.Helper()
	for line := range strings.SplitSeq(f.read("meminfo"), "\n") {
		name, value, _ := strings.Cut(line, ":")
		if name == field {
			kb, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(value), " kB"), 10, 64)
			if err != nil {
				f.t.Fatalf("%s = %q", field, value)
			}
			return kb
		}
	}
	f.t.Fatalf("meminfo has no %s:\n%s", field, f.read("meminfo"))
	return 0
}

// cpu is the stat cpu line's user, system and idle ticks.
func (f *procFixture) cpu() (user, system, idle int64) {
	f.t.Helper()
	line, _, _ := strings.Cut(f.read("stat"), "\n")
	fields := strings.Fields(line)
	if len(fields) != 11 || fields[0] != "cpu" {
		f.t.Fatalf("stat cpu line = %q", line)
	}
	n := func(s string) int64 {
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			f.t.Fatalf("stat cpu line = %q", line)
		}
		return v
	}
	return n(fields[1]), n(fields[3]), n(fields[4])
}

// TestDatadogProcMemoryIsThePlans pins w6/m1157 t003's meminfo: MemTotal is
// the plan's RAM, used is PostgreSQL's container memory capped at it, and
// MemAvailable leaves out the inactive page cache.
func TestDatadogProcMemoryIsThePlans(t *testing.T) {
	f := newProcFixture(t, 100)
	f.run("links; pass")
	// 300 MiB used in a 256 MiB plan's 512 MiB container: all of it in use.
	if got := f.meminfo("MemTotal"); got != 256*1024 {
		t.Fatalf("MemTotal = %d kB, want the plan's 262144", got)
	}
	if got := f.meminfo("MemFree"); got != 0 {
		t.Errorf("MemFree = %d kB, want 0: used is capped at the plan", got)
	}
	if got := f.meminfo("MemAvailable"); got != 56*1024 {
		t.Errorf("MemAvailable = %d kB, want 57344: 256 MiB less 300 MiB used less 100 MiB inactive cache", got)
	}
	if got := f.meminfo("Cached"); got != 108*1024 {
		t.Errorf("Cached = %d kB, want memory.stat's file", got)
	}
	for _, zero := range []string{"SwapTotal", "SwapFree", "Buffers"} {
		if got := f.meminfo(zero); got != 0 {
			t.Errorf("%s = %d kB, want 0", zero, got)
		}
	}

	f.cgroup(45, 100*fixtureMiB, 30*fixtureMiB, 0, 0)
	f.run("pass")
	if got := f.meminfo("MemFree"); got != 156*1024 {
		t.Errorf("MemFree = %d kB at 100 MiB used, want 159744", got)
	}
	if got := f.meminfo("MemAvailable"); got != 186*1024 {
		t.Errorf("MemAvailable = %d kB at 100 MiB used and 30 MiB inactive cache, want 190464", got)
	}
}

// TestDatadogProcReadsThePostgresContainersCgroup: the reader climbs from a
// postgres process to its container's first process, whose cgroup is the
// container's, and never to the Pod's pause process an orphan's parent is.
// With no postgres process at all, it reports the plan with nothing used.
func TestDatadogProcReadsThePostgresContainersCgroup(t *testing.T) {
	f := newProcFixture(t, 100)
	// The postgres process's own cgroup files say nothing is used; the
	// instance manager's, above it, say 300 MiB.
	f.run("links; pass")
	if got := f.meminfo("MemFree"); got != 0 {
		t.Fatalf("MemFree = %d kB, want 0 from the instance manager's cgroup", got)
	}

	// The postmaster's backend orphaned to pause, which is the parent of
	// every orphan in a shared process namespace.
	if err := os.RemoveAll(filepath.Join(f.proc, "123")); err != nil {
		t.Fatal(err)
	}
	f.process(124, "postgres", 1)
	f.cgroup(124, 50*fixtureMiB, 0, 0, 0)
	f.cgroup(1, 10*fixtureMiB, 0, 0, 0)
	f.run("pass")
	if got := f.meminfo("MemFree"); got != 206*1024 {
		t.Fatalf("MemFree = %d kB, want 210944 from the orphan's cgroup, not pause's", got)
	}

	if err := os.RemoveAll(filepath.Join(f.proc, "124")); err != nil {
		t.Fatal(err)
	}
	f.run("pass")
	if free, total := f.meminfo("MemFree"), f.meminfo("MemTotal"); free != total {
		t.Fatalf("MemFree = %d kB with no postgres process, want all of %d", free, total)
	}
}

// TestDatadogProcCPUIsSharesOfThePlans pins t003's stat: user and system are
// PostgreSQL's, and idle is the rest of the plan's CPU since the reader
// started, so a database using its whole 0.1 CPU reads 100 % busy. A
// container that starts again counts from zero, and no counter goes back.
func TestDatadogProcCPUIsSharesOfThePlans(t *testing.T) {
	f := newProcFixture(t, 100)
	f.cgroup(45, 0, 0, 5_000_000, 1_000_000) // CPU used before the reader's first look
	f.run("links; pass")
	if user, system, idle := f.cpu(); user != 0 || system != 0 || idle != 0 {
		t.Fatalf("first pass cpu = %d %d %d, want nothing counted yet", user, system, idle)
	}

	// 10 s later: the plan's 0.1 CPU is 100 ticks, of which PostgreSQL used
	// 0.4 s user and 0.1 s system.
	f.write("uptime", "1010.00 9000.00\n")
	f.cgroup(45, 0, 0, 5_400_000, 1_100_000)
	f.run("pass")
	if user, system, idle := f.cpu(); user != 40 || system != 10 || idle != 50 {
		t.Fatalf("cpu = %d %d %d, want 40 10 50: PostgreSQL's ticks and the rest of the plan's", user, system, idle)
	}

	// A busy 10 s: the whole plan, 100 ticks, then a container restart whose
	// new cgroup counts 0.3 s from zero.
	f.write("uptime", "1020.00 9000.00\n")
	f.cgroup(45, 0, 0, 6_400_000, 1_100_000)
	f.run("pass")
	if user, system, idle := f.cpu(); user != 140 || system != 10 || idle != 50 {
		t.Fatalf("busy cpu = %d %d %d, want 140 10 50: 100 %% of the plan", user, system, idle)
	}
	f.write("uptime", "1030.00 9000.00\n")
	f.cgroup(45, 0, 0, 300_000, 0)
	f.run("pass")
	if user, system, idle := f.cpu(); user != 170 || system != 10 || idle != 120 {
		t.Fatalf("after a restart cpu = %d %d %d, want 170 10 120", user, system, idle)
	}

	stat := f.read("stat")
	if !strings.Contains(stat, "\nctxt 123456\n") || !strings.Contains(stat, "\nbtime 1765000000\n") || strings.Contains(stat, "cpu0") {
		t.Errorf("stat = %q, want the node's other lines and no per-CPU line", stat)
	}
}

// TestDatadogProcCountsWholeProcessors: cpuinfo has the plan's CPU rounded
// up, with the node's model.
func TestDatadogProcCountsWholeProcessors(t *testing.T) {
	for millicpu, want := range map[int]int{100: 1, 500: 1, 1000: 1, 1500: 2, 2000: 2, 2500: 3} {
		f := newProcFixture(t, millicpu)
		f.run("links; pass")
		cpuinfo := f.read("cpuinfo")
		if got := strings.Count(cpuinfo, "processor\t:"); got != want {
			t.Errorf("%dm: %d processors, want %d:\n%s", millicpu, got, want, cpuinfo)
		}
		if got := strings.Count(cpuinfo, "model name\t: Node CPU"); got != want {
			t.Errorf("%dm: %d model names, want one per processor", millicpu, got)
		}
	}
}

// TestDatadogProcLinksTheRestOfProc: the agent's /proc is its own for every
// entry but the three files, and no process's.
func TestDatadogProcLinksTheRestOfProc(t *testing.T) {
	f := newProcFixture(t, 100)
	f.run("links; pass")
	for name, want := range map[string]string{"net": "/proc/net", "sys": "/proc/sys", "uptime": "/proc/uptime"} {
		if got, err := os.Readlink(filepath.Join(f.out, name)); err != nil || got != want {
			t.Errorf("%s -> %q (%v), want %s", name, got, err, want)
		}
	}
	for _, name := range []string{"meminfo", "cpuinfo", "stat"} {
		if info, err := os.Lstat(filepath.Join(f.out, name)); err != nil || !info.Mode().IsRegular() {
			t.Errorf("%s is not a file the reader wrote: %v", name, err)
		}
	}
	for _, name := range []string{"1", "45", "123"} {
		if _, err := os.Lstat(filepath.Join(f.out, name)); !os.IsNotExist(err) {
			t.Errorf("process %s is linked: %v", name, err)
		}
	}
	// The directory is the reader's own, so the kernel's protected_symlinks
	// lets the agent's uid follow its links: no sticky, world-writable bit.
	if info, err := os.Stat(f.out); err != nil || info.Mode()&(os.ModeSticky|0o002) != 0 {
		t.Errorf("%s = %v (%v), want a directory only the reader writes", f.out, info.Mode(), err)
	}
	f.run("links") // a reader that starts again in the same Pod
}

// TestDatadogProcStopsOnTerm: the whole reader writes the three files at
// once and stops at TERM, not after its sleep or the Pod's grace period.
func TestDatadogProcStopsOnTerm(t *testing.T) {
	f := newProcFixture(t, 100)
	cmd := exec.Command("sh", "-c", datadogProcReader)
	cmd.Env = f.env()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	deadline := time.Now().Add(10 * time.Second)
	for _, err := os.Stat(filepath.Join(f.out, "stat")); err != nil; _, err = os.Stat(filepath.Join(f.out, "stat")) {
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatal("the reader wrote no stat")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("reader exited %v on TERM, want 0", err)
		}
	case <-time.After(3 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the reader did not stop on TERM")
	}
}
