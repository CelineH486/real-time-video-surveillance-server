package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeSystemd struct {
	active  map[string]bool
	started []string
	stopped []string
}

func (f *fakeSystemd) IsActive(unit string) (bool, error) {
	return f.active[unit], nil
}

func (f *fakeSystemd) Start(unit string) error {
	f.active[unit] = true
	f.started = append(f.started, unit)
	return nil
}

func (f *fakeSystemd) Stop(unit string) error {
	f.active[unit] = false
	f.stopped = append(f.stopped, unit)
	return nil
}

func TestRegisterExchangesTokenWritesCredentialsAndScrubsConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "truck-config.env")
	credPath := filepath.Join(dir, "credentials.env")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/device/register" || r.Method != http.MethodPost {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var req map[string]string
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if req["truckId"] != "truck-uuid-1" || req["registrationToken"] != "one-time-reg" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"truckId":     "truck-uuid-1",
			"deviceToken": "formal-secret-device-token-12345",
		})
	}))
	defer srv.Close()

	initialCfg := "TRUCK_ID=truck-uuid-1\nAPI_BASE_URL=" + srv.URL + "\nREGISTRATION_TOKEN=one-time-reg\n"
	if err := os.WriteFile(cfgPath, []byte(initialCfg), 0o600); err != nil {
		t.Fatalf("write cfg: %v", err)
	}

	if err := registerDevice(srv.Client(), cfgPath, credPath); err != nil {
		t.Fatalf("registerDevice error = %v", err)
	}

	credRaw, err := os.ReadFile(credPath)
	if err != nil {
		t.Fatalf("read credentials: %v", err)
	}
	if !strings.Contains(string(credRaw), "DEVICE_TOKEN=formal-secret-device-token-12345") {
		t.Fatalf("credentials.env missing DEVICE_TOKEN: %s", string(credRaw))
	}

	scrubbedCfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read scrubbed cfg: %v", err)
	}
	if strings.Contains(string(scrubbedCfg), "one-time-reg") {
		t.Fatalf("REGISTRATION_TOKEN was not scrubbed from config: %s", string(scrubbedCfg))
	}
}

func TestReconcileOnceStartsStopsAndReportsStates(t *testing.T) {
	var reported []cameraReport
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer dev-token-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/device/trucks/truck-1/desired-state":
			_ = json.NewEncoder(w).Encode(desiredStateResponse{
				TruckID: "truck-1",
				Cameras: []desiredCamera{
					{CameraID: "cam01", DesiredStreamEnabled: false},
					{CameraID: "cam02", DesiredStreamEnabled: true},
				},
			})
		case "/api/device/trucks/truck-1/state":
			var body struct {
				Cameras []cameraReport `json:"cameras"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			reported = body.Cameras
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	sys := &fakeSystemd{active: map[string]bool{
		"camera-agent@cam01.service": true,
		"camera-agent@cam02.service": false,
	}}
	cfg := agentConfig{TruckID: "truck-1", APIBaseURL: srv.URL, DeviceToken: "dev-token-1"}

	if err := reconcileOnce(srv.Client(), cfg, sys); err != nil {
		t.Fatalf("reconcileOnce error = %v", err)
	}
	if sys.active["camera-agent@cam01.service"] {
		t.Errorf("expected cam01 to be stopped")
	}
	if !sys.active["camera-agent@cam02.service"] {
		t.Errorf("expected cam02 to be started")
	}
	if len(reported) != 2 || reported[0].State != "stopped" || reported[1].State != "streaming" {
		t.Fatalf("unexpected reported states: %+v", reported)
	}
}

func TestReconcileOnceStopsAllCamerasOn401Revoked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	sys := &fakeSystemd{active: map[string]bool{
		"camera-agent@cam01.service": true,
		"camera-agent@cam03.service": true,
	}}
	cfg := agentConfig{TruckID: "truck-1", APIBaseURL: srv.URL, DeviceToken: "revoked-token"}

	err := reconcileOnce(srv.Client(), cfg, sys)
	if err == nil {
		t.Fatal("expected unauthorized error, got nil")
	}
	if sys.active["camera-agent@cam01.service"] || sys.active["camera-agent@cam03.service"] {
		t.Fatalf("expected all active cameras to be stopped on 401: %+v", sys.active)
	}
}
