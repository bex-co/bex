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

package renderlog

import "testing"

// w6/219: a root directory the checkout does not hold reads as Render's logs
// show it (officechbusinessservices-creator/CompliCore#10, 2026-02-28). Its
// line and a missing publish directory's are told apart from each other and
// from the builder's own line, which the log writes with no `==>` marker
// (w41/032).
func TestMissingRootDirectoryReadsAsRendersLog(t *testing.T) {
	const (
		line = `Root directory "backend" does not exist. Verify the Root Directory configured in your service settings.`
		cd   = "builder.sh: line 51: cd: /opt/render/project/src/backend: No such file or directory"
	)
	if got := MissingRootDirectory("backend"); got != line {
		t.Errorf("MissingRootDirectory = %q, want %q", got, line)
	}
	if got := RootDirectoryCdFailure("backend"); got != cd {
		t.Errorf("RootDirectoryCdFailure = %q, want %q", got, cd)
	}
	for _, s := range []string{line, " " + line + "\n", MissingRootDirectory(`apps/we"b`)} {
		if !IsMissingRootDirectory(s) {
			t.Errorf("IsMissingRootDirectory(%q) = false", s)
		}
	}
	for _, s := range []string{"==> " + line, cd, "Publish directory dist does not exist!", `the root directory "backend" does not exist`} {
		if IsMissingRootDirectory(s) {
			t.Errorf("IsMissingRootDirectory(%q) = true", s)
		}
	}
	for s, want := range map[string]bool{
		"Publish directory dist does not exist!":            true,
		" Publish directory apps/web/out does not exist!\n": true,
		"==> Publish directory dist does not exist!":        false,
		line: false, cd: false,
		"Publish directory dist could not be staged": false,
	} {
		if got := IsMissingPublishDirectory(s); got != want {
			t.Errorf("IsMissingPublishDirectory(%q) = %v, want %v", s, got, want)
		}
	}
}

// w6/m771: `==> Cloning from` names the repository as Render's logs do, the
// https address with no credentials and no `.git`, whatever form the service
// saved it in.
func TestCloneURLNamesTheHTTPSAddress(t *testing.T) {
	for repo, want := range map[string]string{
		"https://github.com/ivanseibel/tretta":           "https://github.com/ivanseibel/tretta",
		"https://github.com/Owner/Repo.git":              "https://github.com/Owner/Repo",
		"https://github.com/Owner/Repo/":                 "https://github.com/Owner/Repo",
		" https://github.com/Owner/Repo.git/ ":           "https://github.com/Owner/Repo",
		"https://x-access-token:token@github.com/o/r":    "https://github.com/o/r",
		"https://user@gitlab.com/group/sub/project.git":  "https://gitlab.com/group/sub/project",
		"https://git.example.com:8443/o/r.git":           "https://git.example.com:8443/o/r",
		"http://github.com/o/r":                          "https://github.com/o/r",
		"git@github.com:Owner/Repo.git":                  "https://github.com/Owner/Repo",
		"git@github.com:Repo.git":                        "https://github.com/Repo",
		"ssh://git@github.com/Owner/Repo.git":            "https://github.com/Owner/Repo",
		"ssh://git@github.com:22/Owner/Repo.git":         "https://github.com/Owner/Repo",
		"https://github.com/Anaxagorius/S.I.R.E.":        "https://github.com/Anaxagorius/S.I.R.E.",
		"file:///tmp/fixture/parent":                     "file:///tmp/fixture/parent",
		"/srv/git/repo.git":                              "/srv/git/repo",
		"user:token@git.example.com/o/r":                 "git.example.com/o/r",
		"ftp://user:token@git.example.com/o/r.git":       "ftp://git.example.com/o/r",
		"ssh://deploy@git.example.com:2222/team/app.git": "https://git.example.com/team/app",
		"git@git.example.com:team/nested/app.git":        "https://git.example.com/team/nested/app",
		"https://github.com/o/r@v1":                      "https://github.com/o/r@v1",
		"git://github.com/o/r.git":                       "https://github.com/o/r",
		"ssh://git@[2001:db8::1]/team/app.git":          "https://[2001:db8::1]/team/app",
		"ssh://git@[2001:db8::1]:2222/team/app.git":     "https://[2001:db8::1]/team/app",
		"git://[2001:db8::1]/team/app.git":              "https://[2001:db8::1]/team/app",
		"git@[2001:db8::1]:team/app.git":                "https://[2001:db8::1]/team/app",
		"git@git.example.com:/team/app.git":             "https://git.example.com/team/app",
	} {
		if got := CloneURL(repo); got != want {
			t.Errorf("CloneURL(%q) = %q, want %q", repo, got, want)
		}
	}
}
