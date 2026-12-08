package core

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"time"
)

func (s *Server) operatorAnalytics(q *request) (any, error) {
	if err := s.operator(q); err != nil {
		return nil, err
	}
	base := os.Getenv("WORKER_ANALYTICS_URL")
	if base == "" {
		base = "http://worker:9092/analytics"
	}
	r, err := http.NewRequestWithContext(q.ctx(), "GET", base, nil)
	if err != nil {
		return nil, fail(503, "ANALYTICS_UNAVAILABLE")
	}
	r.Header.Set("X-Demo-Operator-Key", s.cfg.OperatorKey)
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(r)
	if err != nil {
		return nil, fail(503, "ANALYTICS_UNAVAILABLE")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, fail(503, "ANALYTICS_UNAVAILABLE")
	}
	var result object
	if err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result); err != nil {
		return nil, fail(503, "ANALYTICS_UNAVAILABLE")
	}
	return result, nil
}
