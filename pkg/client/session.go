package client

import (
	"context"
	"sync"
)

const codeSessionInvalid = "401002"

var sessionLossCodes = map[string]struct{}{
	codeSessionInvalid: {},
}

func isSessionLossCode(code string) bool {
	_, ok := sessionLossCodes[code]
	return ok
}

type loginFunc func(ctx context.Context) (*Credentials, error)

type session struct {
	mu         sync.RWMutex
	token      string
	generation uint64
}

func newSession(token string) *session {
	return &session{token: token, generation: 1}
}

func (s *session) snapshot() (string, uint64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.token, s.generation
}

func (s *session) renew(ctx context.Context, failedGeneration uint64, login loginFunc) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.generation != failedGeneration {
		return false, nil
	}

	credentials, err := login(ctx)
	if err != nil {
		return false, err
	}

	s.token = credentials.Token
	s.generation++
	return true, nil
}
