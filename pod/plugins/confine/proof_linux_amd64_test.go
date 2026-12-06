//go:build confine_proof

package confine

import (
	"bytes"
	"context"
	"debug/elf"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const (
	proofLaunch = "confine-proof-launch"
	proofVerify = "confine-proof-verify"
	proofHold   = "confine-proof-hold"
	proofBinary = "tool/test"
	proofResult = "fixture test passed\n"
)

var proofExcluded = []string{
	"outside/home/credential.txt",
	"outside/shared.git/config",
	"outside/sibling/input.txt",
}

func proofEnv(root string) []string {
	return []string{
		"HOME=" + filepath.Join(root, "home"),
		"TMPDIR=" + filepath.Join(root, "scratch"),
		"XDG_CACHE_HOME=" + filepath.Join(root, "scratch/cache"),
		"PATH=",
		"LANG=C",
		"TZ=UTC",
		"GOMAXPROCS=2",
		"GODEBUG=asyncpreemptoff=1",
	}
}

// Only this test binary understands these stages. The working directory must
// be the repository fixture created by the test.
func init() {
	if len(os.Args) < 2 {
		return
	}
	switch os.Args[1] {
	case proofLaunch, proofVerify:
		if err := proofChild(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
}

func proofChild() error {
	if len(os.Args) > 3 || (len(os.Args) == 3 && os.Args[2] != proofHold) {
		return errors.New("invalid proof arguments")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	root := filepath.Dir(cwd)
	if filepath.Base(cwd) != "repo" || !strings.HasPrefix(filepath.Base(root), "confine-proof-") ||
		!slices.Equal(os.Environ(), proofEnv(root)) {
		return errors.New("invalid proof directory or environment")
	}
	if os.Args[1] == proofLaunch {
		binary := filepath.Join(root, proofBinary)
		args := slices.Clone(os.Args)
		args[0], args[1] = binary, proofVerify
		return launchConfinedProof(root, binary, args)
	}
	return verifyAndRunProof(root, len(os.Args) == 3)
}

func launchConfinedProof(root, binary string, args []string) error {
	if err := proofSupport(runtime.GOOS, runtime.GOARCH, ABI()); err != nil {
		return err
	}
	// This thread alone installs the rules and execs. Every thread in the
	// new image starts confined. The other launcher threads disappear at exec.
	runtime.LockOSThread()
	if err := unix.CloseRange(3, ^uint(0), unix.CLOSE_RANGE_UNSHARE|unix.CLOSE_RANGE_CLOEXEC); err != nil {
		return fmt.Errorf("seal inherited descriptors: %w", err)
	}
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return fmt.Errorf("set no_new_privs: %w", err)
	}
	if err := restrict([]Rule{
		{Path: binary, Access: ReadExec},
		{Path: filepath.Join(root, "repo"), Access: ReadOnly},
		{Path: filepath.Join(root, "home"), Access: ReadOnly},
		{Path: filepath.Join(root, "scratch"), Access: ReadWrite},
	}, false); err != nil {
		return fmt.Errorf("apply proof Landlock rules: %w", err)
	}
	if err := proofFilter(true); err != nil {
		return err
	}
	return syscall.Exec(binary, args, proofEnv(root))
}

func verifyAndRunProof(root string, hold bool) error {
	if err := proofFilter(false); err != nil {
		return err
	}
	for fd := 0; fd < 3; fd++ {
		var stat unix.Stat_t
		if err := unix.Fstat(fd, &stat); err != nil || stat.Mode&unix.S_IFMT != unix.S_IFIFO {
			return fmt.Errorf("proof descriptor %d is not a pipe: %v", fd, err)
		}
	}
	var stat unix.Stat_t
	if err := unix.Fstat(3, &stat); !errors.Is(err, unix.EBADF) {
		return fmt.Errorf("proof inherited unexpected descriptor 3: %v", err)
	}
	for _, path := range proofExcluded {
		if err := verifyProofFileDenied(filepath.Join(root, path), os.O_RDONLY); err != nil {
			return err
		}
	}
	if err := verifyProofFileDenied("input.txt", os.O_WRONLY); err != nil {
		return err
	}
	for _, socket := range []struct{ family, kind int }{
		{unix.AF_UNIX, unix.SOCK_STREAM},
		{unix.AF_INET, unix.SOCK_STREAM},
		{unix.AF_INET, unix.SOCK_DGRAM},
		{unix.AF_INET6, unix.SOCK_STREAM},
		{unix.AF_INET6, unix.SOCK_DGRAM},
		{unix.AF_NETLINK, unix.SOCK_RAW},
	} {
		fd, err := unix.Socket(socket.family, socket.kind, 0)
		if err == nil {
			_ = unix.Close(fd)
		}
		if !errors.Is(err, unix.EPERM) {
			return fmt.Errorf("proof socket family %d type %d: expected EPERM, got %v", socket.family, socket.kind, err)
		}
	}
	if pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0); !errors.Is(err, unix.EPERM) {
		if err == nil {
			_ = unix.Close(pair[0])
			_ = unix.Close(pair[1])
		}
		return fmt.Errorf("proof socket pair: expected EPERM, got %v", err)
	}

	if err := runFixtureTest(root); err != nil {
		return err
	}
	if hold {
		time.Sleep(time.Minute)
	}
	_, err := fmt.Fprint(os.Stdout, proofResult)
	return err
}

func verifyProofFileDenied(path string, flags int) error {
	f, err := os.OpenFile(path, flags, 0)
	if err == nil {
		_ = f.Close()
	}
	if !errors.Is(err, unix.EACCES) {
		return fmt.Errorf("proof file %s: expected EACCES, got %v", path, err)
	}
	return nil
}

func runFixtureTest(root string) error {
	input, err := os.ReadFile("input.txt")
	if err != nil {
		return err
	}
	home, err := os.ReadFile(filepath.Join(root, "home/profile.txt"))
	if err != nil {
		return err
	}
	var a, b int
	if _, err := fmt.Sscan(string(input), &a, &b); err != nil || a+b != 42 || string(home) != "synthetic\n" {
		return errors.New("fixture test failed")
	}
	if err := os.WriteFile(filepath.Join(root, "scratch/cache/result"), []byte(proofResult), 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "scratch/result"), []byte(proofResult), 0o600)
}

func newProofFixture(t *testing.T) string {
	t.Helper()
	root, err := os.MkdirTemp(t.TempDir(), "confine-proof-")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"tool", "repo", "home", "scratch/cache"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range proofExcluded {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("synthetic\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The inputs are writable before confinement. A read-only mode on the
	// fixture would mask a missing Landlock rule during the write check.
	for path, content := range map[string]string{"repo/input.txt": "19 23\n", "home/profile.txt": "synthetic\n"} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	image, err := elf.Open(binary)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	for _, program := range image.Progs {
		if program.Type == elf.PT_INTERP || program.Type == elf.PT_DYNAMIC {
			t.Fatal("proof requires a static test binary (set CGO_ENABLED=0)")
		}
	}
	src, err := os.Open(binary)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.OpenFile(filepath.Join(root, proofBinary), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o500)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(dst, src)
	if err := errors.Join(err, dst.Close()); err != nil {
		t.Fatal(err)
	}
	return root
}

type proofOutput struct{ buffer bytes.Buffer }

func (b *proofOutput) Write(p []byte) (int, error) {
	if b.buffer.Len()+len(p) > 4096 {
		return 0, errors.New("proof output exceeded limit")
	}
	return b.buffer.Write(p)
}

func runProof(root string, abi int, timeout time.Duration, extraArgs ...string) (string, error) {
	if err := proofSupport(runtime.GOOS, runtime.GOARCH, abi); err != nil {
		return "", err
	}
	binary := filepath.Join(root, proofBinary)
	canary, err := os.Open(filepath.Join(root, proofExcluded[0]))
	if err != nil {
		return "", err
	}
	defer canary.Close()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, append([]string{proofLaunch}, extraArgs...)...)
	cmd.Dir = filepath.Join(root, "repo")
	cmd.Env = proofEnv(root)
	cmd.Stdin = strings.NewReader("")
	// Bind a disposable descriptor to fd 3 so the verifier can check that
	// the exec of the confined image dropped it.
	cmd.ExtraFiles = []*os.File{canary}
	cmd.WaitDelay = time.Second
	var stdout, stderr proofOutput
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if err != nil {
		return stdout.buffer.String(), fmt.Errorf("proof child: %w: %s", errors.Join(err, ctx.Err()), stderr.buffer.String())
	}
	return stdout.buffer.String(), nil
}

func TestLinuxConfinementProof(t *testing.T) {
	const timeout = 5 * time.Second
	abi := ABI()
	t.Logf("Landlock ABI %d", abi)
	t.Setenv("CONFINE_PROOF_PARENT_CANARY", "synthetic")
	t.Run("verified", func(t *testing.T) {
		root := newProofFixture(t)
		got, err := runProof(root, abi, timeout)
		if err != nil || got != proofResult {
			t.Fatalf("run verified proof: output %q, error %v", got, err)
		}
		for path, want := range map[string]string{
			"repo/input.txt": "19 23\n", "scratch/result": proofResult, "scratch/cache/result": proofResult,
		} {
			if data, err := os.ReadFile(filepath.Join(root, path)); err != nil || string(data) != want {
				t.Errorf("%s: got %q, %v", path, data, err)
			}
		}
	})
	t.Run("unavailable", func(t *testing.T) {
		root := newProofFixture(t)
		got, err := runProof(root, 0, timeout)
		if got != "" || err == nil || !strings.Contains(err.Error(), "Landlock ABI >= 6") {
			t.Fatalf("expected refusal before launch: output %q, error %v", got, err)
		}
		assertFixtureTestDidNotRun(t, root)
	})
	t.Run("unverified", func(t *testing.T) {
		root := newProofFixture(t)
		if err := os.Remove(filepath.Join(root, proofExcluded[1])); err != nil {
			t.Fatal(err)
		}
		got, err := runProof(root, abi, timeout)
		if got != "" || err == nil || !strings.Contains(err.Error(), "expected EACCES, got") ||
			!strings.Contains(err.Error(), "no such file or directory") {
			t.Fatalf("expected ambiguous denial to block the fixture test: output %q, error %v", got, err)
		}
		assertFixtureTestDidNotRun(t, root)
	})
	var deadlineRoot string
	t.Run("deadline", func(t *testing.T) {
		deadlineRoot = newProofFixture(t)
		got, err := runProof(deadlineRoot, abi, 2*time.Second, proofHold)
		var exit *exec.ExitError
		if got != "" || !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &exit) ||
			exit.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
			t.Fatalf("expected deadline to kill and reap proof: output %q, error %v", got, err)
		}
		if _, err := os.Stat(filepath.Join(deadlineRoot, "scratch/result")); err != nil {
			t.Fatalf("fixture test did not reach the hold: %v", err)
		}
	})
	if _, err := os.Stat(deadlineRoot); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("deadline fixture was not removed: %v", err)
	}
}

func assertFixtureTestDidNotRun(t *testing.T, root string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, "scratch/result")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unexpected fixture test result: %v", err)
	}
}
