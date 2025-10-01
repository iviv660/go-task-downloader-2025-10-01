package usecase

import (
	"context"
	"errors"
	"time"

	"app/internal/domain"
)

var (
	ErrNoURLs   = errors.New("no urls provided")
	ErrBadIndex = errors.New("bad item index")
)

type Service struct {
	repo TaskRepo
	q    Enqueuer
}

func NewService(repo TaskRepo, q Enqueuer) *Service {
	return &Service{repo: repo, q: q}
}

func (s *Service) CreateTask(ctx context.Context, urls []string) (string, error) {
	if len(urls) == 0 {
		return "", ErrNoURLs
	}
	t := domain.NewTask(urls)
	if err := s.repo.Create(ctx, t); err != nil {
		return "", err
	}
	for i := range t.Items {
		s.q.Enqueue(t.ID, i)
	}
	return t.ID, nil
}

func (s *Service) GetTask(ctx context.Context, id string) (*domain.Task, error) {
	return s.repo.Load(ctx, id)
}
func (s *Service) ListTasks(ctx context.Context) ([]*domain.Task, error) {
	return s.repo.List(ctx)
}

func (s *Service) RetryFailed(ctx context.Context, taskID string, maxRetries int) (int, error) {
	enqueued := 0
	err := s.repo.AtomicUpdate(ctx, taskID, func(t *domain.Task) error {
		now := time.Now().UTC()
		for i := range t.Items {
			it := &t.Items[i]
			if it.Status == domain.ItemFailed && (maxRetries <= 0 || it.Retries < maxRetries) {
				it.ResetForRetry()
				it.UpdatedAt = now
				enqueued++
				s.q.Enqueue(t.ID, i)
			}
		}
		return nil
	})
	return enqueued, err
}

func (s *Service) RecoverInProgress(ctx context.Context) (int, error) {
	tasks, err := s.repo.List(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, t := range tasks {
		err := s.repo.AtomicUpdate(ctx, t.ID, func(tt *domain.Task) error {
			requeued := 0
			now := time.Now().UTC()
			for i := range tt.Items {
				switch tt.Items[i].Status {
				case domain.ItemDownloading:
					tt.Items[i].SetStatus(domain.ItemQueued)
					tt.Items[i].UpdatedAt = now
					requeued++
					s.q.Enqueue(tt.ID, i)
				case domain.ItemQueued:
					requeued++
					s.q.Enqueue(tt.ID, i)
				}
			}
			total += requeued
			return nil
		})
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func (s *Service) StartItem(ctx context.Context, taskID string, idx int) error {
	return s.repo.AtomicUpdate(ctx, taskID, func(t *domain.Task) error {
		if idx < 0 || idx >= len(t.Items) {
			return ErrBadIndex
		}
		it := &t.Items[idx]
		if it.IsTerminal() {
			return nil
		}
		it.SetStatus(domain.ItemDownloading)
		return nil
	})
}

func (s *Service) ReportProgress(ctx context.Context, taskID string, idx int, delta int64) error {
	if delta <= 0 {
		return nil
	}
	return s.repo.AtomicUpdate(ctx, taskID, func(t *domain.Task) error {
		if idx < 0 || idx >= len(t.Items) {
			return ErrBadIndex
		}
		it := &t.Items[idx]
		if it.IsTerminal() {
			return nil
		}
		it.AddProgress(delta)
		return nil
	})
}

func (s *Service) CompleteItem(ctx context.Context, taskID string, idx int) error {
	return s.repo.AtomicUpdate(ctx, taskID, func(t *domain.Task) error {
		if idx < 0 || idx >= len(t.Items) {
			return ErrBadIndex
		}
		it := &t.Items[idx]
		if it.IsTerminal() {
			return nil
		}
		it.MarkDone()
		return nil
	})
}

func (s *Service) FailItem(ctx context.Context, taskID string, idx int, msg string, canRetry bool, maxRetries int) (bool, error) {
	requeued := false
	err := s.repo.AtomicUpdate(ctx, taskID, func(t *domain.Task) error {
		if idx < 0 || idx >= len(t.Items) {
			return ErrBadIndex
		}
		it := &t.Items[idx]
		if it.IsTerminal() {
			return nil
		}
		if canRetry && (maxRetries <= 0 || it.Retries < maxRetries) {
			it.ResetForRetry()
			requeued = true
			return nil
		}
		it.Fail(msg)
		return nil
	})
	if err != nil {
		return false, err
	}
	if requeued {
		s.q.Enqueue(taskID, idx)
	}
	return requeued, nil
}

func (s *Service) SetItemFileName(ctx context.Context, taskID string, idx int, name string) error {
	return s.repo.AtomicUpdate(ctx, taskID, func(t *domain.Task) error {
		if idx < 0 || idx >= len(t.Items) {
			return ErrBadIndex
		}
		t.Items[idx].SetFileName(name)
		return nil
	})
}

func (s *Service) SetItemSize(ctx context.Context, taskID string, idx int, total int64) error {
	return s.repo.AtomicUpdate(ctx, taskID, func(t *domain.Task) error {
		if idx < 0 || idx >= len(t.Items) {
			return ErrBadIndex
		}
		t.Items[idx].SetSize(total)
		return nil
	})
}
