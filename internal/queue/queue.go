package queue

import (
	"sync/atomic"
)

type WorkItem struct {
	TaskID    string
	ItemIndex int
}

type Enqueuer interface {
	Enqueue(taskID string, itemIndex int)
}

type InMemory struct {
	ch     chan WorkItem
	closed atomic.Int32
}

func NewInMemory(capacity int) *InMemory {
	if capacity <= 0 {
		capacity = 64
	}
	return &InMemory{
		ch: make(chan WorkItem, capacity),
	}
}

func (q *InMemory) Enqueue(taskID string, itemIndex int) {
	if q.closed.Load() == 1 {
		return
	}

	defer func() {
		_ = recover()
	}()
	q.ch <- WorkItem{TaskID: taskID, ItemIndex: itemIndex}
}

func (q *InMemory) Next() <-chan WorkItem {
	return q.ch
}

func (q *InMemory) Close() {
	if q.closed.Swap(1) == 1 {
		return
	}
	close(q.ch)
}
