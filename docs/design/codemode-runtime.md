# CodeMode runtime spike

Select QuickJS in WebAssembly for further integration work. The test-only spike ran QuickJS-NG 0.17.0 under the WebAssembly engine of Node.js 24.8.0. Use wazero for the next Go integration experiment after dependency and artifact review. The local Go module cache lacked wazero, so this spike provides no measurements for that embedding. wazero exposes a memory page limit and context cancellation. [wazero runtime configuration](https://pkg.go.dev/github.com/tetratelabs/wazero#RuntimeConfig)

The spike uses a 637,405-byte `quickjs.wasm` from `quickjs-wasi` 3.6.2. The Go test checks the SHA-256 before execution. The runner checks all 12 imports before instantiation. It supplies fixed clock, seed and timezone values, and rejects descriptor operations. It loads no WASI implementation, native extension, module loader or host tool callback. [Artifact release](https://github.com/vercel-labs/quickjs-wasi/releases/tag/quickjs-wasi%403.6.2)

## Verified limits

| Resource | Limit and observed result |
|---|---|
| Source and JSON | Each accepts up to 4,096 UTF-8 bytes. The runner rejects invalid JSON input and over-limit input or output. The output check counts bytes after JSON serialization. |
| Guest memory | QuickJS has a 4 MiB heap and a 128 KiB stack limit. A 3 MiB typed array succeeds, a 4 MiB allocation raises `out of memory`, and recursive calls fail. The runner refuses to start if Wasm memory can grow past 128 pages (8 MiB). |
| Time and cancellation | The Go deadline is 2 seconds, including process startup. A cancelled context or an infinite loop ends the child process. The next run succeeds with fresh state. |
| Concurrency and work | One active run per Go test process. One pending mock call at a time, four calls and 256 Promise jobs per run. A second run, excess calls or jobs, and a pending result with no remaining work all fail without a result. |
| Capabilities | The fixtures check that filesystem, network, environment and process interfaces are absent, and that loading a synthetic module fails. The only mock is `lookup`, which returns a fixed JSON value for `blue` or `red`. |

The bridge exchanges strings through Wasm exports. A call queues a request in the guest, and the runner resolves its Promise with the fixed reply. The Go harness and Node adapter total 338 lines, including comments and excluding fixtures. The adapter handles guest evaluation, Promise jobs and bounded transfers across Wasm memory. Three samples of 20 cold runs averaged 55.6 to 56.0 ms per run on Linux amd64 (Core i9-14900KF). Each run includes process startup, Wasm compilation, guest initialization and two mock reads.

A fresh Node process gives Go a cancellation boundary for the spike. The 8 MiB cap covers Wasm linear memory. Node's own process memory is outside that cap. QuickJS reports allocation errors to guest JavaScript, which can catch them. Use a reviewed, reproducible Wasm build with a smaller import surface for the next experiment. Check the same fixtures under wazero before connecting the Assistant. The existing [plugin confiner](plugins.md#confined-backend) applies to native child processes with file grants. This spike isolates the guest at the Wasm boundary.

## Run the spike

Use the already available `quickjs.wasm` from `quickjs-wasi` 3.6.2. The expected SHA-256 is `d4c9375f2b1ca4dc95f72c8aa2982a7a9951ac8011490d79c6582df732b4bbd9`. Set `CODEMODE_QUICKJS_WASM` to the local artifact path. Without it, `go test` skips the runtime fixtures and still checks the Go input and response bounds.

```sh
export CODEMODE_QUICKJS_WASM=/absolute/path/to/quickjs.wasm
go test -count=1 -v ./pod/codemode
go test -run '^$' -bench '^BenchmarkQuickJSColdRun$' -benchtime=20x -count=3 ./pod/codemode
```
