package pipeline

import (
	"errors"
	"net/http"
	"sync/atomic"
)

// AtomicHTTPHandler keeps a stable route handler while allowing its immutable
// execution plan to be replaced without locking request processing.
type AtomicHTTPHandler struct {
	current atomic.Pointer[HTTPHandler]
}

func NewAtomicHTTPHandler(p *Pipeline, bodyLimit int64) (*AtomicHTTPHandler, error) {
	h := &AtomicHTTPHandler{}
	if err := h.Swap(p, bodyLimit); err != nil {
		return nil, err
	}
	return h, nil
}

func (h *AtomicHTTPHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	current := h.current.Load()
	if current == nil {
		http.Error(w, "route execution plan is unavailable", http.StatusServiceUnavailable)
		return
	}
	current.ServeHTTP(w, r)
}

func (h *AtomicHTTPHandler) Swap(p *Pipeline, bodyLimit int64) error {
	if p == nil {
		return errors.New("pipeline is required")
	}
	if p.Runtime == nil {
		return errors.New("pipeline runtime is required")
	}
	if p.Terminal == nil {
		return errors.New("pipeline terminal is required")
	}
	h.current.Store(&HTTPHandler{Pipeline: p, BodyLimit: bodyLimit})
	return nil
}
