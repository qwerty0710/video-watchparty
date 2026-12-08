package worker

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkerControlRejectsMissingKeyAndUnknownJob(t *testing.T) {
	w := &Worker{cfg: Config{OperatorKey: "test-key"}}
	for _, tc := range []struct {
		key, body string
		status    int
	}{{"", `{"worker":"outbox"}`, 403}, {"test-key", `{"worker":"unknown"}`, 400}, {"test-key", `{"worker":"outbox","sql":"SELECT 1"}`, 400}} {
		request := httptest.NewRequest("POST", "/run", strings.NewReader(tc.body))
		request.Header.Set("X-Demo-Operator-Key", tc.key)
		response := httptest.NewRecorder()
		w.controlHandler().ServeHTTP(response, request)
		if response.Code != tc.status {
			t.Fatalf("control status %d want %d", response.Code, tc.status)
		}
	}
}
