// Previews of apps (share_preview): the pod starts the command, serves the app on a
// temporary URL (Tailscale) and stops it with the command. The list is the pod's, shared by
// every window.
import { createRoot, createSignal } from 'solid-js'
import type { Preview, PreviewSpec } from '@ide/capabilities'
import { api } from './plugin'

export type { Preview, PreviewSpec }

const store = createRoot(() => {
  const [list, setList] = createSignal<Preview[]>([])
  const apply = (incoming: Preview[]) =>
    setList((previous) =>
      incoming.map((p) => {
        const old = previous.find((x) => x.id === p.id)
        return old?.gatewayUrl && !p.gatewayUrl ? { ...p, gatewayUrl: old.gatewayUrl } : p
      }),
    )
  const refresh = async () => {
    const incoming = await api.rpc<Preview[]>('preview.list').catch(() => null)
    if (!incoming) return
    // The Gateway URL belongs to this browser's entry pod, so it is not part of the shared
    // preview list. Reopen saved previews to recover their current local Gateway URL.
    const linked = await Promise.all(
      incoming.map((p) => (p.commandId ? api.rpc<Preview>('preview.open', p).catch(() => p) : p)),
    )
    apply(linked)
  }
  return { list, apply, refresh, loaded: false }
})

/** Starts following the previews: the pod's list changes, and after a reconnection. */
export function watchPreviews() {
  api.on('preview.changed', (l: Preview[]) => store.apply(l ?? []))
  api.on('pod.reconnected', () => void store.refresh())
}

/** The running previews (loaded on first use). */
export function previews(): Preview[] {
  if (!store.loaded) {
    store.loaded = true
    void store.refresh()
  }
  return store.list()
}

export const sameSpec = (p: PreviewSpec, s: PreviewSpec) => p.project === s.project && p.commandId === s.commandId && p.command === s.command && (p.cwd ?? '') === (s.cwd ?? '') && p.port === s.port

/**
 * URL of a preview. On 127.0.0.1 the URL of the pod; in the tunnel of the relay, the page
 * is served by the Service Worker under /__preview/<id>/, so the app of the pod is reached
 * through the DataChannel.
 */
export function previewUrl(p: Preview): string {
  if (!api.transport.inTunnel()) {
    const host = location.hostname
    if (p.gatewayUrl && location.pathname.startsWith('/_lan/pod/') && (host === '127.0.0.1' || host === 'localhost')) {
      const url = new URL(p.gatewayUrl)
      url.hostname = host
      return url.href
    }
    return new URL(p.url).href
  }
  return `${location.origin}/__preview/${p.id}/`
}

/**
 * Starts (or finds) the preview of a spec and opens it in a new tab. The tab opens during
 * the click, before the pod answers, or pop-up blockers would refuse it.
 */
export async function openPreview(spec: PreviewSpec): Promise<Preview> {
  const tab = window.open('about:blank', '_blank')
  if (tab) tab.opener = null
  try {
    const p = await api.rpc<Preview>('preview.open', spec)
    store.apply([...store.list().filter((x) => x.id !== p.id), p])
    const url = previewUrl(p)
    if (tab) tab.location.href = url
    else window.open(url, '_blank')
    return p
  } catch (e) {
    tab?.close()
    throw e
  }
}

export const closePreview = (id: string) => api.rpc('preview.close', { id })
export const setPublic = (id: string, pub: boolean) => api.rpc<Preview>('preview.public', { id, public: pub })
