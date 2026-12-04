// Settings > Notifications shows the pod feed and the browser’s Web Push settings.
import { createSignal, For, onCleanup, onMount, Show } from 'solid-js'
import { on, request } from '../pod/rpc'
import { clearFeed, disablePush, enablePush, feedCursor, feedEntries, feedUnread, loadFeed, markFeedRead, openFeedEntry, pushMissing, pushSetting, relayDevice } from '../pod/push'
import { errorToast, toast } from '../ui/toast'
import { fmtDate, onLangChange, t } from '../i18n'

type Status = { available: boolean; subscribed?: boolean; kinds: string[]; choices?: Record<string, boolean>; sub?: string }

const kindLabels: Record<string, string> = {
  finished: 'The assistant finished a turn',
  asks: 'The assistant asks for an approval or an answer',
  tests: 'Tests failed (a saved command flagged test)',
  feedback: 'Feedback on a ticket from the assistant or Claude Code',
  debug: 'A debug session stopped (a breakpoint, a step)',
}

export function Notifications() {
  const [status, setStatus] = createSignal<Status | null>(null)
  const [busy, setBusy] = createSignal(false)
  const missing = pushMissing()
  const refresh = async () => setStatus(await request<Status>('push.status', { device: relayDevice() }))
  const [feedError, setFeedError] = createSignal('')
  const refreshFeed = (cursor = '') => {
    setFeedError('')
    void loadFeed(cursor).catch((err: Error) => setFeedError(err.message))
  }
  onMount(() => {
    void refresh().catch(errorToast)
    refreshFeed()
  })
  onCleanup(on('notify.changed', () => refreshFeed()))
  onCleanup(on('project.closed', () => refreshFeed()))
  onCleanup(on('pod.reconnected', () => refreshFeed()))
  onCleanup(on('pod.disconnected', clearFeed))
  onCleanup(clearFeed)
  onCleanup(onLangChange(() => refreshFeed()))

  const run = async (f: () => Promise<unknown>, done?: string) => {
    setBusy(true)
    try {
      await f()
      if (done) toast(t(done), 'ok')
      await refresh()
    } catch (e) {
      errorToast(new Error(t((e as Error).message)))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section class="form" data-testid="notifications">
      <p class="muted small">{t('The pod notifies this device when it shows no window of the pod. The notifications are encrypted by the pod: the relay forwards them without reading them.')}</p>
      <Show when={missing}>
        <p class="err">{t(missing)}</p>
      </Show>
      <Show when={!missing && status() && !status()!.available}>
        <p class="muted">{t('This pod has no relay: push notifications go through it.')}</p>
      </Show>
      <Show when={!missing && status()?.available}>
        <Show
          when={status()?.subscribed}
          fallback={
            <div class="field-row">
              <button class="btn" disabled={busy()} onClick={() => void run(enablePush, 'Notifications enabled on this device.')} data-testid="push-enable">
                {t('Enable on this device')}
              </button>
            </div>
          }
        >
          <div class="checks">
            <For each={status()!.kinds}>
              {(k) => (
                <label class="check">
                  <input type="checkbox" checked={!!status()!.choices?.[k]} data-testid={`push-kind-${k}`}
                    onChange={(e) => void run(() => pushSetting(k, e.currentTarget.checked))} />
                  {t(kindLabels[k] ?? k)}
                </label>
              )}
            </For>
          </div>
          <div class="field-row">
            <button class="btn" disabled={busy()} onClick={() => void run(() => request('push.test', { device: relayDevice() }), 'Test notification sent.')} data-testid="push-test">
              {t('Send a test')}
            </button>
            <button class="btn" disabled={busy()} onClick={() => void run(() => disablePush(status()?.sub), 'Notifications disabled on this device.')} data-testid="push-disable">
              {t('Disable on this device')}
            </button>
          </div>
        </Show>
      </Show>
      <div class="form" data-testid="feed">
        <p class="muted small">
          {t('Unread')} <b>{feedUnread()}</b>
        </p>
        <For each={feedEntries()}>
          {(e) => (
            <div class="feed-row" data-testid={`feed-${e.id}`}>
              <button class="link" data-testid={`feed-open-${e.id}`} onClick={() => void openFeedEntry(e).catch(errorToast)}>
                {e.title}
              </button>
              <p class="muted small">{e.body} · {fmtDate(e.created * 1000)}</p>
              <Show when={!e.read}>
                <button class="btn" data-testid={`feed-read-${e.id}`} onClick={() => void markFeedRead(e.id).catch(errorToast)}>
                  {t('Mark read')}
                </button>
              </Show>
            </div>
          )}
        </For>
        <Show when={feedCursor()}>
          <button class="btn" onClick={() => refreshFeed(feedCursor())}>{t('Load older notifications')}</button>
        </Show>
        <Show when={feedError()}>
          <p role="status">{feedError()}</p>
        </Show>
        <Show when={!feedEntries().length && !feedError()}>
          <p class="muted">{t('No notification yet.')}</p>
        </Show>
      </div>
    </section>
  )
}
