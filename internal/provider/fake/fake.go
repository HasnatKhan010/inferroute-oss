// Package fake provides a deterministic scripted upstream used only by tests.
// Production wiring never imports or registers it.
package fake

import (
	"io"
	"net/http"
	"sync"
)

// Step describes one upstream interaction. Wait blocks without sleeping until
// the test releases it; Abort simulates a connection reset; Body may deliberately
// contain malformed provider JSON.
type Step struct {
	Wait    <-chan struct{}
	Reached chan<- struct{}
	Header  http.Header
	Body    []byte
	Status  int
	Abort   bool
}

// Request is a captured upstream request. Test fixtures must never contain real credentials.
type Request struct {
	Method string
	Path   string
	Header http.Header
	Body   []byte
}

// Provider is a concurrency-safe scripted HTTP upstream.
type Provider struct {
	mu       sync.Mutex
	steps    []Step
	requests []Request
}

// New returns a fake with an independent copy of its script.
func New(steps ...Step) *Provider {
	return &Provider{steps: append([]Step(nil), steps...)}
}

// ServeHTTP consumes exactly one scripted step per request.
func (p *Provider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "fake provider could not read request", http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	p.requests = append(p.requests, Request{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: body})
	if len(p.steps) == 0 {
		p.mu.Unlock()
		http.Error(w, "fake provider script exhausted", http.StatusInternalServerError)
		return
	}
	step := p.steps[0]
	p.steps = p.steps[1:]
	p.mu.Unlock()

	if step.Reached != nil {
		select {
		case step.Reached <- struct{}{}:
		case <-r.Context().Done():
			return
		}
	}
	if step.Wait != nil {
		select {
		case <-step.Wait:
		case <-r.Context().Done():
			return
		}
	}
	if step.Abort {
		panic(http.ErrAbortHandler)
	}
	for name, values := range step.Header {
		for _, value := range values {
			w.Header().Add(name, value)
		}
	}
	status := step.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	if _, err := w.Write(step.Body); err != nil {
		return
	}
}

// Requests returns a deep copy of captured requests.
func (p *Provider) Requests() []Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	requests := make([]Request, len(p.requests))
	for i, request := range p.requests {
		requests[i] = Request{
			Method: request.Method, Path: request.Path, Header: request.Header.Clone(), Body: append([]byte(nil), request.Body...),
		}
	}
	return requests
}
