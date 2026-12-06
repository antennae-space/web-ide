package codemode

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
	"unicode/utf8"
)

const (
	artifactSize = 637405
	artifactHash = "d4c9375f2b1ca4dc95f72c8aa2982a7a9951ac8011490d79c6582df732b4bbd9"
	maxSource    = 4 << 10
	maxInput     = 4 << 10
	maxOutput    = 4 << 10
	heapBytes    = 4 << 20
	memoryPages  = 128
	maxCalls     = 4
	maxJobs      = 256
	wallTime     = 2 * time.Second
)

//go:embed runner.mjs
var runnerScript string

var (
	runSlot = make(chan struct{}, 1)
	errBusy = errors.New("another CodeMode test run is active")
)

type experiment struct {
	node string
	wasm []byte
}

func openExperiment(t testing.TB) experiment {
	t.Helper()
	path := os.Getenv("CODEMODE_QUICKJS_WASM")
	if path == "" {
		t.Skip("set CODEMODE_QUICKJS_WASM to the pinned offline QuickJS artifact")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != artifactSize {
		t.Fatal("expected the pinned QuickJS Wasm file")
	}
	wasm, err := io.ReadAll(io.LimitReader(file, artifactSize+1))
	if err != nil || len(wasm) != artifactSize || fmt.Sprintf("%x", sha256.Sum256(wasm)) != artifactHash {
		t.Fatal("QuickJS Wasm artifact does not match the pinned SHA-256")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	return experiment{node: node, wasm: wasm}
}

func (e experiment) run(ctx context.Context, source, input string, ready chan<- struct{}) (string, error) {
	if len(source) > maxSource || len(input) > maxInput || !utf8.ValidString(source) ||
		!utf8.ValidString(input) || !json.Valid([]byte(input)) {
		return "", errors.New("invalid or oversized CodeMode input")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	select {
	case runSlot <- struct{}{}:
		defer func() { <-runSlot }()
	default:
		return "", errBusy
	}

	ctx, cancel := context.WithTimeout(ctx, wallTime)
	defer cancel()
	request, err := json.Marshal([2]string{source, input})
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, e.node, "--wasm-max-mem-pages="+strconv.Itoa(memoryPages),
		"--input-type=module", "--eval", runnerScript, "--", strconv.Itoa(artifactSize),
		strconv.Itoa(maxOutput), strconv.Itoa(heapBytes), strconv.Itoa(memoryPages),
		strconv.Itoa(maxCalls), strconv.Itoa(maxJobs))
	cmd.Env = []string{}
	cmd.WaitDelay = 100 * time.Millisecond
	cmd.Stdin = io.MultiReader(bytes.NewReader(e.wasm), bytes.NewReader(request))
	output := new(limitedOutput)
	cmd.Stdout = output
	cmd.Stderr = readyNotice{ready}
	err = cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("CodeMode test runner failed: %w", err)
	}
	return decodeResult(output.buffer.Bytes())
}

type limitedOutput struct{ buffer bytes.Buffer }

func (out *limitedOutput) Write(p []byte) (int, error) {
	if len(p) > maxOutput+1-out.buffer.Len() {
		return 0, errors.New("oversized CodeMode runner response")
	}
	return out.buffer.Write(p)
}

type readyNotice struct{ ready chan<- struct{} }

func (notice readyNotice) Write(p []byte) (int, error) {
	if bytes.Equal(p, []byte("R")) {
		select {
		case notice.ready <- struct{}{}:
		default:
		}
	}
	return len(p), nil
}

func decodeResult(response []byte) (string, error) {
	if len(response) > 1 && len(response) <= maxOutput+1 {
		body := response[1:]
		switch response[0] {
		case 'O':
			if utf8.Valid(body) && json.Valid(body) {
				return string(body), nil
			}
		case 'E':
			switch reason := string(body); reason {
			case "mock call denied", "mock call limit", "pending promise", "job limit",
				"guest execution failed", "output limit", "runtime rejected":
				return "", errors.New(reason)
			}
		}
	}
	return "", errors.New("invalid CodeMode runner response")
}
