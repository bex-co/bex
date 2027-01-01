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

import "strings"

// Render's build log opens with its clone (w6/m771): `==> Cloning from <url>`
// as the fetch starts, then `==> Checking out commit <sha> in branch <branch>`
// once the commit is checked out, both in BuildShell (ivanseibel/tretta's
// capture of Render's log API). A service whose repository Render's GitHub
// access no longer reaches first reads LostRepoAccess, plain until a capture
// shows its codes (w32/085). The build pod's clone step writes these lines,
// and the deploy log writes them for a static site's direct publish, whose
// output no build log carries; both take the words from here, and so do
// both refusals of a root directory that does not exist.

// LostRepoAccess is Render's notice before `==> Cloning from` when it clones
// a repository its GitHub access no longer reaches anonymously
// (Jlore-Studios/JackiOh#236, CaviraOSS/LongMemory#142).
const LostRepoAccess = "It looks like we don't have access to your repo, but we'll try to clone it anyway."

// CloningFrom is the first clone line's text for url (CloneURL).
func CloningFrom(url string) string { return "Cloning from " + url }

// CheckingOutCommit is the second clone line's text: the full commit the
// clone checked out, and the branch the service deploys.
func CheckingOutCommit(commit, branch string) string {
	return "Checking out commit " + commit + " in branch " + branch
}

// MissingRootDirectory is Render's line for a root directory the checkout
// does not hold, right after `==> Checking out commit` (w6/219), naming dir as
// configured. It is plain until a capture shows its codes (w32/085). Native
// builds and static sites then read RootDirectoryCdFailure
// (officechbusinessservices-creator/CompliCore#10, nickmora38-blip/My-CRM#16);
// a Docker build's next line is not observed (archdex-art/CodeGraph#30).
func MissingRootDirectory(dir string) string {
	return missingRootDirectoryHead + dir + missingRootDirectoryEnd
}

const (
	missingRootDirectoryHead = `Root directory "`
	missingRootDirectoryEnd  = `" does not exist. Verify the Root Directory configured in your service settings.`
)

// IsMissingRootDirectory reports a MissingRootDirectory line, its marker
// dropped.
func IsMissingRootDirectory(line string) bool {
	line = strings.TrimSpace(line)
	return strings.HasPrefix(line, missingRootDirectoryHead) && strings.HasSuffix(line, missingRootDirectoryEnd)
}

// Render's line for a static site's publish directory that does not exist,
// naming the directory as configured: `==> Publish directory <dir> does not
// exist!`, after its build command (w8/291) or with none (w8/395,
// EthanM32122/cloaket#1). The publish Job's steps and a native build's check
// print it around the directory.
const (
	MissingPublishDirectoryHead = "Publish directory "
	MissingPublishDirectoryEnd  = " does not exist!"
)

// IsMissingPublishDirectory reports a missing publish directory's line, its
// marker dropped.
func IsMissingPublishDirectory(line string) bool {
	line = strings.TrimSpace(line)
	return strings.HasPrefix(line, MissingPublishDirectoryHead) && strings.HasSuffix(line, MissingPublishDirectoryEnd)
}

// RootDirectoryCdFailure is the line Render's native builder writes after
// MissingRootDirectory, when its `cd` into dir under the checkout fails: its
// own shell error, with no `==>` marker.
func RootDirectoryCdFailure(dir string) string {
	return "builder.sh: line 51: cd: /opt/render/project/src/" + dir + ": No such file or directory"
}

// CloneURL is the address `==> Cloning from` names for repo: its https form,
// with no credentials and no `.git` or trailing slash, the case kept
// (`https://github.com/ivanseibel/tretta`). An SSH or scp-style address
// (`git@github.com:owner/repo.git`) names the https one bex fetches it as, on
// the same host and without the SSH port. Any other scheme keeps its own, and
// no form keeps a credential.
func CloneURL(repo string) string {
	s := strings.TrimSpace(repo)
	scheme, rest, hasScheme := strings.Cut(s, "://")
	if !hasScheme {
		scheme, rest = "", s
	}
	authority, path, _ := strings.Cut(rest, "/")
	if at := strings.LastIndex(authority, "@"); at >= 0 {
		authority = authority[at+1:]
	}
	switch strings.ToLower(scheme) {
	case "https", "http":
	case "ssh", "git":
		authority = stripPort(authority)
	case "":
		host, first, scp := cutSCP(authority)
		if !scp {
			return trimRepo(authority + "/" + path)
		}
		authority = host
		switch {
		case first == "":
		case path == "":
			path = first
		default:
			path = first + "/" + path
		}
	default:
		return trimRepo(scheme + "://" + authority + "/" + path)
	}
	return "https://" + trimRepo(authority+"/"+path)
}

func trimRepo(s string) string {
	return strings.TrimSuffix(strings.TrimRight(s, "/"), ".git")
}

// stripPort drops an authority's port. A bracketed IPv6 literal keeps its
// brackets whole: the colons inside it are the address, not a port, so
// cutting at the first colon would name a host of "[2001".
func stripPort(authority string) string {
	if strings.HasPrefix(authority, "[") {
		if end := strings.Index(authority, "]"); end >= 0 {
			return authority[:end+1]
		}
		return authority
	}
	host, _, _ := strings.Cut(authority, ":")
	return host
}

// cutSCP splits an scp-style authority at the colon between the host and the
// first path segment. A bracketed IPv6 host carries its own colons, so its
// split is the colon after the closing bracket.
func cutSCP(authority string) (host, first string, ok bool) {
	if strings.HasPrefix(authority, "[") {
		end := strings.Index(authority, "]:")
		if end < 0 {
			return "", "", false
		}
		return authority[:end+1], authority[end+2:], true
	}
	return strings.Cut(authority, ":")
}
