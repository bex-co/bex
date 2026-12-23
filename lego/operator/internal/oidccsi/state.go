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

package oidccsi

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// What a volume's stamp records about bex-api's last answer.
const (
	answerTokens   = "tokens"
	answerWithheld = "withheld"
)

// volume is one volume's directory under the state dir:
//
//	data/  the token files, bind-mounted into the pod; nothing else lands here
//	tmp/   where new files are written before a rename moves them into data/
//	state  the stamp: its mtime is the last answer, its content which answer
//
// data/ existing means the volume is published; a restarted driver needs
// nothing more.
type volume struct {
	dir string
}

func (d *Driver) volume(id string) volume {
	return volume{dir: filepath.Join(d.cfg.StateDir, id)}
}

func (v volume) data() string  { return filepath.Join(v.dir, "data") }
func (v volume) tmp() string   { return filepath.Join(v.dir, "tmp") }
func (v volume) stamp() string { return filepath.Join(v.dir, "state") }

// build lays out a new volume. data/ appears in one rename, whole, so a
// crash before it leaves a volume the next publish builds again from scratch.
func (d *Driver) build(vol volume, ans answer) error {
	// Leftovers of an earlier attempt cut short.
	if err := os.RemoveAll(vol.dir); err != nil {
		return err
	}
	staged := filepath.Join(vol.tmp(), "data")
	for _, dir := range []string{vol.dir, vol.tmp(), staged} {
		if err := mkdir(dir); err != nil {
			return err
		}
	}
	for name, content := range ans.files {
		if err := writeFile(filepath.Join(staged, name), content); err != nil {
			return err
		}
	}
	if err := os.Rename(staged, vol.data()); err != nil {
		return err
	}
	return d.writeStamp(vol, ans.kind())
}

// refresh swaps in a newer answer. Each file moves into data/ in one rename,
// so the pod reads either the old file or the new one, never a partial one.
func (d *Driver) refresh(vol volume, ans answer) error {
	if ans.withheld {
		return d.writeStamp(vol, answerWithheld)
	}
	if err := resetTmp(vol); err != nil {
		return err
	}
	for name, content := range ans.files {
		tmp := filepath.Join(vol.tmp(), name)
		if err := writeFile(tmp, content); err != nil {
			return err
		}
		if err := os.Rename(tmp, filepath.Join(vol.data(), name)); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(vol.data())
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if _, ok := ans.files[entry.Name()]; !ok {
			if err := os.RemoveAll(filepath.Join(vol.data(), entry.Name())); err != nil {
				return err
			}
		}
	}
	return d.writeStamp(vol, answerTokens)
}

// writeStamp records an answer now. Its mtime is set from the driver's clock
// so the cadence and the age gauge read one clock.
func (d *Driver) writeStamp(vol volume, kind string) error {
	if err := mkdir(vol.tmp()); err != nil {
		return err
	}
	tmp := filepath.Join(vol.tmp(), filepath.Base(vol.stamp()))
	if err := writeFile(tmp, []byte(kind+"\n")); err != nil {
		return err
	}
	now := d.cfg.Now()
	if err := os.Chtimes(tmp, now, now); err != nil {
		return err
	}
	return os.Rename(tmp, vol.stamp())
}

// readStamp returns the volume's last answer and when it came.
func readStamp(vol volume) (kind string, at time.Time, err error) {
	f, err := os.Open(vol.stamp())
	if err != nil {
		return "", time.Time{}, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return "", time.Time{}, err
	}
	raw, err := io.ReadAll(io.LimitReader(f, 64))
	if err != nil {
		return "", time.Time{}, err
	}
	switch kind = strings.TrimSpace(string(raw)); kind {
	case answerTokens, answerWithheld:
		return kind, info.ModTime(), nil
	}
	return "", time.Time{}, fmt.Errorf("the stamp records an unknown answer %q", kind)
}

// resetTmp empties tmp/ of whatever a crash left there.
func resetTmp(vol volume) error {
	if err := os.RemoveAll(vol.tmp()); err != nil {
		return err
	}
	return mkdir(vol.tmp())
}

// mkdir and writeFile set modes explicitly: a stricter umask must not hide
// the files from a container running as another user.
func mkdir(dir string) error {
	if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return os.Chmod(dir, 0o755)
}

func writeFile(path string, content []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Chmod(0o644); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
