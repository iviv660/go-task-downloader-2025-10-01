package storage

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"app/internal/domain"
)

var (
	ErrTaskNotFound = errors.New("task not found")
)

type FSRepo struct {
	root string

	mu   sync.Mutex
	byID map[string]*sync.Mutex
}

func NewFSRepo(root string) *FSRepo {
	return &FSRepo{
		root: filepath.Clean(root),
		byID: make(map[string]*sync.Mutex),
	}
}

func (r *FSRepo) taskDir(id string) string {
	return filepath.Join(r.root, id)
}

func (r *FSRepo) metaPath(id string) string {
	return filepath.Join(r.taskDir(id), "meta.json")
}

func (r *FSRepo) lock(id string) func() {
	r.mu.Lock()
	m, ok := r.byID[id]
	if !ok {
		m = &sync.Mutex{}
		r.byID[id] = m
	}
	r.mu.Unlock()

	m.Lock()
	return m.Unlock
}

func (r *FSRepo) Create(ctx context.Context, task *domain.Task) error {
	dir := r.taskDir(task.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// initial persist
	return writeJSONAtomic(r.metaPath(task.ID), task)
}

func (r *FSRepo) Load(ctx context.Context, id string) (*domain.Task, error) {
	b, err := os.ReadFile(r.metaPath(id))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrTaskNotFound
		}
		return nil, err
	}
	var t domain.Task
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *FSRepo) Save(ctx context.Context, task *domain.Task) error {
	return writeJSONAtomic(r.metaPath(task.ID), task)
}

func (r *FSRepo) List(ctx context.Context) ([]*domain.Task, error) {
	entries, err := os.ReadDir(r.root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err // <-- фикс опечатки
	}
	tasks := make([]*domain.Task, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		t, err := r.Load(ctx, e.Name())
		if err == nil {
			tasks = append(tasks, t)
		}
	}
	return tasks, nil
}

func (r *FSRepo) AtomicUpdate(ctx context.Context, id string, fn func(*domain.Task) error) error {
	unlock := r.lock(id)
	defer unlock()

	t, err := r.Load(ctx, id)
	if err != nil {
		return err
	}
	if err := fn(t); err != nil {
		return err
	}
	return r.Save(ctx, t)
}
