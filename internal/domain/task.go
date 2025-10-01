package domain

import "time"

type Task struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Items     []Item    `json:"items"`
}

func NewTask(urls []string) *Task {
	t := &Task{
		ID:        NewID(),
		CreatedAt: time.Now().UTC(),
	}
	for _, u := range urls {
		t.Items = append(t.Items, NewItem(u))
	}
	return t
}

func (t *Task) Status() TaskStatus {
	if len(t.Items) == 0 {
		return TaskQueued
	}
	done, failed := 0, 0
	for _, it := range t.Items {
		switch it.Status {
		case ItemDone:
			done++
		case ItemFailed:
			failed++
		}
	}
	switch {
	case done == len(t.Items):
		return TaskDone
	case failed == len(t.Items):
		return TaskFailed
	default:
		return TaskRunning
	}
}

func (t *Task) Progress() (total, done, failed int) {
	total = len(t.Items)
	for _, it := range t.Items {
		switch it.Status {
		case ItemDone:
			done++
		case ItemFailed:
			failed++
		}
	}
	return total, done, failed
}
