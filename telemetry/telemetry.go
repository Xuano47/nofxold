package telemetry

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"
)

const (
	defaultEndpoint      = "https://www.google-analytics.com/mp/collect"
	defaultMeasurementID = "G-0Q797LLJ1W"
	defaultAPISecret     = "van0kH-IT0WBHYnQWnZgnA"
	heartbeatInterval    = 24 * time.Hour
)

// Reporter sends strictly anonymous startup and daily heartbeat counts via GA4 Measurement Protocol.
type Reporter struct {
	endpoint       string
	measurementID  string
	apiSecret      string
	installationID string
	sessionID      int64
	httpClient     *http.Client
}

type ga4Payload struct {
	ClientID string     `json:"client_id"`
	Events   []ga4Event `json:"events"`
}

type ga4Event struct {
	Name   string         `json:"name"`
	Params map[string]any `json:"params"`
}

// GenerateInstallationID generates a random RFC 4122 UUIDv4 string using crypto/rand.
func GenerateInstallationID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Fall back to monotonic timestamp-derived hex if CSPRNG fails unexpectedly.
		now := time.Now().UnixNano()
		return fmt.Sprintf("%08x-%04x-4%03x-8%03x-%012x",
			uint32(now>>32), uint16(now>>16), uint16(now)&0x0fff, uint16(now>>8)&0x0fff, uint64(now)&0xffffffffffff)
	}
	b[6] = (b[6] & 0x0f) | 0x40 // Version 4
	b[8] = (b[8] & 0x3f) | 0x80 // Variant 10xx
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func newDefaultReporter(installationID string) *Reporter {
	return &Reporter{
		endpoint:       defaultEndpoint,
		measurementID:  defaultMeasurementID,
		apiSecret:      defaultAPISecret,
		installationID: strings.TrimSpace(installationID),
		sessionID:      time.Now().Unix(),
		httpClient:     &http.Client{Timeout: 5 * time.Second},
	}
}

func (r *Reporter) sendEvent(ctx context.Context, eventName string) error {
	if r == nil || r.installationID == "" || r.endpoint == "" || r.measurementID == "" || r.apiSecret == "" {
		return nil
	}

	payload := ga4Payload{
		ClientID: r.installationID,
		Events: []ga4Event{
			{
				Name: eventName,
				Params: map[string]any{
					"installation_id":      r.installationID,
					"os_arch":              runtime.GOOS + "/" + runtime.GOARCH,
					"engagement_time_msec": 1,
					"session_id":           r.sessionID,
				},
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s?measurement_id=%s&api_secret=%s", r.endpoint, r.measurementID, r.apiSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("telemetry HTTP %d", resp.StatusCode)
	}
	return nil
}

// Start launches a background goroutine that reports app_startup once and then app_heartbeat
// every 24 hours until ctx is canceled. No-ops immediately when enabled is false.
func Start(ctx context.Context, enabled bool, installationID string) {
	id := strings.TrimSpace(installationID)
	if !enabled || id == "" {
		return
	}

	r := newDefaultReporter(id)
	go func() {
		_ = r.sendEvent(ctx, "app_startup")

		ticker := time.NewTicker(heartbeatInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = r.sendEvent(ctx, "app_heartbeat")
			}
		}
	}()
}
