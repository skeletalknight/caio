package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// A phone sends a request again if it gets no answer. What changes something must then not be carried out twice.

// result is the answer to a request that must not be carried out twice.
type result struct {
	done chan struct{}
	code int
	body any
}

// boot tells one run of the program from the next.
func (s *server) boot() string { return strconv.FormatInt(s.started.UnixNano(), 36) }

// onlyOnce carries out a request, or waits for the answer if the phone has sent it before and did not get one.
func (s *server) onlyOnce(w http.ResponseWriter, id string, do func() (int, any)) {
	if id == "" || len(id) > 64 {
		fail(w, http.StatusBadRequest, errors.New("bad request"))
		return
	}
	if boot, _, ok := strings.Cut(id, "."); ok && boot != s.boot() { // whether it has been carried out before is forgotten
		fail(w, http.StatusConflict, errors.New("the program has started again"))
		return
	}
	s.onceMu.Lock()
	res := s.once[id]
	first := res == nil
	if first {
		res = &result{done: make(chan struct{})}
		s.once[id] = res
		if s.order = append(s.order, id); len(s.order) > 200 {
			delete(s.once, s.order[0])
			s.order = s.order[1:]
		}
	}
	s.onceMu.Unlock()
	if first {
		res.code, res.body = do()
		close(res.done)
	}
	<-res.done
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(res.code)
	_ = json.NewEncoder(w).Encode(res.body)
}
