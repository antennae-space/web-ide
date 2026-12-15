import { createResource, onCleanup, Show } from 'solid-js'
import { on, request, t } from '../plugin'
import { TaskPanel } from './TaskPanel'

interface TodoState {
  revision: number
  active?: number
  tasks: { id: number; title: string; status: string; blocker?: string; goal?: number }[]
}

export function Todo(props: { id: string }) {
  const [state, { refetch }] = createResource(() => props.id, (id) => request<TodoState>('assistant.todo.read', { id }).catch(() => undefined))
  onCleanup(on('assistant.todo', (e: { id: string }) => {
    if (e.id === props.id) void refetch()
  }))
  onCleanup(on('pod.reconnected', () => void refetch()))
  return (
    <Show when={state()?.revision ? state() : undefined}>
      {(todo) => <TaskPanel label={t('Todo')} tasks={todo().tasks.map((task) => ({ ...task, active: task.id === todo().active }))} testId="assistant-todo" />}
    </Show>
  )
}
