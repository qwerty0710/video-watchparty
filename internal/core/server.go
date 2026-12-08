package core

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"

	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/adithya/watchparty/internal/db"
	"github.com/adithya/watchparty/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/trace"
)

type Config struct {
	Secret, Origin, OperatorKey string
	Demo                        bool
}
type Server struct {
	pool *pgxpool.Pool
	cfg  Config
}

func New(pool *pgxpool.Pool, cfg Config) *Server { return &Server{pool: pool, cfg: cfg} }

type object = map[string]any
type failure struct {
	Status        int
	Code, Message string
	Commit        bool
	CurrentEpoch  int64
}

func (e *failure) Error() string { return e.Code }
func fail(status int, code string) error {
	return &failure{Status: status, Code: code, Message: strings.ReplaceAll(strings.ToLower(code), "_", " ")}
}

type account struct {
	ID, Name, Email string
	PremiumUntil    *time.Time
	Version         int64
}
type request struct {
	tx        pgx.Tx
	r         *http.Request
	account   account
	now       time.Time
	body      json.RawMessage
	requestID string
}
type endpoint func(*request) (any, error)

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(telemetry.Middleware("core"))
	r.Get("/health/live", func(w http.ResponseWriter, r *http.Request) { write(w, 200, object{"status": "ok"}) })
	r.Get("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		if e := s.pool.Ping(r.Context()); e != nil {
			write(w, 503, object{"status": "unavailable"})
			return
		}
		write(w, 200, object{"status": "ready"})
	})
	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/email/start", s.wrap(false, 202, s.startEmail))
		r.Post("/auth/email/verify", s.wrap(false, 200, s.verifyEmail))
		r.Get("/me", s.wrap(true, 200, s.me))
		r.Get("/me/parties", s.wrap(true, 200, s.listMyParties))
		r.Get("/parties/{id}/invitations", s.wrap(true, 200, s.listInvitations))
		r.Post("/auth/logout", s.wrap(true, 204, s.logout))
		r.Get("/catalog", s.wrap(true, 200, s.catalog))
		r.Post("/parties", s.wrap(true, 201, s.createParty))
		r.Get("/parties/{id}", s.wrap(true, 200, s.getParty))
		r.Post("/parties/{id}/cancel", s.wrap(true, 200, s.finishParty))
		r.Post("/parties/{id}/end", s.wrap(true, 200, s.finishParty))
		r.Post("/invitations/redeem", s.wrap(true, 200, s.redeem))
		r.Post("/parties/{id}/invitations/{inviteId}/reissue", s.wrap(true, 202, s.reissue))
		r.Post("/parties/{id}/admissions", s.wrap(true, 200, s.admit))
		r.Post("/parties/{id}/device/transfer", s.wrap(true, 200, s.transfer))
		r.Post("/parties/{id}/leave", s.wrap(true, 204, s.leave))
		r.Get("/parties/{id}/snapshot", s.wrap(true, 200, s.getSnapshot))
		r.Get("/quota", s.wrap(true, 200, s.getQuota))
		r.Post("/playback-sessions", s.wrap(true, 200, s.openSession))
		r.Post("/playback-sessions/{id}/intervals", s.wrap(true, 200, s.ingest))
		r.Post("/parties/{id}/permits", s.wrap(true, 200, s.reserve))
		r.Post("/permits/{id}/settle", s.wrap(true, 200, s.ingest))
		r.Get("/parties/{id}/chat", s.wrap(true, 200, s.chatHistory))
		r.Post("/demo/purchases", s.wrap(true, 200, s.purchase))
		r.Get("/demo/operator/analytics", s.wrap(false, 200, s.operatorAnalytics))
		r.Get("/demo/operator/state", s.wrap(false, 200, s.operatorState))
		r.Post("/demo/operator/clock/advance", s.wrap(false, 200, s.advanceClock))
		r.Post("/demo/operator/scenario", s.wrap(false, 200, s.seedDemo))
		r.Post("/demo/operator/sessions/new", s.wrap(false, 200, s.operatorSession))
		r.Post("/demo/operator/faults", s.wrap(false, 200, s.operatorFault))
		r.Post("/demo/operator/entitlement", s.wrap(false, 200, s.operatorEntitlement))
		r.Post("/demo/operator/quota/fixture", s.wrap(false, 200, s.operatorQuotaFixture))
		r.Post("/demo/operator/workers/run", s.wrap(false, 200, s.operatorRunWorker))
	})
	r.Post("/internal/command", s.wrap(true, 200, s.command))
	r.Get("/internal/faults", s.wrap(false, 200, s.internalFaults))
	r.Get("/internal/media-authorize", s.wrap(true, 200, s.mediaAuthorize))
	return r
}
func write(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if status != 204 {
		json.NewEncoder(w).Encode(data)
	}
}
func (s *Server) wrap(auth bool, status int, fn endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/demo/operator") {
			w.Header().Set("Cache-Control", "no-store")
		}
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" {
			requestID = randomToken(16)
		}
		w.Header().Set("X-Request-ID", requestID)
		if r.Method != "GET" && r.Header.Get("Origin") != "" && r.Header.Get("Origin") != s.cfg.Origin {
			s.writeError(w, fail(403, "INVALID_ORIGIN"), requestID)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
		if err != nil {
			s.writeError(w, fail(400, "INVALID_INPUT"), requestID)
			return
		}
		if len(body) == 0 {
			body = []byte(`{}`)
		}
		for attempt := 0; attempt < 24; attempt++ {
			tx, e := s.pool.BeginTx(r.Context(), pgx.TxOptions{IsoLevel: pgx.Serializable})
			if e != nil {
				s.writeError(w, fail(503, "AUTHORITY_UNAVAILABLE"), requestID)
				return
			}
			q := &request{tx: tx, r: r, body: body, requestID: requestID}
			e = tx.QueryRow(r.Context(), `SELECT app_now()`).Scan(&q.now)
			if e == nil && auth {
				q.account, e = s.authenticate(q)
			}
			var result any
			if e == nil {
				result, e = fn(q)
			}
			var f *failure
			commit := e == nil || (errors.As(e, &f) && f.Commit)
			if commit {
				ce := tx.Commit(r.Context())
				if ce != nil {
					e = ce
				}
			} else {
				tx.Rollback(r.Context())
			}
			var pe *pgconn.PgError
			if errors.As(e, &pe) && (pe.Code == "40001" || pe.Code == "40P01" || pe.Code == "23505" && pe.ConstraintName == "one_open_playback_segment") {
				time.Sleep(time.Duration(2+attempt*2) * time.Millisecond)
				continue
			}
			if e != nil {
				if errors.As(e, &pe) {
					slog.Error("core transaction rejected", "requestId", requestID, "route", chi.RouteContext(r.Context()).RoutePattern(), "dbCode", pe.Code)
				}
				s.writeError(w, e, requestID)
				return
			}
			if m, ok := result.(object); ok {
				if cookie, ok := m["_cookie"].(*http.Cookie); ok {
					http.SetCookie(w, cookie)
					delete(m, "_cookie")
				}
			}
			write(w, status, result)
			return
		}
		s.writeError(w, fail(503, "AUTHORITY_UNAVAILABLE"), requestID)
	}
}
func (s *Server) writeError(w http.ResponseWriter, e error, id string) {
	var f *failure
	if !errors.As(e, &f) {
		f = &failure{Status: 503, Code: "AUTHORITY_UNAVAILABLE", Message: "authority temporarily unavailable"}
	}
	body := object{"code": f.Code, "message": f.Message, "requestId": id, "retryable": f.Status >= 500 || f.Status == 429}
	if f.CurrentEpoch > 0 {
		body["currentEpoch"] = f.CurrentEpoch
	}
	write(w, f.Status, object{"error": body})
}
func decode(q *request, out any) error {
	d := json.NewDecoder(strings.NewReader(string(q.body)))
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		return fail(400, "INVALID_INPUT")
	}
	if d.Decode(new(any)) != io.EOF {
		return fail(400, "INVALID_INPUT")
	}
	return nil
}
func randomToken(n int) string {
	b := make([]byte, n)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func digest(v any) string {
	b, _ := json.Marshal(v)
	d := sha256.Sum256(b)
	return hex.EncodeToString(d[:])
}
func (s *Server) hash(purpose, value string) string {
	h := hmac.New(sha256.New, []byte(s.cfg.Secret+":"+purpose))
	h.Write([]byte(value))
	return hex.EncodeToString(h.Sum(nil))
}
func canonicalEmail(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	parsed, e := mail.ParseAddress(value)
	if e != nil || parsed.Address != value || len(value) > 254 || !strings.Contains(value, ".") {
		return "", fail(400, "INVALID_INPUT")
	}
	return value, nil
}
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
func overlapMs(a, b, c, d time.Time) int64 {
	start := maxTime(a, c)
	end := minTime(b, d)
	if !end.After(start) {
		return 0
	}
	return end.Sub(start).Milliseconds()
}
func (q *request) ctx() context.Context { return q.r.Context() }
func (q *request) exec(sql string, args ...any) error {
	_, e := q.tx.Exec(q.ctx(), sql, args...)
	return e
}
func (q *request) uuid() string {
	var id string
	if e := q.tx.QueryRow(q.ctx(), `SELECT gen_random_uuid()::text`).Scan(&id); e != nil {
		return ""
	}
	return id
}
func (s *Server) idempotent(q *request, scope string, fn func() (any, error)) (any, error) {
	key := q.r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		return nil, fail(400, "INVALID_INPUT")
	}
	return s.once(q, scope, key, q.body, fn)
}
func (s *Server) once(q *request, scope, key string, input any, fn func() (any, error)) (any, error) {
	if key == "" || len(key) > 128 {
		return nil, fail(400, "INVALID_INPUT")
	}
	if e := q.exec(`SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, q.account.ID+scope+key); e != nil {
		return nil, e
	}
	hash := digest(input)
	var old string
	var result []byte
	e := q.tx.QueryRow(q.ctx(), `SELECT request_hash,result_reference FROM idempotency_keys WHERE account_id=$1 AND scope=$2 AND key=$3`, q.account.ID, scope, key).Scan(&old, &result)
	if e == nil {
		if old != hash {
			return nil, fail(409, "IDEMPOTENCY_CONFLICT")
		}
		var stored struct {
			Ciphertext []byte `json:"ciphertext"`
		}
		if e = json.Unmarshal(result, &stored); e != nil {
			return nil, e
		}
		plain, e := db.DecryptNotification(stored.Ciphertext, s.cfg.Secret)
		if e != nil {
			return nil, e
		}
		var m any
		if e = json.Unmarshal(plain, &m); e != nil {
			return nil, e
		}
		return m, nil
	}
	if e != pgx.ErrNoRows {
		return nil, e
	}
	value, e := fn()
	if e != nil {
		return nil, e
	}
	cacheValue := value
	if strings.HasSuffix(scope, ":chat.send") {
		if m, ok := value.(object); ok {
			cacheValue = object{"result": m["result"], "events": []object{}}
		}
	}
	plain, e := json.Marshal(cacheValue)
	if e != nil {
		return nil, e
	}
	cipher, e := db.EncryptNotification(plain, s.cfg.Secret)
	if e != nil {
		return nil, e
	}
	data := mustJSON(object{"ciphertext": cipher})
	e = q.exec(`INSERT INTO idempotency_keys(account_id,scope,key,request_hash,result_reference,created_at,expires_at) VALUES($1,$2,$3,$4,$5,$6,$6::timestamptz+interval '24 hours')`, q.account.ID, scope, key, hash, data, q.now)
	return value, e
}
func (s *Server) outbox(q *request, kind, aggregate string, payload any) error {
	b, e := json.Marshal(payload)
	if e != nil {
		return e
	}
	traceID := ""
	if span := trace.SpanContextFromContext(q.ctx()); span.IsValid() {
		traceID = span.TraceID().String()
	}
	return q.exec(`INSERT INTO outbox_events(kind,aggregate_id,occurred_at,payload,expires_at,request_id,trace_id) VALUES($1,$2,$3,$4,$3::timestamptz+interval '30 days',NULLIF($5,''),NULLIF($6,''))`, kind, aggregate, q.now, b, q.requestID, traceID)
}
func (s *Server) event(q *request, partyID, kind string, payload any) (object, error) {
	id := q.uuid()
	v := object{"v": 1, "type": kind, "eventId": id, "partyId": partyID, "serverTime": q.now, "payload": payload}
	b, _ := json.Marshal(v)
	e := q.exec(`INSERT INTO room_events(event_id,party_id,envelope,occurred_at,expires_at) VALUES($1,$2,$3,$4,(SELECT LEAST(expires_at,$4::timestamptz+interval '24 hours') FROM parties WHERE id=$2))`, id, partyID, b, q.now)
	return v, e
}
func (s *Server) catalog(q *request) (any, error) { return object{"items": catalogItems}, nil }

type content struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Kind     string `json:"kind"`
	Duration int64  `json:"durationMs"`
	URL      string `json:"url"`
}

var catalogItems = []content{{"sample-vod-1", "Signal One", "VOD", 120000, "/media/sample-vod-1/index.m3u8"}, {"sample-vod-2", "Signal Two", "VOD", 180000, "/media/sample-vod-2/index.m3u8"}, {"sample-live-1", "Live Test Signal", "LIVE", 120000, "/media/sample-live-1/index.m3u8"}}

func findContent(id string) (content, bool) {
	for _, v := range catalogItems {
		if v.ID == id {
			return v, true
		}
	}
	return content{}, false
}
func validPosition(id string, pos int64) bool {
	c, ok := findContent(id)
	return ok && pos >= 0 && (c.Kind == "LIVE" && pos <= 86520000 || c.Kind == "VOD" && pos <= c.Duration)
}
