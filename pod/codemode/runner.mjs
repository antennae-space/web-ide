import { readFileSync, writeFileSync, writeSync } from 'node:fs'

const [artifactSize, maxOutput, heapBytes, memoryPages, maxCalls, maxJobs] = process.argv.slice(1).map(Number)
const pageSize = 64 * 1024
const decode = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true })

class Rejected extends Error {}

// This function runs inside QuickJS. The program has no reference to the
// closure used to transfer requests and results across the Wasm boundary.
function start(source, input) {
  const { parse, stringify } = JSON
  const PromiseType = Promise
  const then = Function.call.bind(Promise.prototype.then)
  const AsyncFunction = Object.getPrototypeOf(async () => {}).constructor
  let request, resolve, output, failure

  function call(name, key) {
    if (failure || resolve || output !== undefined || typeof name !== 'string' ||
        typeof key !== 'string' || name.length > 32 || key.length > 32) {
      failure = 'mock call denied'
      return
    }
    request = '[' + stringify(name) + ',' + stringify(key) + ']'
    return new PromiseType(done => { resolve = done })
  }

  const program = new AsyncFunction('input', 'call', '"use strict";\n' + source)
  then(program(parse(input), call), value => {
    output = stringify(value)
    if (output === undefined) failure = 'guest execution failed'
  }, () => { failure = 'guest execution failed' })

  return reply => {
    if (reply !== undefined) {
      const done = resolve
      request = resolve = undefined
      done(parse(reply))
    }
    if (failure) return 'E' + failure
    if (output !== undefined) return resolve ? 'Emock call denied' : 'O' + output
    return resolve ? 'C' + request : 'P'
  }
}

function mockReply(request) {
  const [name, key] = JSON.parse(request)
  if (name === 'lookup') {
    if (key === 'blue') return '{"value":7}'
    if (key === 'red') return '{"value":3}'
  }
  throw new Rejected('mock call denied')
}

function run(bytes, source, input) {
  const module = new WebAssembly.Module(bytes)
  let e
  let unhandled = 0
  const unexpected = () => { throw new Rejected('runtime rejected') }
  const badFD = () => 8 // WASI EBADF. No descriptors are supplied.
  const imports = {
    env: {
      host_get_timezone_offset: () => 0,
      host_interrupt: unexpected,
      host_promise_rejection(promise, reason, handled) {
        unhandled += handled ? -1 : 1
        e.qjs_free_value(promise)
        e.qjs_free_value(reason)
      },
      host_module_normalize: unexpected,
      host_module_load: unexpected,
      host_call: unexpected,
    },
    wasi_snapshot_preview1: {
      clock_time_get(id, _precision, ptr) {
        if (id !== 0 && id !== 1) return 52 // WASI ENOSYS
        new DataView(e.memory.buffer).setBigUint64(ptr, 1_000_000_000n, true)
        return 0
      },
      random_get(ptr, len) {
        if (len !== 4) return 52
        new Uint8Array(e.memory.buffer, ptr, len).fill(42)
        return 0
      },
      fd_close: badFD,
      fd_fdstat_get: badFD,
      fd_seek: badFD,
      fd_write: badFD,
    },
  }
  const actual = WebAssembly.Module.imports(module).map(({ module, name, kind }) => `${module}.${name}:${kind}`).sort()
  const expected = Object.entries(imports).flatMap(([module, names]) =>
    Object.keys(names).map(name => `${module}.${name}:function`)).sort()
  if (actual.join('\n') !== expected.join('\n')) return unexpected()

  e = new WebAssembly.Instance(module, imports).exports
  // The pinned artifact has no declared memory maximum. Verify the engine cap
  // before giving the module any guest source.
  const pages = e.memory.buffer.byteLength / pageSize
  if (pages > memoryPages) return unexpected()
  try {
    e.memory.grow(memoryPages - pages + 1)
    return unexpected()
  } catch (error) {
    if (!(error instanceof RangeError)) throw error
  }
  e._initialize()
  const intrinsics = (1 << 1) | (1 << 3) | (1 << 6) | (1 << 7) // Eval, JSON, typed arrays, Promise
  if (e.qjs_init2(intrinsics) !== 0) return unexpected()
  e.qjs_set_memory_limit(heapBytes)
  e.qjs_set_max_stack_size(128 * 1024)
  e.qjs_set_promise_rejection_handler(1)

  function alloc(size) {
    const ptr = e.wasm_malloc(size)
    if (!ptr) throw new Rejected('guest execution failed')
    return ptr
  }

  function copy(text) {
    const data = Buffer.from(text)
    const ptr = alloc(data.length + 1)
    const dest = new Uint8Array(e.memory.buffer, ptr, data.length + 1)
    dest.set(data)
    dest[data.length] = 0
    return [ptr, data.length]
  }

  const [code, codeLength] = copy(`(${start})(${JSON.stringify(source)},${JSON.stringify(input)})`)
  const [filename] = copy('fixture.js')
  const step = e.qjs_eval(code, codeLength, filename, 0)
  e.wasm_free(code)
  e.wasm_free(filename)
  if (!step || !e.qjs_is_function(step)) throw new Rejected('guest execution failed')
  writeSync(2, 'R')

  const argv = alloc(4)
  const length = alloc(4)
  const undef = e.qjs_get_undefined()
  let jobs = 0
  let calls = 0
  let reply = undef
  for (;;) {
    while (e.qjs_is_job_pending()) {
      if (++jobs > maxJobs) throw new Rejected('job limit')
      if (e.qjs_execute_pending_job() <= 0) throw new Rejected('guest execution failed')
    }
    if (unhandled !== 0) throw new Rejected('guest execution failed')

    new DataView(e.memory.buffer).setUint32(argv, reply, true)
    const value = e.qjs_call(step, undef, 1, argv)
    if (reply !== undef) e.qjs_free_value(reply)
    reply = undef
    if (!value || !e.qjs_is_string(value)) throw new Rejected('guest execution failed')
    const ptr = e.qjs_get_string_len(value, length)
    if (!ptr) throw new Rejected('guest execution failed')
    const count = new DataView(e.memory.buffer).getUint32(length, true)
    if (count > maxOutput + 1) throw new Rejected('output limit')
    const message = decode.decode(new Uint8Array(e.memory.buffer, ptr, count))
    e.qjs_free_cstring(ptr)
    e.qjs_free_value(value)

    if (e.qjs_is_job_pending()) continue // Resolving a mock reply queued a reaction.
    switch (message[0]) {
      case 'O': return message
      case 'E': return message
      case 'P': throw new Rejected('pending promise')
      case 'C': {
        if (++calls > maxCalls) throw new Rejected('mock call limit')
        const [text, size] = copy(mockReply(message.slice(1)))
        reply = e.qjs_new_string(text, size)
        e.wasm_free(text)
        if (!reply || !e.qjs_is_string(reply)) throw new Rejected('guest execution failed')
        break
      }
      default: return unexpected()
    }
  }
}

try {
  const frame = readFileSync(0)
  const [source, input] = JSON.parse(decode.decode(frame.subarray(artifactSize)))
  writeFileSync(1, run(frame.subarray(0, artifactSize), source, input))
} catch (error) {
  writeFileSync(1, 'E' + (error instanceof Rejected ? error.message : 'runtime rejected'))
}
