package api

import (
	"errors"
	"net/http"

	"github.com/Cerothen/CMDsmtp/internal/updater"
)

const mostReleases = 8

// updates shows this version, newer ones, and how they get installed.
func (s *Server) updates(w http.ResponseWriter, r *http.Request, u *User) error {
	st := s.Updates.State()
	st.Releases = st.Releases[:min(len(st.Releases), mostReleases)]
	return reply(w, http.StatusOK, map[string]any{"state": st, "settings": s.Updates.Settings(r.Context())})
}

func (s *Server) saveUpdates(w http.ResponseWriter, r *http.Request, u *User) error {
	var in updater.Settings
	if err := body(w, r, &in); err != nil {
		return err
	}
	var c checks
	c.that(in.Mode == "off" || in.Mode == "notify" || in.Mode == "auto", "mode", "not_usable")
	if err := c.err(); err != nil {
		return err
	}
	if err := s.Core.SetSetting(r.Context(), updater.SettingsKey, in); err != nil {
		return err
	}
	s.Updates.SettingsChanged(in)
	s.record(r, u.Name, "settings.changed", "Changed the settings for updates", in)
	return s.updates(w, r, u)
}

func (s *Server) checkUpdates(w http.ResponseWriter, r *http.Request, u *User) error {
	s.Updates.Check(r.Context())
	return s.updates(w, r, u)
}

func (s *Server) installUpdate(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Version string `json:"version"`
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	err := s.Updates.Start(in.Version)
	for code, e := range map[string]error{"update_running": updater.ErrBusy, "nothing_newer": updater.ErrNewest, "update_by_hand": updater.ErrByHand} {
		if errors.Is(err, e) {
			return &Error{Status: http.StatusConflict, Code: code, Message: e.Error()}
		}
	}
	if err != nil {
		return err
	}
	s.record(r, u.Name, "update.started", "Started the update to "+in.Version, map[string]string{"from": s.Version, "to": in.Version})
	return s.updates(w, r, u)
}
