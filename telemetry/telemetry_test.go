package telemetry

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

var uuidV4Regex = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestGenerateInstallationID_UUIDv4FormatAndUniqueness(t *testing.T) {
	seen := make(map[string]bool, 16)
	for i := 0; i < 16; i++ {
		id := GenerateInstallationID()
		if !uuidV4Regex.MatchString(id) {
			t.Fatalf("unexpected UUIDv4 format: %q", id)
		}
		if seen[id] {
			t.Fatalf("duplicate UUID generated: %q", id)
		}
		seen[id] = true
	}
}

func TestReporter_SendEventPayloadPrivacyAndParams(t *testing.T) {
	var (
		gotMethod string
		gotMID    string
		gotSecret string
		gotBody   []byte
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotMID = r.URL.Query().Get("measurement_id")
		gotSecret = r.URL.Query().Get("api_secret")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	id := GenerateInstallationID()
	r := &Reporter{
		endpoint:       srv.URL,
		measurementID:  "G-TEST1234",
		apiSecret:      "sec-xyz",
		installationID: id,
		sessionID:      1766000000,
		httpClient:     srv.Client(),
	}

	if err := r.sendEvent(context.Background(), "app_startup"); err != nil {
		t.Fatalf("sendEvent failed: %v", err)
	}
	if gotMethod != http.MethodPost {
		t.Fatalf("expected POST, got %s", gotMethod)
	}
	if gotMID != "G-TEST1234" || gotSecret != "sec-xyz" {
		t.Fatalf("unexpected query params: measurement_id=%q api_secret=%q", gotMID, gotSecret)
	}

	var decoded map[string]any
	if err := json.Unmarshal(gotBody, &decoded); err != nil {
		t.Fatalf("invalid json payload: %v", err)
	}
	if decoded["client_id"] != id {
		t.Fatalf("client_id = %v, want %s", decoded["client_id"], id)
	}
	events, ok := decoded["events"].([]any)
	if !ok || len(events) != 1 {
		t.Fatalf("expected 1 event, got %+v", decoded["events"])
	}
	ev := events[0].(map[string]any)
	if ev["name"] != "app_startup" {
		t.Fatalf("event name = %v, want app_startup", ev["name"])
	}
	params := ev["params"].(map[string]any)
	if params["installation_id"] != id {
		t.Fatalf("params.installation_id = %v, want %s", params["installation_id"], id)
	}
	if params["os_arch"] != runtime.GOOS+"/"+runtime.GOARCH {
		t.Fatalf("params.os_arch = %v, want %s/%s", params["os_arch"], runtime.GOOS, runtime.GOARCH)
	}
	if params["engagement_time_msec"] != float64(1) {
		t.Fatalf("params.engagement_time_msec = %v, want 1", params["engagement_time_msec"])
	}
	if params["session_id"] != float64(1766000000) {
		t.Fatalf("params.session_id = %v, want 1766000000", params["session_id"])
	}
	if len(params) != 4 {
		t.Fatalf("unexpected extra params (privacy check failed): %+v", params)
	}
}

func TestStart_DisabledDoesNotSend(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Should return immediately without making any network requests.
	Start(ctx, false, GenerateInstallationID())
	time.Sleep(30 * time.Millisecond)
	if hits.Load() != 0 {
		t.Fatalf("expected 0 requests when disabled, got %d", hits.Load())
	}
}
