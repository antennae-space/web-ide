import { For, Show } from 'solid-js'
import { t } from '../plugin'
import './todo.css'

interface TaskItem {
  title: string
  status?: string
  active?: boolean
  blocker?: string
  goal?: number
}

const stateLabel = (status?: string) => {
  switch (status) {
    case 'completed': return t('Completed')
    case 'in_progress': return t('In progress')
    case 'pending': return t('Pending')
    default: return status ?? ''
  }
}

export function TaskPanel(props: { label: string; tasks: TaskItem[]; testId: string }) {
  const count = () => props.tasks.filter((task) => task.status === 'completed').length
  return (
    <details class="ai-task-panel" open data-testid={props.testId}>
      <summary>
        <span>{props.label}</span>
        <span class="ai-task-count">{count()}/{props.tasks.length}</span>
      </summary>
      <Show when={props.tasks.length} fallback={<div class="ai-task-empty">{t('No tasks yet')}</div>}>
        <ol>
          <For each={props.tasks}>
            {(task) => (
              <li aria-current={task.active ? 'step' : undefined}>
                <span class="ai-task-state">{stateLabel(task.status)}</span>
                <span>
                  <span>{task.title}</span>
                  <Show when={task.active}><span class="ai-task-meta">{t('Active task')}</span></Show>
                  <Show when={task.goal}><span class="ai-task-meta">{t('Goal #{id}', { id: task.goal! })}</span></Show>
                  <Show when={task.blocker}><span class="ai-task-blocker">{t('Blocked: {reason}', { reason: task.blocker! })}</span></Show>
                </span>
              </li>
            )}
          </For>
        </ol>
      </Show>
    </details>
  )
}
