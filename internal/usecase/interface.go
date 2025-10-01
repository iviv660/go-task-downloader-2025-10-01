// internal/usecase/ports.go
package usecase

import (
	"app/internal/domain"
	"context"
)

type TaskRepo interface {
	Create(ctx context.Context, task *domain.Task) error
	Load(ctx context.Context, id string) (*domain.Task, error)
	Save(ctx context.Context, task *domain.Task) error
	List(ctx context.Context) ([]*domain.Task, error)

	AtomicUpdate(ctx context.Context, id string, fn func(*domain.Task) error) error
}

type Enqueuer interface {
	Enqueue(taskID string, itemIndex int)
}
