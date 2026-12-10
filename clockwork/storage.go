package clockwork

import (
	"slices"
	"strings"
	"sync"
)

type storedRequest struct {
	id   string
	body []byte
}

// storage keeps the last len(ring) recorded requests as encoded JSON, so its
// memory stays bounded however many requests the application serves.
type storage struct {
	mu   sync.Mutex
	ring []storedRequest
	next int
}

func newStorage(limit int) *storage {
	return &storage{ring: make([]storedRequest, limit)}
}

func (s *storage) add(id string, body []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ring[s.next] = storedRequest{id: id, body: body}
	s.next = (s.next + 1) % len(s.ring)
}

func (s *storage) find(id string) ([]byte, bool) {
	for _, request := range s.sorted() {
		if request.id == id {
			return request.body, true
		}
	}

	return nil, false
}

func (s *storage) latest() ([]byte, bool) {
	requests := s.sorted()
	if len(requests) == 0 {
		return nil, false
	}

	return requests[len(requests)-1].body, true
}

func (s *storage) after(id string, count int) [][]byte {
	requests := s.sorted()
	first, _ := slices.BinarySearchFunc(requests, id, compareID)
	if first < len(requests) && requests[first].id == id {
		first++
	}

	return bodies(requests[first:min(first+count, len(requests))])
}

func (s *storage) before(id string, count int) [][]byte {
	requests := s.sorted()
	end, _ := slices.BinarySearchFunc(requests, id, compareID)

	return bodies(requests[max(end-count, 0):end])
}

func (s *storage) sorted() []storedRequest {
	s.mu.Lock()
	requests := make([]storedRequest, 0, len(s.ring))
	for _, request := range s.ring {
		if request.id != "" {
			requests = append(requests, request)
		}
	}
	s.mu.Unlock()

	slices.SortFunc(requests, func(a, b storedRequest) int { return strings.Compare(a.id, b.id) })

	return requests
}

func compareID(request storedRequest, id string) int {
	return strings.Compare(request.id, id)
}

func bodies(requests []storedRequest) [][]byte {
	all := make([][]byte, len(requests))
	for i, request := range requests {
		all[i] = request.body
	}

	return all
}
