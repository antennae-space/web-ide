import { createResource, createSignal, onCleanup, Show } from 'solid-js'
import { errorToast, on, request, t } from '../plugin'
import { currentMode } from './assistant'
import { chat } from './state'
import { TaskPanel } from './TaskPanel'

interface TodoState {
  revision: number
  active?: number
  tasks: { id: number; title: string; status: string; blocker?: string; goal?: number }[]
}

export function Todo(props: { id: string }) {
  const [state, { refetch }] = createResource(() => props.id, (id) => request<TodoState>('assistant.todo.read', { id }).catch(() => undefined))
  const [enabling, setEnabling] = createSignal(false)
  const canEnable = () => state()?.revision === 0 && !chat.mcpTextOnly && (currentMode() === 'build' || chat.agent)
  const enable = async () => {
    setEnabling(true)
    try {
      await request('assistant.todo.enable', { id: props.id })
      await refetch()
    } catch (error) {
      errorToast(error)
    } finally {
      setEnabling(false)
    }
  }
  onCleanup(on('assistant.todo', (e: { id: string }) => {
    if (e.id === props.id) void refetch()
  }))
  onCleanup(on('pod.reconnected', () => void refetch()))
  return (
    <Show when={state()?.revision ? state() : undefined} fallback={
      <Show when={canEnable()}>
        <div class="ai-task-enable">
          <button type="button" class="btn small" disabled={enabling()} onClick={enable}>{t('Enable Todo')}</button>
        </div>
      </Show>
    }>
      {(todo) => <TaskPanel label={t('Todo')} tasks={todo().tasks.map((task) => ({ ...task, active: task.id === todo().active }))} testId="assistant-todo" />}
    </Show>
  )
}
