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

// Command bex-exec runs one command in an ordinary sandbox as the exec
// wrapper's shell does (homeExecScript in internal/sandbox/exec.go), in one
// process plus the command (w22/m790, ADR104 D7). The shell starts about
// fourteen processes for one command, and under gVisor each costs the
// sandbox's CPU; this does the same work in-process.
//
// The execd-installer init container copies it into /opt/opensandbox of
// every sandbox pod (deploy/opensandbox), and the wrapper execs it when it
// is there:
//
//	bex-exec <contract> <fallback script> <the fallback's arguments...>
//
// The fallback script is the shell wrapper itself. A helper that does not
// know <contract>, or cannot start the command, hands back to it with
// `/bin/sh -c <fallback script> bex-exec <arguments...>` before the command
// starts, so a pod keeps working whatever helper it was created with. Every
// later contract keeps these first two arguments. Under v1 the arguments are
// the wrapper's: the registry path or empty, the shell's recording script
// (unused here), the log target, the starting-directory record and the
// command. v2 (w22/m1208) takes the same arguments, and the command's line
// in the registry's exit log also names the signal that ended it, 0 when
// none did, so bex-api can tell `kill -TERM` from `exit 143`: a sandbox run
// session reports a signal death as Render does, exit code -1 and the
// signal's name. bex-api asks for v2 for sessions alone, so a pod whose
// helper predates it runs every other command through the helper still.
//
// The copy contracts run no command: each is one step of a copy into the
// sandbox, or the copy out of it (upload.go, directory.go).
//
// It imports the standard library only, so the static binary stays small.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// contracts are the argument layouts this helper knows, separated by
// spaces. A variable so a test can build a helper of other contracts.
var contracts = "v1 v2 " + copyContracts

// signalContract is the contract whose exit log names the ending signal.
const signalContract = "v2"

const (
	// logLinePiece is the longest piece of a line the log copy writes at
	// once (internal/sandbox logLinePiece): with the marker and the newline
	// it stays under PIPE_BUF, so each piece is one atomic pipe write.
	logLinePiece = 4000
	// exitLogLimit is the exit log's size at which it moves to exits.1.
	exitLogLimit = 1 << 20
	// defaultPath is dash's search path when PATH is unset.
	defaultPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
)

func main() {
	args := os.Args[1:]
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: bex-exec <contract> <fallback script> <arguments...>")
		os.Exit(2)
	}
	if slices.Contains(strings.Fields(contracts), args[0]) {
		switch args[0] {
		case "v1", signalContract:
			if len(args) == 7 {
				os.Exit(run(args[1:], args[0] == signalContract))
			}
		default:
			if code, ok := copyStep(args[0], args[2:]); ok {
				os.Exit(code)
			}
		}
	}
	fallBack(args[1], args[2:])
}

// fallBack hands the command to the shell wrapper. It never returns.
func fallBack(script string, args []string) {
	argv := append([]string{"/bin/sh", "-c", script, "bex-exec"}, args...)
	err := syscall.Exec("/bin/sh", argv, os.Environ())
	fmt.Fprintf(os.Stderr, "bex-exec: %v\n", err)
	os.Exit(127)
}

// run is the v1 contract, given the fallback script and its arguments, or
// the v2 one when logSignal is set. It returns the command's exit code, or
// 128+n for a signal, as the shell reports it.
func run(args []string, logSignal bool) int {
	reg, logTarget, record, command := args[1], args[3], args[4], args[5]
	handBack := func() { fallBack(args[0], args[1:]) }
	env := enterStartDir(record)
	shell, argv0 := pickShell(env)
	argv := []string{argv0, "-c", command}
	if reg == "" {
		return execCommand(shell, argv, env)
	}
	dir, id := splitRegistry(reg)
	if os.MkdirAll(dir, 0o777) != nil {
		return execCommand(shell, argv, env)
	}
	// A client that left must cost only its stream: with SIGPIPE handled,
	// a write to it returns EPIPE instead of ending this process. A handled
	// signal is reset in the command when it execs; an ignored one is not.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)

	// With a log to copy to, the command's stdout and stderr are pipes this
	// process reads; without one they are the exec stream itself.
	files := []*os.File{os.Stdin, os.Stdout, os.Stderr}
	var readers []*os.File
	logFile, err := os.OpenFile(logTarget, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o666)
	if err == nil {
		for i := 1; i <= 2; i++ {
			r, w, err := os.Pipe()
			if err != nil {
				handBack()
			}
			readers, files[i] = append(readers, r), w
		}
	}
	// The child owns the command's PID and session from the start. Wait
	// for an explicit release on fd 3, then close it and replace the child
	// in place. EOF before release (including loss of the helper) cancels
	// the launch. Pass the command as data so the chosen shell alone reads it.
	wait, release, err := os.Pipe()
	if err != nil {
		handBack()
	}
	const launch = `read -r _ <&3 || exit 127
exec 3<&-
exec "$@"`
	// The last argument to -c sets $0 to the original shell name.
	child := []string{"sh", "-c", launch, "bex-exec", shell, "-c", command, argv0}
	proc, err := os.StartProcess("/bin/sh", child, &os.ProcAttr{
		Env:   env,
		Files: append(files, wait),
		Sys:   &syscall.SysProcAttr{Setsid: true},
	})
	_ = wait.Close()
	if readers != nil {
		// The command holds the write ends now: each copy ends once the
		// command, and every process it left holding its stream, closed it.
		_ = files[1].Close()
		_ = files[2].Close()
	}
	if err != nil {
		_ = release.Close()
		handBack()
	}
	if err := writeRun(reg, proc.Pid); err != nil {
		// The shell fallback records itself directly. Reap the waiting
		// child first so only one path can run the command.
		_ = release.Close()
		_, _ = proc.Wait()
		handBack()
	}
	_, _ = release.WriteString("\n")
	_ = release.Close()

	var copies sync.WaitGroup
	streams := []*os.File{os.Stdout, os.Stderr}
	for i, r := range readers {
		copies.Go(func() { copyStream(r, streams[i], &lineLog{w: logFile, mark: "oe"[i]}) })
	}
	code, signaled := 127, 0
	if state, err := proc.Wait(); err == nil {
		code, signaled = exitStatus(state)
	}
	// The command's end, `<id> <exit code> <unix seconds>` and under v2 the
	// number of the signal that ended it (0 for none).
	entry := fmt.Sprintf("%s %d %d", id, code, time.Now().Unix())
	if logSignal {
		entry += " " + strconv.Itoa(signaled)
	}
	logExit(dir, entry)
	_ = os.Remove(reg + ".run")
	copies.Wait()
	return code
}

// logExit appends one line to the registry's exit log, which moves to
// exits.1 at 1 MiB, as the shell's commandEnd does.
func logExit(dir, entry string) {
	exits := filepath.Join(dir, "exits")
	f, err := os.OpenFile(exits, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o666)
	if err != nil {
		return
	}
	_, _ = io.WriteString(f, entry+"\n")
	info, err := f.Stat()
	_ = f.Close()
	if err == nil && info.Size() >= exitLogLimit {
		_ = os.Rename(exits, exits+".1")
	}
}

// exitStatus is the command's exit status as a shell reports it, and the
// number of the signal that ended it, 0 when none did.
func exitStatus(state *os.ProcessState) (code, signal int) {
	if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal()), int(ws.Signal())
	}
	return state.ExitCode(), 0
}

// execCommand replaces this process with the command, as the shell's
// `exec "$shell" -c "$5"` does. It returns only when that fails.
func execCommand(shell string, argv, env []string) int {
	err := syscall.Exec(shell, argv, env)
	fmt.Fprintf(os.Stderr, "bex-exec: %s: %v\n", argv[0], err)
	if errors.Is(err, syscall.ENOENT) {
		return 127
	}
	return 126
}

// splitRegistry is the shell's ${reg%/*} and ${reg##*/}.
func splitRegistry(reg string) (dir, id string) {
	i := strings.LastIndexByte(reg, '/')
	if i < 0 {
		return reg, reg
	}
	return reg[:i], reg[i+1:]
}

// writeRun replaces the registry entry whole, so a probe reads either line
// and never a half-written one.
func writeRun(reg string, pid int) error {
	self := os.Getpid()
	line := fmt.Sprintf("%d %s %d %s\n", pid, startTime(pid), self, startTime(self))
	tmp := reg + ".run.new"
	if err := os.WriteFile(tmp, []byte(line), 0o666); err != nil {
		return err
	}
	if err := os.Rename(tmp, reg+".run"); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// startTime is field 22 of /proc/<pid>/stat, the process's start time in
// clock ticks since boot, or empty.
func startTime(pid int) string {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return ""
	}
	i := bytes.LastIndex(b, []byte(") "))
	if i < 0 {
		return ""
	}
	fields := strings.Fields(string(b[i+2:]))
	if len(fields) < 20 {
		return ""
	}
	return fields[19]
}

// enterStartDir changes to the sandbox's starting directory as the
// wrapper's start_dir and cd do (internal/sandboxdir.Resolve): the record's
// directory, else $HOME, else /. It returns the command's environment, with
// PWD and OLDPWD as the shell's cd exports them.
func enterStartDir(record string) []string {
	old, _ := os.Getwd()
	start := startDir(record)
	if start == "" {
		start = "/"
	}
	pwd := logicalPath(old, start)
	if os.Chdir(pwd) != nil {
		pwd = "/"
		_ = os.Chdir(pwd)
	}
	environ := os.Environ()
	env := make([]string, 0, len(environ)+2)
	for _, kv := range environ {
		if !strings.HasPrefix(kv, "PWD=") && !strings.HasPrefix(kv, "OLDPWD=") {
			env = append(env, kv)
		}
	}
	if old != "" {
		env = append(env, "OLDPWD="+old)
	}
	return append(env, "PWD="+pwd)
}

// startDir is the scripts' start_dir (internal/sandboxdir.Resolve): the
// record's directory, /root when it names none, $HOME with no record, or ""
// when there is no such directory.
func startDir(record string) string {
	start := os.Getenv("HOME")
	if info, err := os.Stat(record); err == nil && info.Mode().IsRegular() {
		start = "/root"
		if line := firstLine(record); strings.HasPrefix(line, "/") && isDir(line) {
			start = line
		}
	}
	if !isDir(start) {
		return ""
	}
	return start
}

// logicalPath is the directory the shell's `cd -L` enters: dir resolved
// lexically against the current one.
func logicalPath(cwd, dir string) string {
	if !filepath.IsAbs(dir) && cwd != "" {
		dir = filepath.Join(cwd, dir)
	}
	return filepath.Clean(dir)
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// firstLine is the record's first line, as `IFS= read -r` reads it.
func firstLine(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	b := make([]byte, 4096)
	n, _ := io.ReadFull(f, b)
	line, _, _ := bytes.Cut(b[:n], []byte{'\n'})
	return string(line)
}

// pickShell is the wrapper's pickShell: bash from the search path, run as
// `bash`, else /bin/sh.
func pickShell(env []string) (path, argv0 string) {
	search := defaultPath
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			search = v
		}
	}
	for _, dir := range strings.Split(search, ":") {
		if dir == "" {
			dir = "."
		}
		p := filepath.Join(dir, "bash")
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return p, "bash"
		}
	}
	return "/bin/sh", "/bin/sh"
}

// copyStream passes a command's stream on as it is read, and copies it to
// the log as marked lines. A stream that fails (its client left) is dropped
// and the log copy goes on until the command's output closes.
func copyStream(src io.Reader, stream io.Writer, log *lineLog) {
	buf := make([]byte, 32<<10)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			if stream != nil {
				if _, werr := stream.Write(buf[:n]); werr != nil {
					stream = nil
				}
			}
			log.write(buf[:n])
		}
		if err != nil {
			log.flush()
			return
		}
	}
}

// lineLog writes one stream's lines to the sandbox's log as the shell's awk
// copier does: ASCII RS (0x1E), the stream's mark (o or e), then the line,
// cut into pieces of at most logLinePiece bytes, each piece one write with
// its newline. An unterminated last line is written as a line.
type lineLog struct {
	w       io.Writer
	mark    byte
	piece   []byte
	emitted bool // a piece of the current line was written
	failed  bool
}

func (l *lineLog) write(p []byte) {
	for len(p) > 0 {
		line, rest, ended := bytes.Cut(p, []byte{'\n'})
		for len(line) > 0 {
			n := min(logLinePiece-len(l.piece), len(line))
			l.piece = append(l.piece, line[:n]...)
			line = line[n:]
			if len(l.piece) == logLinePiece {
				l.emit()
			}
		}
		if !ended {
			return
		}
		if len(l.piece) > 0 || !l.emitted {
			l.emit()
		}
		l.emitted = false
		p = rest
	}
}

func (l *lineLog) flush() {
	if len(l.piece) > 0 {
		l.emit()
	}
}

func (l *lineLog) emit() {
	if !l.failed {
		out := make([]byte, 0, len(l.piece)+3)
		out = append(out, 0x1e, l.mark)
		out = append(out, l.piece...)
		out = append(out, '\n')
		if _, err := l.w.Write(out); err != nil {
			l.failed = true
		}
	}
	l.piece = l.piece[:0]
	l.emitted = true
}
