package assistant

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Secret folders: the keys, tokens and credentials of the user, in the home folder. Reading
// one asks the user in every mode, by a tool or a command: a hostile file of a repository can
// tell the model to read a key and send it out.

// secretNames are the secret folders and files, relative to the home folder.
var secretNames = []string{
	".ssh", ".web-ide", ".aws", ".config/gh", ".config/hub", ".config/glab-cli", ".config/gcloud", ".azure", ".gnupg", ".netrc", ".git-credentials",
	".config/git/credentials", ".docker/config.json", ".kube", ".npmrc", ".pypirc", ".cargo/credentials", ".cargo/credentials.toml", ".gem/credentials",
	".password-store", ".local/share/keyrings", ".config/rclone", ".terraform.d/credentials.tfrc.json", ".vault-token",
}

// SecretPaths are the absolute paths of the secret folders and files.
func SecretPaths() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	out := make([]string, len(secretNames))
	for i, n := range secretNames {
		out[i] = filepath.Join(home, n)
	}
	return out
}

// Secret tells whether the absolute path p is in a secret folder (or is a secret file).
func Secret(p string) bool {
	if p == "" {
		return false
	}
	resolved := realPath(p)
	if envPath(p) || envPath(resolved) {
		return true
	}
	for _, s := range SecretPaths() {
		if under(s, p) || under(s, resolved) || resolved != p && under(realPath(s), resolved) {
			return true
		}
	}
	return false
}

func envPath(p string) bool { return strings.Contains(p+"/", "/.env/") }

// HoldsSecret tells whether the absolute path p is a folder above a secret one (the home, /):
// a recursive search of it reads the secrets too.
func HoldsSecret(p string) bool {
	if p == "" {
		return false
	}
	for _, s := range SecretPaths() {
		if inside(p, s) || globPrefix(p, s) {
			return true
		}
	}
	return false
}

// homePath is the word w with the home written out (`~`, `$HOME`, `${HOME}`), and dir with
// "/~" (a folder that depends on the home or a variable) taken as the home; "" when w still
// depends on a variable.
func homePath(dir, w string) string {
	home, _ := os.UserHomeDir()
	switch {
	case w == "~" || strings.HasPrefix(w, "~/"):
		w = home + w[1:]
	case w == "$HOME" || strings.HasPrefix(w, "$HOME/"):
		w = home + w[len("$HOME"):]
	case w == "${HOME}" || strings.HasPrefix(w, "${HOME}/"):
		w = home + w[len("${HOME}"):]
	}
	if strings.Contains(w, "$") || strings.HasPrefix(w, "~") {
		return ""
	}
	if dir == "/~" || strings.HasPrefix(dir, "/~/") {
		dir = home + dir[2:]
	}
	return resolvePath(dir, w)
}

// SecretArgument recognizes home notation in a path as well as the literal path the tool uses.
func SecretArgument(dir, word string) bool {
	if word == "" {
		return false
	}
	return Secret(AbsPath(dir, word)) || secretPattern(homePath(dir, strings.TrimSpace(word)))
}

func secretPattern(p string) bool {
	if Secret(p) {
		return true
	}
	if !strings.ContainsAny(p, "*?[") {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if shellMatch(part, ".env") {
			return true
		}
	}
	for _, s := range SecretPaths() {
		if globPrefix(s, p) || globPrefix(p, s) {
			return true
		}
	}
	return false
}

func shellMatch(pattern, name string) bool {
	match, _ := filepath.Match(pattern, name)
	return match && (!strings.HasPrefix(name, ".") || strings.HasPrefix(pattern, "."))
}

// globPrefix compares path components until the shorter path ends.
func globPrefix(pattern, path string) bool {
	if !strings.ContainsAny(pattern+path, "*?[") {
		return false
	}
	patterns := strings.Split(pattern, "/")
	parts := strings.Split(path, "/")
	for i := 0; i < min(len(patterns), len(parts)); i++ {
		if !shellMatch(patterns[i], parts[i]) && !shellMatch(parts[i], patterns[i]) {
			return false
		}
	}
	return true
}

// pieces splits a word where a path may start: `--key=~/.ssh/id`, `-v ~/.ssh:/root/.ssh`,
// `<~/.netrc`, a quoted text with paths in it.
var pieces = regexp.MustCompile(`[\s=:,<>@]+`)

// secretWords tells whether one word of a simple command names a secret folder, as written or
// through a glob; dir is the folder it runs in.
func secretWords(words []string, dir string) bool {
	for _, w := range words {
		if assignment.MatchString(w) && strings.Contains(w, substMark) || remoteURL(w) || secretPattern(homePath(dir, w)) {
			return true
		}
		for _, c := range pieces.Split(w, -1) {
			if c != "" && secretPattern(homePath(dir, strings.Trim(c, `'"`))) {
				return true
			}
		}
	}
	return false
}

// Programs that read every file under a folder: given the home or /, they read the secrets.
var recursiveReaders = setOf("rg", "ag", "ack", "find", "fd", "fdfind")

var grepRecursive = regexp.MustCompile(`^(-[a-zA-Z]*[rR][a-zA-Z]*|--recursive|--dereference-recursive|--directories=recurse)$`)

// readsSecrets tells whether a simple command (wrappers removed) searches a folder above a
// secret one: `grep -r token ~`, `rg key /`, `find ~ -name id_rsa` (with no path, its folder).
func readsSecrets(words []string, dir string) bool {
	if len(words) == 0 {
		return false
	}
	cmd := filepath.Base(words[0])
	recursive := recursiveReaders[cmd]
	if cmd == "grep" || cmd == "egrep" || cmd == "fgrep" {
		for i, w := range words[1:] {
			if grepRecursive.MatchString(w) || w == "--directories" && i+2 < len(words) && words[i+2] == "recurse" {
				recursive = true
			}
		}
	}
	if !recursive {
		return false
	}
	for _, w := range words[1:] {
		if strings.HasPrefix(w, "-") {
			continue
		}
		if HoldsSecret(homePath(dir, w)) {
			return true
		}
	}
	return HoldsSecret(homePath(dir, "."))
}
