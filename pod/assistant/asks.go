package assistant

import (
	"path/filepath"
	"regexp"
	"strings"
)

// Commands that ask though their paths stay in the zone: code given on the
// command line (nothing to check), the git commands that send data out or change what git
// runs, the publish commands, and the Docker options that reach the machine itself.

// inlineSpec: the short option letters giving code (or stdin), the long ones, and the short
// options taking the next word as their value.
type inlineSpec struct {
	short, withArg string
	long           []string
	shell          bool // its options may start with + too
}

var shellSpec = inlineSpec{short: "cs", withArg: "oO", long: []string{"--command", "--init-command"}, shell: true}

var inlineSpecs = map[string]inlineSpec{
	"sh": shellSpec, "bash": shellSpec, "zsh": shellSpec, "dash": shellSpec, "ksh": shellSpec, "mksh": shellSpec, "ash": shellSpec, "fish": shellSpec,
	"python":    {short: "c", withArg: "WX"},
	"node":      {short: "epr", long: []string{"--eval", "--print", "--require", "--import", "--loader", "--experimental-loader"}},
	"bun":       {short: "ep", long: []string{"--eval", "--print"}},
	"deno":      {short: "ep", long: []string{"--eval", "--print"}},
	"perl":      {short: "eE"},
	"ruby":      {short: "e", withArg: "rI"},
	"php":       {short: "rBREFa", withArg: "cdz"},
	"lua":       {short: "e", withArg: "l"},
	"Rscript":   {short: "e"},
	"osascript": {short: "e"},
}

var versioned = regexp.MustCompile(`^(python|pypy|perl|ruby|php|lua|luajit|node|nodejs)[0-9.]*$`)

// interpreterOf is the interpreter of a program name or path (`python3.12`, `./venv/bin/python`), else "".
func interpreterOf(prog string) string {
	name := filepath.Base(prog)
	if m := versioned.FindStringSubmatch(name); m != nil {
		name = m[1]
	}
	switch name {
	case "pypy":
		name = "python"
	case "nodejs":
		name = "node"
	case "luajit":
		name = "lua"
	}
	if _, ok := inlineSpecs[name]; ok {
		return name
	}
	return ""
}

// inlineCode tells whether a simple command runs code written on its command line or read
// from its input: `python3 -c`, `node -e`, `bash -c`, `perl -ne`, `php -r`, `python3 -`, an
// interpreter with no script (`… | sh`), `eval`, `deno eval`. A script file is not inline.
func inlineCode(words []string) bool {
	if filepath.Base(words[0]) == "eval" {
		return true
	}
	name := interpreterOf(words[0])
	if name == "" {
		return false
	}
	spec := inlineSpecs[name]
	rest := words[1:]
	fileless := false
	if len(rest) == 1 && (rest[0] == "--version" || rest[0] == "-V" && name == "python" || rest[0] == "-v" && (name == "node" || name == "php")) {
		return false
	}
	for i := 0; i < len(rest); i++ {
		w := rest[i]
		switch {
		case w == "-":
			return true
		case w == "--":
			return !fileless && (i+1 >= len(rest) || rest[i+1] == "-")
		case name == "node" && w == "--test":
			fileless = true // the test files of the folder
		case name == "deno" && (w == "eval" || w == "repl"):
			return true
		case (name == "deno" || name == "bun") && w == "run":
			continue // a script or stdin follows
		case strings.HasPrefix(w, "--"):
			opt, _, _ := strings.Cut(w, "=")
			for _, l := range spec.long {
				if opt == l {
					return true
				}
			}
		case strings.HasPrefix(w, "-") || spec.shell && strings.HasPrefix(w, "+"):
			flags := w[1:]
			for j, f := range flags {
				if name == "python" && f == 'm' {
					module := flags[j+1:]
					if module != "" {
						return publishes(append([]string{module}, rest[i+1:]...))
					}
					return i+1 >= len(rest) || publishes(rest[i+1:])
				}
				if strings.ContainsRune(spec.short, f) {
					return true
				}
				if strings.ContainsRune(spec.withArg, f) {
					if j == len(flags)-1 {
						i++ // its value is the next word
					}
					break
				}
			}
		default:
			return false // the script
		}
	}
	return !fileless // no script: the code comes from the input
}

// gitAsks tells whether a git command sends data out or changes what git runs: push, a remote
// or a config changed, credentials, a command run by git (`-c core.pager=…`, `rebase --exec`,
// `bisect run`, `submodule foreach`).
var gitGlobalValue = setOf("-C", "--git-dir", "--work-tree", "--namespace", "--super-prefix", "--attr-source", "--shallow-file")

func gitAsks(words []string) bool {
	rest := words[1:]
	for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
		opt := rest[0]
		rest = rest[1:]
		switch {
		case strings.HasPrefix(opt, "-c") || strings.HasPrefix(opt, "--exec-path") || strings.HasPrefix(opt, "--config-env"):
			return true
		case gitGlobalValue[opt] && len(rest) > 0:
			rest = rest[1:]
		}
	}
	if len(rest) == 0 {
		return false
	}
	sub, args := rest[0], rest[1:]
	if strings.HasPrefix(sub, "credential") {
		return true
	}
	first := ""
	if len(args) > 0 {
		first = args[0]
	}
	switch sub {
	case "push", "send-email", "daemon", "instaweb", "http-push", "upload-pack", "receive-pack",
		"filter-branch", "filter-repo", "svn", "p4", "cvsexportcommit", "difftool", "mergetool", "archive":
		return sub != "archive" || hasPrefixArg(args, "--remote")
	case "remote":
		for len(args) > 0 && (args[0] == "-v" || args[0] == "--verbose") {
			args = args[1:]
		}
		return len(args) > 0 && args[0] != "show" && args[0] != "get-url"
	case "config":
		if len(args) == 1 && !strings.HasPrefix(first, "-") && strings.Contains(first, ".") {
			return false // git config section.key reads a value
		}
		return !(first == "--get" || first == "--get-all" || first == "--get-regexp" || first == "--list" || first == "-l" || first == "get" || first == "list" ||
			first == "--show-origin" && len(args) > 1 && (args[1] == "--list" || args[1] == "-l" || args[1] == "--get"))
	case "submodule":
		for _, arg := range args {
			if !strings.HasPrefix(arg, "-") {
				return arg == "add" || arg == "set-url" || arg == "foreach"
			}
		}
	case "clone", "fetch", "pull", "ls-remote":
		return hasPrefixArg(args, "--upload-pack", "-u", "--config", "-c", "--exec")
	case "rebase":
		return hasPrefixArg(args, "-x", "--exec")
	case "bisect":
		return first == "run"
	}
	return false
}

func hasPrefixArg(args []string, prefixes ...string) bool {
	for _, a := range args {
		for _, p := range prefixes {
			if strings.HasPrefix(a, p) {
				return true
			}
		}
	}
	return false
}

// Subcommands and targets that publish a package or log in to a registry, by program.
var publishSubs = map[string]*regexp.Regexp{
	"npm":    regexp.MustCompile(`^(publish|unpublish|deprecate|dist-tag|owner|access|login|adduser|add-user|token|team|org|hook|trust)$`),
	"pnpm":   regexp.MustCompile(`^(publish|unpublish|deprecate|dist-tag|owner|access|login|adduser|token)$`),
	"yarn":   regexp.MustCompile(`^(publish|unpublish|login|npm|token|owner|dist-tag|tag|deprecate|access)$`),
	"bun":    regexp.MustCompile(`^(publish)$`),
	"cargo":  regexp.MustCompile(`^(publish|yank|owner|login)$`),
	"gem":    regexp.MustCompile(`^(push|yank|owner|signin)$`),
	"twine":  regexp.MustCompile(`^(upload|register)$`),
	"poetry": regexp.MustCompile(`^(publish|config)$`),
	"flit":   regexp.MustCompile(`^(publish)$`),
	"hatch":  regexp.MustCompile(`^(publish)$`),
	"uv":     regexp.MustCompile(`^(publish)$`),
	"pdm":    regexp.MustCompile(`^(publish)$`),
	"dotnet": regexp.MustCompile(`^(nuget)$`),
	"mvn":    regexp.MustCompile(`^(deploy|release:.*)$`),
	"gradle": regexp.MustCompile(`^(publish.*)$`),
	"docker": regexp.MustCompile(`^(push|login)$`),
	"podman": regexp.MustCompile(`^(push|login)$`),
}

// The programs that run the targets or scripts of the project: a target named for a publish or
// a deploy asks (`make deploy`, `npm run publish:npm`).
var runners = setOf("make", "npm", "pnpm", "yarn", "bun", "just", "task", "composer")

var publishTarget = regexp.MustCompile(`(^|[:_-])(publish|deploy|push|upload)([:_-]|$)`)

// publishes tells whether a command publishes a package, logs in to a registry or runs a
// publish target.
func publishes(words []string) bool {
	cmd := filepath.Base(words[0])
	cmd = strings.TrimSuffix(strings.TrimSuffix(cmd, "w"), ".cmd") // mvnw, gradlew
	if re := publishSubs[cmd]; re != nil {
		for _, w := range words[1:] {
			if !strings.HasPrefix(w, "-") {
				if re.MatchString(w) {
					return true
				}
			}
		}
	}
	if runners[cmd] {
		for _, w := range words[1:] {
			if !strings.HasPrefix(w, "-") && publishTarget.MatchString(w) {
				return true
			}
		}
	}
	return false
}

var containerTools = setOf("docker", "podman", "nerdctl")

// Options of `docker run|create|exec` that give the container the machine: its processes, its
// network, its devices, its capabilities.
var hostNamespaces = setOf("--pid", "--net", "--network", "--ipc", "--uts", "--userns", "--cgroupns")

var privileged = setOf("--privileged", "--cap-add", "--device", "--device-cgroup-rule", "--security-opt", "--volumes-from")

var shortVolume = regexp.MustCompile(`^-[dit]*v(.*)$`)

// dockerAsks tells whether a container command gives the container the machine: privileges, a
// namespace of the host, or a host folder out of the folders dirs mounted (`-v /:/host`).
func dockerAsks(words []string, dir string, dirs []string) bool {
	if !containerTools[filepath.Base(words[0])] {
		return false
	}
	runs := false
	rest := words[1:]
	for i := 0; i < len(rest); i++ {
		w := rest[i]
		if !runs {
			runs = w == "run" || w == "create" || w == "exec"
			continue
		}
		opt, value, hasValue := strings.Cut(w, "=")
		next := func() string {
			if hasValue {
				return value
			}
			if i+1 < len(rest) {
				i++
				return rest[i]
			}
			return ""
		}
		switch {
		case privileged[opt]:
			return true
		case hostNamespaces[opt]:
			if v := next(); v == "host" || strings.HasPrefix(v, "container:") {
				return true
			}
		case opt == "-v" || opt == "--volume":
			if !hostSourceIn(strings.SplitN(next(), ":", 2)[0], dir, dirs) {
				return true
			}
		case opt == "--mount":
			m := next()
			if m == "" {
				return true
			}
			kind, source := "volume", ""
			for _, kv := range strings.Split(m, ",") {
				k, v, _ := strings.Cut(kv, "=")
				v = strings.Trim(v, `'"`)
				switch k {
				case "type":
					kind = v
				case "source", "src":
					source = v
				case "volume-opt", "volume-driver":
					return true
				}
			}
			if kind == "bind" && (source == "" || !bindSourceIn(source, dir, dirs)) {
				return true
			}
		default:
			if m := shortVolume.FindStringSubmatch(w); m != nil {
				v := strings.TrimPrefix(m[1], "=")
				if v == "" {
					v = next()
				}
				if !hostSourceIn(strings.SplitN(v, ":", 2)[0], dir, dirs) {
					return true
				}
			}
		}
	}
	return false
}

// hostSourceIn tells whether the source of a volume is a named volume or a host path in the
// folders dirs.
func hostSourceIn(src, dir string, dirs []string) bool {
	if strings.Contains(src, substMark) {
		return false
	}
	if src == "" || !strings.ContainsAny(src[:1], "/.~$") {
		return true // a named volume (or none: a word of the command run in the container)
	}
	return bindSourceIn(src, dir, dirs)
}

func bindSourceIn(src, dir string, dirs []string) bool {
	if strings.HasPrefix(src, "~") || strings.ContainsAny(src, "$"+substMark) || remoteURL(src) {
		return false
	}
	p := pathOf(dir, src)
	return InZone(p, dirs...) && ResolvedInZone(p, dirs...)
}

// remoteURL tells whether a word is a URL out of this machine: never a path of the zone.
func remoteURL(w string) bool {
	return strings.Contains(w, "://")
}

func asks(words []string, dir string, dirs []string) bool {
	if len(words) == 0 {
		return false
	}
	cmd := filepath.Base(words[0])
	return escapes[cmd] || inlineCode(words) || cmd == "git" && gitAsks(words) ||
		publishes(words) || dockerAsks(words, dir, dirs) || readsSecrets(words, dir)
}
