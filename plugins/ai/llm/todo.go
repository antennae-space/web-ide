package llm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"antennae.space/ide/lib/i18n"
)

// Todo is the current task state of one conversation. Revision zero means disabled.
type Todo struct {
	Revision int64      `json:"revision"`
	Active   int64      `json:"active,omitempty"`
	Tasks    []TodoTask `json:"tasks"`
	NextID   int64      `json:"-"`
}

type TodoTask struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	Blocker string `json:"blocker,omitempty"`
	Goal    int64  `json:"goal,omitempty"`
}

// TodoPatch names an existing task or supplies the fields of a new one.
type TodoPatch struct {
	TaskID  int64   `json:"task_id,omitempty"`
	Title   *string `json:"title,omitempty"`
	Status  *string `json:"status,omitempty"`
	Blocker *string `json:"blocker,omitempty"`
	Goal    *int64  `json:"goal,omitempty"`
}

type TodoChange struct {
	TodoPatch
	Revision *int64       `json:"revision,omitempty"`
	Tasks    *[]TodoPatch `json:"tasks,omitempty"`
}

// TodoReceipt is small enough to return on each incremental change.
type TodoReceipt struct {
	Revision int64 `json:"revision"`
	TaskID   int64 `json:"task_id,omitempty"`
}

func queryTodo(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (todo Todo, lastCall string, receipt TodoReceipt, err error) {
	var data string
	err = q.QueryRowContext(ctx, `SELECT coalesce(t.data, '{"tasks":[]}'), coalesce(t.next_id, 1),
		coalesce(t.last_call, ''), coalesce(t.last_revision, 0), coalesce(t.last_task, 0)
		FROM chats c LEFT JOIN chat_todo t ON t.chat_id = c.id WHERE c.id = ?`, id).
		Scan(&data, &todo.NextID, &lastCall, &receipt.Revision, &receipt.TaskID)
	if errors.Is(err, sql.ErrNoRows) {
		err = i18n.New("conversation not found")
	}
	if err == nil {
		err = json.Unmarshal([]byte(data), &todo)
	}
	return
}

func (m *Manager) ConversationTodo(ctx context.Context, loc ChatLocation, id string) (Todo, error) {
	db, err := m.chatDB(loc)
	if err != nil {
		return Todo{}, err
	}
	todo, _, _, err := queryTodo(ctx, db, id)
	return todo, err
}

// ChangeTodo serializes the read and write with other conversation transactions. The last
// native call receipt lets Keeper finish a pending result after a crash without applying it
// twice. External edits preserve that receipt.
func (m *Manager) ChangeTodo(ctx context.Context, loc ChatLocation, id, action string, change TodoChange, call string) (Todo, TodoReceipt, error) {
	db, err := m.chatDB(loc)
	if err != nil {
		return Todo{}, TodoReceipt{}, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Todo{}, TodoReceipt{}, err
	}
	defer tx.Rollback()
	todo, lastCall, lastReceipt, err := queryTodo(ctx, tx, id)
	if err != nil {
		return Todo{}, TodoReceipt{}, err
	}
	if call != "" && call == lastCall {
		return todo, lastReceipt, nil
	}
	task, err := todo.change(action, change)
	if err != nil {
		return Todo{}, TodoReceipt{}, err
	}
	receipt := TodoReceipt{Revision: todo.Revision, TaskID: task}
	if action == "enable" && todo.Revision != 0 {
		return todo, receipt, nil
	}
	todo.Revision++
	receipt.Revision = todo.Revision
	data, err := json.Marshal(todo)
	if err != nil {
		return Todo{}, TodoReceipt{}, err
	}
	if len(data) > 6144 {
		return Todo{}, TodoReceipt{}, i18n.New("Todo exceeds 6144 bytes")
	}
	if call != "" {
		lastCall, lastReceipt = call, receipt
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO chat_todo (chat_id, data, next_id, last_call, last_revision, last_task) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(chat_id) DO UPDATE SET data = excluded.data, next_id = excluded.next_id,
		last_call = excluded.last_call, last_revision = excluded.last_revision, last_task = excluded.last_task`,
		id, string(data), todo.NextID, lastCall, lastReceipt.Revision, lastReceipt.TaskID)
	if err == nil {
		err = tx.Commit()
	}
	return todo, receipt, err
}

func (t *Todo) change(action string, change TodoChange) (int64, error) {
	if action == "enable" {
		return 0, nil
	}
	if t.Revision == 0 {
		return 0, i18n.New("Todo is disabled for this conversation")
	}
	if change.Revision != nil && *change.Revision != t.Revision {
		return 0, i18n.New("Todo changed. List it again before updating it.")
	}

	id := change.TaskID
	switch action {
	case "add":
		task, err := t.apply(TodoTask{}, change.TodoPatch)
		if err != nil {
			return 0, err
		}
		t.Tasks = append(t.Tasks, task)
		id = task.ID
	case "update", "remove", "focus":
		if action == "focus" && id == 0 {
			t.Active = 0
			return 0, nil
		}
		i := t.index(id)
		if i < 0 {
			return 0, i18n.New("Todo task not found")
		}
		switch action {
		case "update":
			task, err := t.apply(t.Tasks[i], change.TodoPatch)
			if err != nil {
				return 0, err
			}
			t.Tasks[i] = task
		case "remove":
			t.Tasks = append(t.Tasks[:i], t.Tasks[i+1:]...)
		case "focus":
			if t.Tasks[i].Status == "completed" {
				return 0, i18n.New("Cannot focus a completed Todo task")
			}
			t.Active = id
		}
	case "replace":
		if change.Revision == nil || change.Tasks == nil {
			return 0, i18n.New("Replacing Todo requires its revision and an ordered task list")
		}
		if len(*change.Tasks) > 32 {
			return 0, i18n.New("Todo can hold up to 32 tasks")
		}
		tasks := make([]TodoTask, 0, len(*change.Tasks))
		seen := map[int64]bool{}
		for _, patch := range *change.Tasks {
			var task TodoTask
			if patch.TaskID != 0 {
				i := t.index(patch.TaskID)
				if i < 0 || seen[patch.TaskID] {
					return 0, i18n.New("Invalid or duplicate Todo task id")
				}
				task = t.Tasks[i]
				seen[patch.TaskID] = true
			}
			task, err := t.apply(task, patch)
			if err != nil {
				return 0, err
			}
			tasks = append(tasks, task)
		}
		t.Tasks = tasks
	default:
		return 0, i18n.New("Unknown Todo action")
	}
	if len(t.Tasks) > 32 {
		return 0, i18n.New("Todo can hold up to 32 tasks")
	}
	i := t.index(t.Active)
	if i < 0 || t.Tasks[i].Status == "completed" {
		t.Active = 0
	}
	return id, nil
}

func (t *Todo) index(id int64) int {
	for i, task := range t.Tasks {
		if task.ID == id {
			return i
		}
	}
	return -1
}

func (t *Todo) apply(task TodoTask, p TodoPatch) (TodoTask, error) {
	if task.ID == 0 {
		task.ID, task.Status = t.NextID, "pending"
		t.NextID++
	}
	if p.Title != nil {
		task.Title = strings.TrimSpace(*p.Title)
	}
	if task.Title == "" || len(task.Title) > 240 {
		return TodoTask{}, i18n.New("Todo task title must be between 1 and 240 bytes")
	}
	if p.Status != nil {
		task.Status = *p.Status
	}
	switch task.Status {
	case "pending", "in_progress", "completed":
	default:
		return TodoTask{}, i18n.New("Invalid Todo task status")
	}
	if p.Blocker != nil {
		task.Blocker = strings.TrimSpace(*p.Blocker)
	}
	if len(task.Blocker) > 240 {
		return TodoTask{}, i18n.New("Todo blocker exceeds 240 bytes")
	}
	if p.Goal != nil {
		task.Goal = *p.Goal
	}
	if task.Goal < 0 {
		return TodoTask{}, i18n.New("Invalid Todo goal id")
	}
	return task, nil
}
