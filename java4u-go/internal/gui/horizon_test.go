package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adamirshad/Java4u/java4u-go/internal/core"
)

func TestGameSetting(t *testing.T) {
	s, url, c := start(t)
	base := "http://" + s.host
	if _, err := c.Get(url); err != nil {
		t.Fatal(err)
	}

	if resp := postJSON(t, c, base+"/api/settings", map[string]string{"game": "bedrock"}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown game: got %d", resp.StatusCode)
	}
	resp := postJSON(t, c, base+"/api/settings", map[string]string{"game": core.GameHorizon})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("horizon: got %d", resp.StatusCode)
	}
	if got := core.LoadSettings(s.dirs).Game; got != core.GameHorizon {
		t.Fatalf("saved game %q", got)
	}

	resp, err := c.Get(base + "/api/data")
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Horizon struct {
			Supported bool   `json:"supported"`
			Installed string `json:"installed"`
		} `json:"horizon"`
	}
	json.NewDecoder(resp.Body).Decode(&data)
	resp.Body.Close()
	if data.Horizon.Supported != core.HorizonSupported() || data.Horizon.Installed != "" {
		t.Fatalf("horizon info: %+v", data.Horizon)
	}
}

func TestPlayHorizonReportsFailure(t *testing.T) {
	if !core.HorizonSupported() {
		t.Skip("Horizon has no launcher for this platform")
	}
	old := horizonAPI
	horizonAPI = "http://127.0.0.1:1/unreachable"
	defer func() { horizonAPI = old }()
	s, url, c := start(t)
	base := "http://" + s.host
	if _, err := c.Get(url); err != nil {
		t.Fatal(err)
	}

	if resp := postJSON(t, c, base+"/api/play", map[string]string{"game": core.GameHorizon}); resp.StatusCode != http.StatusOK {
		t.Fatalf("play: got %d", resp.StatusCode)
	}
	// Wait for the background task to finish and report its error.
	for range 200 {
		s.mu.Lock()
		busy, log := s.busy, append([]string{}, s.log...)
		s.mu.Unlock()
		if !busy && len(log) > 0 {
			if last := log[len(log)-1]; !strings.HasPrefix(last, "Error:") {
				t.Fatalf("last log line %q", last)
			}
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("Horizon task never finished")
}

func TestHorizonGoneGreysOutOption(t *testing.T) {
	if !core.HorizonSupported() {
		t.Skip("Horizon has no launcher for this platform")
	}
	gone := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Not Found", http.StatusNotFound)
	}))
	defer gone.Close()
	old := horizonAPI
	horizonAPI = gone.URL
	defer func() { horizonAPI = old }()

	s, url, c := start(t)
	base := "http://" + s.host
	if _, err := c.Get(url); err != nil {
		t.Fatal(err)
	}

	// The start-up check notices the repository is gone.
	s.checkHorizon()
	if s.horizonInfo()["gone"] != true {
		t.Fatalf("after check: %+v", s.horizonInfo())
	}

	// Pressing Open Horizon with nothing installed explains why it can't install.
	s.setHorizonGone(false)
	if resp := postJSON(t, c, base+"/api/play", map[string]string{"game": core.GameHorizon}); resp.StatusCode != http.StatusOK {
		t.Fatalf("play: got %d", resp.StatusCode)
	}
	for range 200 {
		s.mu.Lock()
		busy, log := s.busy, append([]string{}, s.log...)
		s.mu.Unlock()
		if !busy && len(log) > 0 {
			if last := log[len(log)-1]; !strings.Contains(last, "no longer available") {
				t.Fatalf("last log line %q", last)
			}
			if s.horizonInfo()["gone"] != true {
				t.Fatal("play didn't mark Horizon as gone")
			}
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("Horizon task never finished")
}
