package codemode

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestInputLimits(t *testing.T) {
	for _, test := range []struct{ name, source, input string }{
		{"source bytes", strings.Repeat("é", maxSource/2+1), "null"},
		{"JSON bytes", "return input", `"` + strings.Repeat("x", maxInput-1) + `"`},
		{"invalid JSON", "return input", `{"value":}`},
		{"invalid UTF-8", "return '\xff'", "null"},
	} {
		t.Run(test.name, func(t *testing.T) {
			// An empty runner proves validation happens before launching Node.
			if result, err := (experiment{}).run(t.Context(), test.source, test.input, nil); result != "" ||
				err == nil || err.Error() != "invalid or oversized CodeMode input" {
				t.Fatalf("result %q, error %v", result, err)
			}
		})
	}
}

func TestRunnerResponse(t *testing.T) {
	var output limitedOutput
	if n, err := output.Write(make([]byte, maxOutput+1)); n != maxOutput+1 || err != nil {
		t.Fatalf("writing at the output limit: %d bytes, error %v", n, err)
	}
	if n, err := output.Write([]byte("x")); n != 0 || err == nil {
		t.Fatalf("writing past the output limit: %d bytes, error %v", n, err)
	}
	for _, value := range []string{"", "O", "O{", "Onull null", "O\"\xff\"", "Eunknown", "Pnull"} {
		if result, err := decodeResult([]byte(value)); result != "" || err == nil {
			t.Fatalf("accepted response %q: result %q, error %v", value, result, err)
		}
	}
}

const mockProgram = `
const blue = await call('lookup', input.key)
const red = await call('lookup', 'red')
return {sum: blue.value + red.value, label: input.label}
`

func TestQuickJSFixtures(t *testing.T) {
	experiment := openExperiment(t)
	for _, test := range []struct{ name, source, input, want, reason string }{
		{"async mock and JSON", mockProgram, `{"key":"blue","label":"é🐝\u0000"}`, `{"sum":10,"label":"é🐝\u0000"}`, ""},
		{"fresh state first run", `globalThis.marker = true; return globalThis.marker`, "null", "true", ""},
		{"fresh state next run", `return typeof globalThis.marker`, "null", `"undefined"`, ""},
		{"source at limit", `return 0` + strings.Repeat(" ", maxSource-len(`return 0`)), "null", `0`, ""},
		{"JSON at limit", `return input.length`, `"` + strings.Repeat("x", maxInput-2) + `"`, `4094`, ""},
		{"output at byte limit", `return 'é'.repeat(2047)`, "null", `"` + strings.Repeat("é", 2047) + `"`, ""},
		{"output over byte limit", `return 'é'.repeat(2047) + 'x'`, "null", "", "output limit"},
		{"calls at limit", `let sum = 0; for (let i = 0; i < 4; i++) sum += (await call('lookup', 'blue')).value; return sum`, "null", `28`, ""},
		{"calls over limit", `for (let i = 0; i < 5; i++) await call('lookup', 'blue'); return true`, "null", "", "mock call limit"},
		{"unknown mock", `try { await call('write', 'blue') } catch {} return true`, "null", "", "mock call denied"},
		{"unknown key", `await call('lookup', 'green'); return true`, "null", "", "mock call denied"},
		{"invalid argument", `await call('lookup', {}); return true`, "null", "", "mock call denied"},
		{"concurrent calls", `return Promise.all([call('lookup', 'red'), call('lookup', 'blue')])`, "null", "", "mock call denied"},
		{"detached call", `call('lookup', 'blue'); return true`, "null", "", "mock call denied"},
		{"unsettled promise", `return new Promise(() => {})`, "null", "", "pending promise"},
		{"job exhaustion", `for (let i = 0; i < 1000; i++) await 0; return true`, "null", "", "job limit"},
		{"detached rejection", `Promise.reject('synthetic'); return 0`, "null", "", "guest execution failed"},
		{"no JSON output", `return undefined`, "null", "", "guest execution failed"},
		{"cyclic output", `const value = {}; value.self = value; return value`, "null", "", "guest execution failed"},
		{"syntax error", `return (`, "null", "", "guest execution failed"},
		{"heap allocation below cap", `return new Uint8Array(3 * 1024 * 1024).length`, "null", `3145728`, ""},
		{"heap exhaustion", `return new Uint8Array(4 * 1024 * 1024).length`, "null", "", "guest execution failed"},
		{"heap exhaustion signal", `try { new Uint8Array(4 * 1024 * 1024) } catch (e) { return e.message }`, "null", `"out of memory"`, ""},
		{"stack exhaustion", `function recurse() { return 1 + recurse() } return recurse()`, "null", "", "guest execution failed"},
		{"ambient globals", `
return [typeof process, typeof require, typeof fetch, typeof XMLHttpRequest, typeof WebSocket,
        typeof Deno, typeof Bun, typeof std, typeof os, typeof readFile, typeof console,
        typeof Worker, typeof Atomics, typeof Date, typeof performance].every(x => x === 'undefined')`, "null", `true`, ""},
		{"module loading unavailable", `return await import('synthetic-fixture')`, "null", "", "guest execution failed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := experiment.run(t.Context(), test.source, test.input, nil)
			if got != test.want || (test.reason == "" && err != nil) ||
				(test.reason != "" && (err == nil || err.Error() != test.reason)) {
				t.Fatalf("got %q, error %v; want %q, error %q", got, err, test.want, test.reason)
			}
		})
	}
}

func TestQuickJSWallTime(t *testing.T) {
	experiment := openExperiment(t)
	start := time.Now()
	result, err := experiment.run(t.Context(), `while (true) {}`, "null", nil)
	if result != "" || !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > wallTime+time.Second {
		t.Fatalf("infinite loop: result %q, error %v, elapsed %v", result, err, time.Since(start))
	}
}

func TestQuickJSCancellationAndConcurrency(t *testing.T) {
	experiment := openExperiment(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ready := make(chan struct{}, 1)
	finished := make(chan error, 1)
	go func() {
		_, err := experiment.run(ctx, `await 0; while (true) {}`, "null", ready)
		finished <- err
	}()
	select {
	case <-ready:
	case err := <-finished:
		t.Fatalf("runner exited before it became ready: %v", err)
	case <-time.After(wallTime + time.Second):
		t.Fatal("runner did not become ready")
	}
	if got, err := experiment.run(t.Context(), `return 1`, "null", nil); got != "" || !errors.Is(err, errBusy) {
		t.Fatalf("concurrent run: result %q, error %v", got, err)
	}
	cancel()
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancellation: got %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("runner did not stop after cancellation")
	}
	if got, err := experiment.run(ctx, `return 1`, "null", nil); got != "" || !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-cancelled run: result %q, error %v", got, err)
	}
	if got, err := experiment.run(t.Context(), `return 1`, "null", nil); got != "1" || err != nil {
		t.Fatalf("next run: result %q, error %v", got, err)
	}
}

func BenchmarkQuickJSColdRun(b *testing.B) {
	experiment := openExperiment(b)
	b.ReportAllocs()
	for b.Loop() {
		if got, err := experiment.run(b.Context(), mockProgram, `{"key":"blue","label":"fixture"}`, nil); err != nil || got != `{"sum":10,"label":"fixture"}` {
			b.Fatalf("result %q, error %v", got, err)
		}
	}
}
