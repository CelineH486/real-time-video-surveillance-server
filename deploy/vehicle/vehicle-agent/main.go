package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var errCredentialRevoked = errors.New("device credential revoked or truck deleted")

type agentConfig struct {
	TruckID      string
	APIBaseURL   string
	DeviceToken  string
	PollInterval time.Duration
}

type desiredCamera struct {
	CameraID             string `json:"cameraId"`
	DesiredStreamEnabled bool   `json:"desiredStreamEnabled"`
}

type desiredStateResponse struct {
	TruckID             string          `json:"truckId"`
	PollIntervalSeconds int             `json:"pollIntervalSeconds"`
	Cameras             []desiredCamera `json:"cameras"`
}

type cameraReport struct {
	CameraID string `json:"cameraId"`
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
}

type serviceController interface {
	IsActive(unit string) (bool, error)
	Start(unit string) error
	Stop(unit string) error
}

type systemdController struct{}

func (systemdController) IsActive(unit string) (bool, error) {
	out, err := exec.Command("systemctl", "is-active", unit).Output()
	state := strings.TrimSpace(string(out))
	if state == "active" {
		return true, nil
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return false, nil
		}
		return false, err
	}
	return false, nil
}

func (systemdController) Start(unit string) error {
	return exec.Command("systemctl", "start", unit).Run()
}

func (systemdController) Stop(unit string) error {
	return exec.Command("systemctl", "stop", unit).Run()
}

func main() {
	registerFlag := flag.Bool("register", false, "Exchange one-time registration token for formal device credential")
	configPath := flag.String("config", "/etc/vehicle-agent/truck-config.env", "Path to truck-config.env")
	credPath := flag.String("credentials", "/etc/vehicle-agent/credentials.env", "Path to credentials.env")
	flag.Parse()

	client := &http.Client{Timeout: 10 * time.Second}
	if *registerFlag {
		if err := registerDevice(client, *configPath, *credPath); err != nil {
			log.Fatalf("device registration failed: %v", err)
		}
		log.Printf("device registered successfully; credentials saved to %s", *credPath)
		return
	}

	cfg, err := loadAgentConfig(*configPath, *credPath)
	if err != nil {
		log.Fatal(err)
	}
	sys := systemdController{}
	for {
		if err := reconcileOnce(client, cfg, sys); err != nil {
			if errors.Is(err, errCredentialRevoked) {
				log.Printf("device credential rejected (401); stopped camera services, waiting 60s before retry")
				time.Sleep(60 * time.Second)
				continue
			}
			log.Printf("reconcile warning: %v", err)
		}
		time.Sleep(cfg.PollInterval)
	}
}

func parseEnvFile(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return values, scanner.Err()
}

func loadAgentConfig(configPath, credPath string) (agentConfig, error) {
	cfgMap, err := parseEnvFile(configPath)
	if err != nil {
		return agentConfig{}, fmt.Errorf("read config %s: %w", configPath, err)
	}
	credMap, err := parseEnvFile(credPath)
	if err != nil {
		return agentConfig{}, fmt.Errorf("read credentials %s: %w", credPath, err)
	}
	pollInterval := 10 * time.Second
	if raw := cfgMap["POLL_INTERVAL"]; raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed >= 2*time.Second {
			pollInterval = parsed
		}
	}
	cfg := agentConfig{
		TruckID:      strings.TrimSpace(cfgMap["TRUCK_ID"]),
		APIBaseURL:   strings.TrimRight(strings.TrimSpace(cfgMap["API_BASE_URL"]), "/"),
		DeviceToken:  strings.TrimSpace(credMap["DEVICE_TOKEN"]),
		PollInterval: pollInterval,
	}
	if cfg.TruckID == "" || cfg.APIBaseURL == "" || cfg.DeviceToken == "" {
		return agentConfig{}, errors.New("TRUCK_ID, API_BASE_URL, and DEVICE_TOKEN are required")
	}
	return cfg, nil
}

func registerDevice(client *http.Client, configPath, credPath string) error {
	cfgMap, err := parseEnvFile(configPath)
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	truckID := strings.TrimSpace(cfgMap["TRUCK_ID"])
	apiBaseURL := strings.TrimRight(strings.TrimSpace(cfgMap["API_BASE_URL"]), "/")
	regToken := strings.TrimSpace(cfgMap["REGISTRATION_TOKEN"])
	if truckID == "" || apiBaseURL == "" || regToken == "" {
		return errors.New("TRUCK_ID, API_BASE_URL, and REGISTRATION_TOKEN are required for registration")
	}

	payload, _ := json.Marshal(map[string]string{
		"truckId":           truckID,
		"registrationToken": regToken,
	})
	resp, err := client.Post(apiBaseURL+"/api/device/register", "application/json", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("request register endpoint: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("registration rejected with HTTP %d", resp.StatusCode)
	}

	var result struct {
		DeviceToken string `json:"deviceToken"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil || strings.TrimSpace(result.DeviceToken) == "" {
		return errors.New("invalid registration response payload")
	}

	if err := os.MkdirAll(filepath.Dir(credPath), 0o755); err != nil {
		return err
	}
	tmpCred := credPath + ".tmp"
	credContent := fmt.Sprintf("DEVICE_TOKEN=%s\n", strings.TrimSpace(result.DeviceToken))
	if err := os.WriteFile(tmpCred, []byte(credContent), 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmpCred, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpCred, credPath); err != nil {
		return err
	}

	// Scrub one-time REGISTRATION_TOKEN from config file
	rawCfg, err := os.ReadFile(configPath)
	if err == nil {
		lines := strings.Split(string(rawCfg), "\n")
		filtered := make([]string, 0, len(lines))
		for _, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "REGISTRATION_TOKEN=") {
				continue
			}
			filtered = append(filtered, line)
		}
		_ = os.WriteFile(configPath, []byte(strings.Join(filtered, "\n")), 0o600)
	}
	return nil
}

func reconcileOnce(client *http.Client, cfg agentConfig, sys serviceController) error {
	url := fmt.Sprintf("%s/api/device/trucks/%s/desired-state", cfg.APIBaseURL, cfg.TruckID)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.DeviceToken)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		for i := 1; i <= 8; i++ {
			unit := fmt.Sprintf("camera-agent@cam%02d.service", i)
			if active, _ := sys.IsActive(unit); active {
				_ = sys.Stop(unit)
			}
		}
		return errCredentialRevoked
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("desired-state returned HTTP %d", resp.StatusCode)
	}

	var desired desiredStateResponse
	if err := json.NewDecoder(resp.Body).Decode(&desired); err != nil {
		return err
	}

	reports := make([]cameraReport, 0, len(desired.Cameras))
	for _, cam := range desired.Cameras {
		unit := fmt.Sprintf("camera-agent@%s.service", cam.CameraID)
		active, err := sys.IsActive(unit)
		if err != nil {
			reports = append(reports, cameraReport{CameraID: cam.CameraID, State: "error", Error: err.Error()})
			continue
		}
		if cam.DesiredStreamEnabled && !active {
			if err := sys.Start(unit); err != nil {
				reports = append(reports, cameraReport{CameraID: cam.CameraID, State: "error", Error: err.Error()})
				continue
			}
			active = true
		} else if !cam.DesiredStreamEnabled && active {
			if err := sys.Stop(unit); err != nil {
				reports = append(reports, cameraReport{CameraID: cam.CameraID, State: "error", Error: err.Error()})
				continue
			}
			active = false
		}
		state := "stopped"
		if active {
			state = "streaming"
		}
		reports = append(reports, cameraReport{CameraID: cam.CameraID, State: state})
	}

	reportBody, _ := json.Marshal(map[string]any{"cameras": reports})
	reportReq, err := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/api/device/trucks/%s/state", cfg.APIBaseURL, cfg.TruckID), bytes.NewReader(reportBody))
	if err != nil {
		return err
	}
	reportReq.Header.Set("Authorization", "Bearer "+cfg.DeviceToken)
	reportReq.Header.Set("Content-Type", "application/json")
	reportResp, err := client.Do(reportReq)
	if err != nil {
		return err
	}
	defer reportResp.Body.Close()
	if reportResp.StatusCode < 200 || reportResp.StatusCode >= 300 {
		return fmt.Errorf("report state returned HTTP %d", reportResp.StatusCode)
	}
	return nil
}
