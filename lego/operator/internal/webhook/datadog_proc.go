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
	"slices"
	"strconv"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's agent reports system.cpu.num_cores and system.mem.total "as chosen
// by your database compute plan" (render.com/docs/datadog), and its
// system.mem.* and system.cpu.* then describe the database within that plan.
// The agent's cpu and memory checks read only /proc/cpuinfo, /proc/stat and
// /proc/meminfo (Datadog Agent 7.86.1, gopsutil v4.26.9), which describe the
// node. So a reader beside the agent writes the three files for PostgreSQL's
// container within the plan, and the agent reads them as its HOST_PROC
// (w6/m1157, ADR009 § Datadog monitoring).
//
// The reader finds PostgreSQL's cgroup at /proc/<pid>/root/sys/fs/cgroup of a
// process in its container, which it can see because the Pod shares one
// process namespace, and may read because it runs as PostgreSQL's own uid. It
// runs the Pod's PostgreSQL image, already pulled and already trusted with
// the data. The agent runs under a uid of its own, so it can read nothing of
// PostgreSQL's processes but what /proc shows every uid.

// DatadogProcContainer is the reader's name.
const DatadogProcContainer = "datadog-proc"

const (
	// cnpgPostgresContainer is CloudNativePG's PostgreSQL container, whose
	// image the reader runs.
	cnpgPostgresContainer = "postgres"
	// datadogProcVolume is mounted at datadogProcMount in the reader and the
	// agent. The reader writes datadogProcPath inside it, a directory of its
	// own that the agent reads as its HOST_PROC: the volume's own root is
	// sticky and world-writable, and the kernel's protected_symlinks follows
	// no link of the reader's there for the agent's uid (dev-6,
	// w6/m1157/t001).
	datadogProcVolume = "datadog-proc"
	datadogProcMount  = "/bex"
	datadogProcPath   = datadogProcMount + "/proc"
	// postgresUID is PostgreSQL's uid and gid in CloudNativePG's instance
	// Pods (its postgresUID and postgresGID defaults, which bex keeps).
	postgresUID int64 = 26
	// datadogAgentUID is the agent's uid beside the reader: any but
	// PostgreSQL's, so the agent cannot read PostgreSQL's processes'
	// environment, memory or filesystem, nor signal them. The agent needs
	// PostgreSQL's uid for nothing: its checks come from a Secret volume, its
	// key from the environment, and the disk check only statfs's the data
	// volume's mount point.
	datadogAgentUID int64 = 65532
)

// datadogProcReader is the reader's script. Its environment names the plan's
// RAM in bytes (DATADOG_PLAN_MEMORY), its CPU in millicores
// (DATADOG_PLAN_CPU) and the directory it writes (DATADOG_PROC_DIR), which
// it creates. It links the directory's other entries to /proc, then every
// five seconds rewrites meminfo, cpuinfo and stat there, each to a hidden
// name it then renames, so the agent never reads half a file. TERM, which
// the kubelet sends to stop the Pod, ends it at once.
const datadogProcReader = datadogProcFunctions + `
trap 'exit 0' TERM INT
links
while :; do
  pass
  sleep 5 & wait "$!"
done`

// datadogProcFunctions are the reader's links and pass, and the figures
// program pass runs; DATADOG_PROC_SOURCE stands in for /proc in tests.
//
// postgres_pid finds a postgres process whose cgroup the reader can read and
// climbs to its container's first process, CloudNativePG's instance manager,
// so a restart of the postmaster does not lose the cgroup. PID 1 is the
// Pod's pause process, never one of PostgreSQL's.
//
// The figures (the milestone's "Choices the user will meet"):
//
//   - meminfo: MemTotal is the plan's RAM, used is PostgreSQL's
//     memory.current capped at it, page cache included as a host's
//     MemTotal - MemFree includes it, and MemFree is the rest. MemAvailable
//     leaves out the inactive page cache. The kernel's fields come from
//     memory.stat. There is no swap, and nothing is used while no
//     PostgreSQL process runs.
//   - cpuinfo: the plan's CPU rounded up to whole processors, each with the
//     node's first processor's model, as the agent counts only whole ones.
//   - stat: one cpu line, whose user and system are PostgreSQL's user_usec
//     and system_usec since the reader started, and whose idle is the rest
//     of the plan's CPU over that time, in USER_HZ ticks: the agent's
//     system.cpu.user is then a share of the plan's CPU. A container that
//     starts again counts from zero, and idle never goes back. The other
//     lines are the node's, as lxcfs leaves them, and there is no per-CPU
//     line: the agent's checks read only the aggregate one.
//
// .state keeps the CPU counted between passes, so a reader that starts again
// in the same Pod continues the counters the agent has seen.
const datadogProcFunctions = `proc=${DATADOG_PROC_SOURCE:-/proc} out=$DATADOG_PROC_DIR pg=
figures='
function value(file,    line) {
  if ((getline line < file) <= 0) line = ""
  close(file)
  return line
}
function fields(file, into,    line, kv) {
  while ((getline line < file) > 0)
    if (split(line, kv, " ") >= 2) into[kv[1]] = kv[2] + 0
  close(file)
}
function min(a, b) { return a < b ? a : b }
function max(a, b) { return a > b ? a : b }
function kb(name, bytes) { printf "%-16s%.0f kB\n", name ":", int(bytes / 1024) > meminfo }
BEGIN {
  meminfo = out "/.meminfo"; cpuinfo = out "/.cpuinfo"; stat = out "/.stat"; state = out "/.state.new"
  split(value(proc "/uptime"), uptime, " ")
  now = int(uptime[1] * 100)
  if (split(value(out "/.state"), st, " ") != 6) { st[1] = -1; st[2] = -1; st[3] = 0; st[4] = 0; st[5] = 0; st[6] = now }
  for (i = 1; i <= 6; i++) st[i] += 0
  total = memory + 0
  current = -1
  if (cgroup != "") {
    current = value(cgroup "/memory.current")
    current = (current == "") ? -1 : current + 0
    fields(cgroup "/memory.stat", mem)
    fields(cgroup "/cpu.stat", cpu)
  }
  used = 0; available = total
  if (current >= 0) {
    used = min(current, total)
    available = total - min(max(current - mem["inactive_file"], 0), total)
  }
  kb("MemTotal", total); kb("MemFree", total - used); kb("MemAvailable", available)
  kb("Buffers", 0); kb("Cached", min(mem["file"], total)); kb("SwapCached", 0)
  kb("Shmem", min(mem["shmem"], total)); kb("Slab", mem["slab"])
  kb("SReclaimable", mem["slab_reclaimable"]); kb("SUnreclaim", mem["slab_unreclaimable"])
  kb("PageTables", mem["pagetables"]); kb("SwapTotal", 0); kb("SwapFree", 0)
  kb("CommitLimit", total); kb("Committed_AS", mem["anon"] + mem["shmem"])
  close(meminfo)

  cpus = int((millicores + 999) / 1000)
  if (cpus < 1) cpus = 1
  n = 0
  while ((getline line < (proc "/cpuinfo")) > 0 && line != "")
    if (line !~ /^processor[ \t]*:/) model[++n] = line
  close(proc "/cpuinfo")
  for (i = 0; i < cpus; i++) {
    printf "processor\t: %d\n", i > cpuinfo
    for (j = 1; j <= n; j++) print model[j] > cpuinfo
    print "" > cpuinfo
  }
  close(cpuinfo)

  if ("user_usec" in cpu) {
    if (st[1] >= 0) {
      st[3] += (cpu["user_usec"] >= st[1]) ? cpu["user_usec"] - st[1] : cpu["user_usec"]
      st[4] += (cpu["system_usec"] >= st[2]) ? cpu["system_usec"] - st[2] : cpu["system_usec"]
    }
    st[1] = cpu["user_usec"]; st[2] = cpu["system_usec"]
  }
  user = int(st[3] / 10000); sys = int(st[4] / 10000)
  st[5] = max(st[5], int((now - st[6]) * millicores / 1000) - user - sys)
  printf "cpu  %.0f 0 %.0f %.0f 0 0 0 0 0 0\n", user, sys, st[5] > stat
  while ((getline line < (proc "/stat")) > 0)
    if (line !~ /^cpu/) print line > stat
  close(proc "/stat"); close(stat)
  printf "%.0f %.0f %.0f %.0f %.0f %.0f\n", st[1], st[2], st[3], st[4], st[5], st[6] > state
  close(state)
}'
links() {
  mkdir -p "$out"
  set --
  for entry in "$proc"/*; do
    name=${entry##*/}
    case $name in
    meminfo | cpuinfo | stat) ;;
    *[!0-9]*) set -- "$@" "/proc/$name" ;;
    esac
  done
  [ "$#" -eq 0 ] || ln -sf "$@" "$out/"
}
postgres_pid() {
  for dir in "$proc"/[0-9]*; do
    read -r comm 2>/dev/null <"$dir/comm" || continue
    [ "$comm" = postgres ] && [ -r "$dir/root/sys/fs/cgroup/cpu.stat" ] || continue
    pid=${dir##*/}
    while read -r x x x parent x 2>/dev/null <"$proc/$pid/stat" && [ "$parent" -gt 1 ] 2>/dev/null &&
      [ -r "$proc/$parent/root/sys/fs/cgroup/cpu.stat" ]; do
      pid=$parent
    done
    echo "$pid"
    return
  done
}
pass() {
  [ -n "$pg" ] && [ -r "$proc/$pg/root/sys/fs/cgroup/cpu.stat" ] || pg=$(postgres_pid)
  awk -v proc="$proc" -v out="$out" -v cgroup="${pg:+$proc/$pg/root/sys/fs/cgroup}" \
    -v memory="$DATADOG_PLAN_MEMORY" -v millicores="$DATADOG_PLAN_CPU" "$figures" </dev/null || return
  for name in meminfo cpuinfo stat; do mv -f "$out/.$name" "$out/$name"; done
  mv -f "$out/.state.new" "$out/.state"
}
`

// datadogProcResources are the reader's, equal requests and limits so the
// Pod keeps its QoS class, like the agent's. The ephemeral-storage limit is
// there for the workspace LimitRange and quota, and holds the kubelet's
// rotated logs of a reader that logs every pass.
var datadogProcResources = corev1.ResourceRequirements{
	Requests: corev1.ResourceList{
		corev1.ResourceCPU:              resource.MustParse("20m"),
		corev1.ResourceMemory:           resource.MustParse("32Mi"),
		corev1.ResourceEphemeralStorage: resource.MustParse("16Mi"),
	},
	Limits: corev1.ResourceList{
		corev1.ResourceCPU:              resource.MustParse("20m"),
		corev1.ResourceMemory:           resource.MustParse("32Mi"),
		corev1.ResourceEphemeralStorage: resource.MustParse("64Mi"),
	},
}

// datadogPlan is the plan's RAM and CPU the controller marked pod with, and
// whether both are there and positive. A Pod created before the controller
// marked them has neither, and keeps the agent it had.
func datadogPlan(pod *corev1.Pod) (memory, cpu resource.Quantity, ok bool) {
	memory, errMemory := resource.ParseQuantity(pod.Annotations[appv1alpha1.AnnotationDatadogPlanMemory])
	cpu, errCPU := resource.ParseQuantity(pod.Annotations[appv1alpha1.AnnotationDatadogPlanCPU])
	return memory, cpu, errMemory == nil && errCPU == nil && memory.Sign() > 0 && cpu.Sign() > 0
}

// addDatadogProc adds the reader to pod and points agent at what it writes,
// when pod carries the plan and a PostgreSQL container, and reports whether
// it did.
func addDatadogProc(pod *corev1.Pod, agent *corev1.Container) bool {
	memory, cpu, ok := datadogPlan(pod)
	at := slices.IndexFunc(pod.Spec.Containers, func(c corev1.Container) bool { return c.Name == cnpgPostgresContainer })
	if !ok || at < 0 {
		return false
	}
	pod.Spec.ShareProcessNamespace = new(true)
	pod.Spec.Containers = append(pod.Spec.Containers, corev1.Container{
		Name:    DatadogProcContainer,
		Image:   pod.Spec.Containers[at].Image,
		Command: []string{"/bin/sh", "-c", datadogProcReader},
		Env: []corev1.EnvVar{
			{Name: "DATADOG_PLAN_MEMORY", Value: strconv.FormatInt(memory.Value(), 10)},
			{Name: "DATADOG_PLAN_CPU", Value: strconv.FormatInt(cpu.MilliValue(), 10)},
			{Name: "DATADOG_PROC_DIR", Value: datadogProcPath},
		},
		Resources: *datadogProcResources.DeepCopy(),
		SecurityContext: &corev1.SecurityContext{
			AllowPrivilegeEscalation: new(false),
			Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
			Privileged:               new(false),
			ReadOnlyRootFilesystem:   new(true),
			RunAsNonRoot:             new(true),
			RunAsUser:                new(postgresUID),
			RunAsGroup:               new(postgresUID),
			SeccompProfile:           &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
		},
		VolumeMounts: []corev1.VolumeMount{{Name: datadogProcVolume, MountPath: datadogProcMount}},
	})
	pod.Spec.Volumes = append(pod.Spec.Volumes, corev1.Volume{Name: datadogProcVolume, VolumeSource: corev1.VolumeSource{
		EmptyDir: &corev1.EmptyDirVolumeSource{Medium: corev1.StorageMediumMemory, SizeLimit: new(resource.MustParse("1Mi"))},
	}})
	agent.SecurityContext.RunAsUser = new(datadogAgentUID)
	// gopsutil reads the mount table at $HOST_PROC/1 first, which would be
	// the pause process's; the disk check needs the agent's own, where the
	// data volume is.
	agent.Env = append(agent.Env,
		corev1.EnvVar{Name: "HOST_PROC", Value: datadogProcPath},
		corev1.EnvVar{Name: "HOST_PROC_MOUNTINFO", Value: "/proc/self/mountinfo"},
	)
	agent.VolumeMounts = append(agent.VolumeMounts, corev1.VolumeMount{Name: datadogProcVolume, MountPath: datadogProcMount, ReadOnly: true})
	return true
}
