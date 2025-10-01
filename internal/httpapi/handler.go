package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"app/internal/domain"
	"app/internal/usecase"
)

type Server struct {
	svc  *usecase.Service
	addr string
	srv  *http.Server
}

func New(addr string, svc *usecase.Service) *Server {
	return &Server{addr: addr, svc: svc}
}

func (s *Server) Start() error {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /tasks", s.handleCreateTask)
	mux.HandleFunc("GET /tasks", s.handleListTasks)
	mux.HandleFunc("GET /tasks/", s.handleGetTask)

	s.srv = &http.Server{
		Addr:         s.addr,
		Handler:      withJSON(mux),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  90 * time.Second,
	}
	return s.srv.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	if s.srv == nil {
		return nil
	}
	return s.srv.Shutdown(ctx)
}

type createTaskReq struct {
	URLs []string `json:"urls"`
}

type createTaskResp struct {
	TaskID string `json:"task_id"`
}

type taskItemDTO struct {
	URL        string            `json:"url"`
	FileName   string            `json:"file_name,omitempty"`
	Status     domain.ItemStatus `json:"status"`
	Downloaded int64             `json:"downloaded"`
	Size       int64             `json:"size"`
	Err        string            `json:"err,omitempty"`
}

type taskResp struct {
	ID        string            `json:"id"`
	CreatedAt time.Time         `json:"created_at"`
	Status    domain.TaskStatus `json:"status"`
	Total     int               `json:"total"`
	Done      int               `json:"done"`
	Failed    int               `json:"failed"`
	Items     []taskItemDTO     `json:"items"`
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var req createTaskReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.URLs) == 0 {
		writeErr(w, http.StatusBadRequest, "invalid body: need {\"urls\":[...]}")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	id, err := s.svc.CreateTask(ctx, req.URLs)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, createTaskResp{TaskID: id})
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/tasks/")
	if id == "" {
		writeErr(w, http.StatusBadRequest, "missing id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	t, err := s.svc.GetTask(ctx, id)
	if err != nil {
		writeStatusByErr(w, err)
		return
	}
	total, done, failed := t.Progress()
	resp := taskResp{
		ID:        t.ID,
		CreatedAt: t.CreatedAt,
		Status:    t.Status(),
		Total:     total,
		Done:      done,
		Failed:    failed,
		Items:     make([]taskItemDTO, 0, len(t.Items)),
	}
	for _, it := range t.Items {
		resp.Items = append(resp.Items, taskItemDTO{
			URL:        it.URL,
			FileName:   it.FileName,
			Status:     it.Status,
			Downloaded: it.Downloaded,
			Size:       it.Size,
			Err:        it.Err,
		})
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	list, err := s.svc.ListTasks(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	type lite struct {
		ID        string            `json:"id"`
		CreatedAt time.Time         `json:"created_at"`
		Status    domain.TaskStatus `json:"status"`
		Total     int               `json:"total"`
		Done      int               `json:"done"`
		Failed    int               `json:"failed"`
	}
	out := make([]lite, 0, len(list))
	for _, t := range list {
		total, done, failed := t.Progress()
		out = append(out, lite{
			ID:        t.ID,
			CreatedAt: t.CreatedAt,
			Status:    t.Status(),
			Total:     total,
			Done:      done,
			Failed:    failed,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeStatusByErr(w http.ResponseWriter, err error) {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		writeErr(w, http.StatusGatewayTimeout, err.Error())
		return
	}
	writeErr(w, http.StatusInternalServerError, err.Error())
}

func withJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		next.ServeHTTP(w, r)
	})
}
