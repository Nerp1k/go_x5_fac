package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// До реализации health этот тест должен быть красным.
func TestHealth(t *testing.T) {
	h := newRouter(NewStore())
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("Content-Type=%q", rec.Header().Get("Content-Type"))
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ok" {
		t.Fatalf("status in body=%q", body.Status)
	}
}

func hwRequest(t *testing.T, h http.Handler, method, path, body, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func hwDecodeJSON(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	return value
}

func TestCreateAndGetOrder(t *testing.T) {
	store := NewStore()
	h := newRouter(store)

	rec := hwRequest(t, h, http.MethodPost, "/orders", `{"customer":"  Анна  "}`, "application/json; charset=utf-8")
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type=%q", got)
	}
	if got := rec.Header().Get("Location"); got != "/orders/1" {
		t.Fatalf("Location=%q, want /orders/1", got)
	}

	created := hwDecodeJSON(t, rec)
	if created["id"] != float64(1) {
		t.Fatalf("id=%v, want 1", created["id"])
	}
	if created["customer"] != "Анна" {
		t.Fatalf("customer=%v, want Анна", created["customer"])
	}
	if created["status"] != "new" {
		t.Fatalf("status=%v, want new", created["status"])
	}

	// A second order must receive a different ID.
	rec = hwRequest(t, h, http.MethodPost, "/orders", `{"customer":"Борис"}`, "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("second create status=%d, want 201", rec.Code)
	}
	second := hwDecodeJSON(t, rec)
	if second["id"] == created["id"] {
		t.Fatalf("second id=%v, want different from %v", second["id"], created["id"])
	}

	// A stored order can be read back.
	rec = hwRequest(t, h, http.MethodGet, "/orders/1", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status=%d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("get Content-Type=%q", got)
	}
	got := hwDecodeJSON(t, rec)
	if got["id"] != float64(1) || got["customer"] != "Анна" || got["status"] != "new" {
		t.Fatalf("unexpected order: %v", got)
	}
}

func TestCreateOrderRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		contentType string
		wantStatus  int
	}{
		{"empty body", "", "application/json", http.StatusBadRequest},
		{"whitespace body", " \n\t", "application/json", http.StatusBadRequest},
		{"broken json", `{"customer":`, "application/json", http.StatusBadRequest},
		{"wrong customer type", `{"customer":123}`, "application/json", http.StatusBadRequest},
		{"empty name", `{"customer":"   "}`, "application/json", http.StatusBadRequest},
		{"missing customer", `{}`, "application/json", http.StatusBadRequest},
		{"unknown field", `{"customer":"Анна","status":"paid"}`, "application/json", http.StatusBadRequest},
		{"client supplied id", `{"id":7,"customer":"Анна"}`, "application/json", http.StatusBadRequest},
		{"second json value", `{"customer":"Анна"}{"customer":"Борис"}`, "application/json", http.StatusBadRequest},
		{"trailing garbage", `{"customer":"Анна"} x`, "application/json", http.StatusBadRequest},
		{"missing content type", `{"customer":"Анна"}`, "", http.StatusUnsupportedMediaType},
		{"wrong content type", `{"customer":"Анна"}`, "text/plain", http.StatusUnsupportedMediaType},
		{"too large", `{"customer":"` + strings.Repeat("a", maxBodyBytes) + `"}`, "application/json", http.StatusRequestEntityTooLarge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := NewStore()
			h := newRouter(store)

			rec := hwRequest(t, h, http.MethodPost, "/orders", tt.body, tt.contentType)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status=%d, want %d; body=%s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type=%q", got)
			}
			body := hwDecodeJSON(t, rec)
			if msg, _ := body["error"].(string); msg == "" {
				t.Fatalf("error message is empty: %v", body)
			}
			if _, ok := store.ByID(1); ok {
				t.Fatal("invalid request created an order")
			}
		})
	}
}

func TestCreateOrderAllowsTrailingWhitespace(t *testing.T) {
	store := NewStore()
	h := newRouter(store)
	rec := hwRequest(t, h, http.MethodPost, "/orders", "{\"customer\":\"Анна\"} \n\t", "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d, want 201; body=%s", rec.Code, rec.Body.String())
	}
}

func TestGetOrderErrors(t *testing.T) {
	h := newRouter(NewStore())

	rec := hwRequest(t, h, http.MethodGet, "/orders/42", "", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown order status=%d, want 404; body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type=%q", got)
	}
	if body := hwDecodeJSON(t, rec); body["error"] == nil {
		t.Fatalf("missing error: %v", body)
	}

	for _, id := range []string{"abc", "0", "-1", "1.5", "999999999999999999999999999999"} {
		t.Run(id, func(t *testing.T) {
			rec := hwRequest(t, h, http.MethodGet, "/orders/"+id, "", "")
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status=%d, want 400; body=%s", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type=%q", got)
			}
			if body := hwDecodeJSON(t, rec); body["error"] == nil {
				t.Fatalf("missing error: %v", body)
			}
		})
	}
}

func TestRequestIDContextAndHeader(t *testing.T) {
	h := requestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, requestIDFromContext(r.Context()))
	}))

	first := hwRequest(t, h, http.MethodGet, "/", "", "")
	second := hwRequest(t, h, http.MethodGet, "/", "", "")

	firstID := first.Header().Get("X-Request-ID")
	secondID := second.Header().Get("X-Request-ID")
	if firstID == "" || first.Body.String() != firstID {
		t.Fatalf("context id=%q, header id=%q", first.Body.String(), firstID)
	}
	if secondID == "" || second.Body.String() != secondID {
		t.Fatalf("context id=%q, header id=%q", second.Body.String(), secondID)
	}
	if firstID == secondID {
		t.Fatalf("request IDs must differ, both are %q", firstID)
	}
}

func TestAccessLogHasRequestIDAndStatus(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	h := newRouter(NewStore())

	okRec := hwRequest(t, h, http.MethodGet, "/health", "", "")
	badRec := hwRequest(t, h, http.MethodPost, "/orders", "", "application/json")

	if okRec.Code != http.StatusOK || badRec.Code != http.StatusBadRequest {
		t.Fatalf("unexpected statuses: health=%d create=%d", okRec.Code, badRec.Code)
	}

	records := hwLogRecords(t, &buf)
	var sawOK, sawBad bool
	for _, record := range records {
		if record["msg"] != "http request" {
			continue
		}
		id, _ := record["request_id"].(string)
		if id == "" {
			t.Fatalf("missing request_id in log: %v", record)
		}
		if _, ok := record["duration_ms"]; !ok {
			t.Fatalf("missing duration_ms in log: %v", record)
		}
		switch record["path"] {
		case "/health":
			sawOK = true
			if record["status"] != float64(http.StatusOK) {
				t.Fatalf("health status in log=%v", record["status"])
			}
			if id != okRec.Header().Get("X-Request-ID") {
				t.Fatalf("health request_id=%q, header=%q", id, okRec.Header().Get("X-Request-ID"))
			}
		case "/orders":
			sawBad = true
			if record["status"] != float64(http.StatusBadRequest) {
				t.Fatalf("create status in log=%v", record["status"])
			}
			if id != badRec.Header().Get("X-Request-ID") {
				t.Fatalf("create request_id=%q, header=%q", id, badRec.Header().Get("X-Request-ID"))
			}
		}
	}
	if !sawOK || !sawBad {
		t.Fatalf("access log records missing: ok=%v bad=%v logs=%v", sawOK, sawBad, records)
	}
}

func TestRecoveryReturnsJSON500AndLogsIt(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	h := withMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))

	rec := hwRequest(t, h, http.MethodGet, "/panic", "", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d, want 500; body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type=%q", got)
	}
	if body := hwDecodeJSON(t, rec); body["error"] != "internal server error" {
		t.Fatalf("unexpected body: %v", body)
	}

	requestID := rec.Header().Get("X-Request-ID")
	records := hwLogRecords(t, &buf)
	var sawAccess, sawPanic bool
	for _, record := range records {
		switch record["msg"] {
		case "http request":
			sawAccess = true
			if record["status"] != float64(http.StatusInternalServerError) {
				t.Fatalf("access log status=%v, want 500", record["status"])
			}
			if record["request_id"] != requestID {
				t.Fatalf("access log request_id=%v, header=%q", record["request_id"], requestID)
			}
		case "panic recovered":
			sawPanic = true
			if record["request_id"] != requestID {
				t.Fatalf("panic log request_id=%v, header=%q", record["request_id"], requestID)
			}
		}
	}
	if !sawAccess || !sawPanic {
		t.Fatalf("missing logs: access=%v panic=%v records=%v", sawAccess, sawPanic, records)
	}
}

func hwLogRecords(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var records []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("decode log line %q: %v", line, err)
		}
		records = append(records, record)
	}
	return records
}
