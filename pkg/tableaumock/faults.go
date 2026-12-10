package tableaumock

import (
	"net/http"
	"strconv"
	"time"
)

type Fault struct {
	Method  string
	Path    string
	Status  int
	Code    string
	Summary string
	Detail  string
	Header  http.Header
	Times   int
	After   int
	Delay   time.Duration
}

type faultState struct {
	fault   Fault
	seen    int
	applied int
}

func (s *Server) InjectFault(f Fault) {
	if f.Status == 0 {
		f.Status = http.StatusInternalServerError
	}
	if f.Code == "" {
		f.Code = strconv.Itoa(f.Status) + "000"
	}
	if f.Summary == "" {
		f.Summary = http.StatusText(f.Status)
	}
	if f.Detail == "" {
		f.Detail = "Injected fault."
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faults = append(s.faults, &faultState{fault: f})
}

func (s *Server) ClearFaults() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faults = nil
}

func (s *Server) FailNext(n, status int) {
	s.InjectFault(Fault{Status: status, Times: n})
}

func (s *Server) RateLimit(method, path string, times int, retryAfter time.Duration) {
	header := http.Header{}
	header.Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
	s.InjectFault(Fault{
		Method:  method,
		Path:    path,
		Status:  http.StatusTooManyRequests,
		Code:    "429000",
		Summary: "Too Many Requests",
		Detail:  "Rate limit exceeded.",
		Header:  header,
		Times:   times,
	})
}

func (s *Server) applyFault(w http.ResponseWriter, method, rel string) bool {
	s.mu.Lock()
	var hit *Fault
	for _, st := range s.faults {
		f := st.fault
		if f.Method != "" && f.Method != method {
			continue
		}
		if _, ok := matchPattern(f.Path, rel); !ok {
			continue
		}
		st.seen++
		if st.seen <= f.After {
			continue
		}
		if f.Times > 0 && st.applied >= f.Times {
			continue
		}
		st.applied++
		hit = &f
		break
	}
	s.mu.Unlock()
	if hit == nil {
		return false
	}
	if hit.Delay > 0 {
		time.Sleep(hit.Delay)
	}
	writeAPIError(w, &APIError{Status: hit.Status, Code: hit.Code, Summary: hit.Summary, Detail: hit.Detail}, hit.Header)
	return true
}
