package gui

import (
	"errors"
	"net/http"

	"github.com/adamirshad/Java4u/java4u-go/internal/core"
)

// horizonAPI is where Horizon's releases are listed. Tests change it before starting a
// server; each server keeps its own copy.
var horizonAPI = core.HorizonReleasesURL

// checkHorizon asks once at start-up whether Horizon's official source still exists, so
// the app can grey out the Rust option for players who don't have Horizon installed. A
// network failure leaves the option as it is.
func (s *Server) checkHorizon() {
	if !core.HorizonSupported() {
		return
	}
	_, err := core.LatestHorizon(s.ctx, s.client, s.horizonAPI)
	s.setHorizonGone(errors.Is(err, core.ErrHorizonGone))
}

func (s *Server) setHorizonGone(gone bool) {
	s.mu.Lock()
	s.horizonGone = gone
	s.mu.Unlock()
}

// horizonInfo tells the app whether Horizon can run here, which version is installed, and
// whether its official source has gone (then only an installed copy can be used).
func (s *Server) horizonInfo() map[string]any {
	installed := ""
	if info := core.InstalledHorizon(s.dirs); info != nil {
		installed = info.Version
	}
	s.mu.Lock()
	gone := s.horizonGone
	s.mu.Unlock()
	return map[string]any{
		"supported": core.HorizonSupported(),
		"installed": installed,
		"gone":      gone,
		"page":      core.HorizonPage,
	}
}

// startHorizon installs or updates Horizon's launcher in the background, then opens it.
// Horizon's launcher signs the player in and runs the game itself.
func (s *Server) startHorizon(w http.ResponseWriter) {
	if !core.HorizonSupported() {
		writeErr(w, http.StatusBadRequest, "Horizon has no launcher for this computer.")
		return
	}
	s.mu.Lock()
	if s.busy {
		s.mu.Unlock()
		writeErr(w, http.StatusConflict, "Already running.")
		return
	}
	s.busy = true
	s.task = "horizon"
	s.progress = nil
	s.log = nil
	s.logStart = 0
	s.logEpoch++
	s.mu.Unlock()

	go func() {
		info, err := core.EnsureHorizon(s.ctx, s.client, s.dirs, s.horizonAPI, s.setProgress, s.logLine)
		if errors.Is(err, core.ErrHorizonGone) {
			s.setHorizonGone(true)
		}
		if err == nil {
			err = core.OpenHorizon(s.dirs)
		}
		s.mu.Lock()
		s.busy = false
		s.task = ""
		s.progress = nil
		s.mu.Unlock()
		if err != nil {
			s.logLine("Error: " + err.Error())
			return
		}
		s.logLine("Opened the Horizon launcher " + info.Version + ". Sign in there to play.")
	}()
	writeJSON(w, map[string]bool{"ok": true})
}
