package api

import (
	"encoding/csv"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/store"
)

type warning struct {
	Code string `json:"code"`
	Name string `json:"name,omitempty"`
	Text string `json:"text,omitempty"`
	ID   int64  `json:"id,omitempty"`
}

const keyBackupSetting = "master_key_backed_up"

// wide finds networks of the internet that are too large to belong to one owner's devices.
func wide(network string) bool {
	p, err := netip.ParsePrefix(network)
	return err == nil && (p.Addr().Is4() && p.Bits() < 16 || p.Addr().Is6() && p.Bits() < 32) && !((p.Addr().IsPrivate() || p.Addr().IsLoopback()) && p.Bits() >= 8)
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request, u *User) error {
	var backedUp int64
	if err := s.Core.Setting(r.Context(), keyBackupSetting, &backedUp); err != nil {
		return err
	}
	warnings := []warning{}
	if backedUp == 0 {
		warnings = append(warnings, warning{Code: "key_not_backed_up"})
	}
	if !s.Config.UI.Loopback() && !s.https(r) && !(s.Config.UI.TLS.SelfSigned() && sameComputer(r)) {
		warnings = append(warnings, warning{Code: "no_tls"})
	}
	recent, _, err := s.Core.Audit(r.Context(), store.AuditQuery{Limit: 5})
	if err != nil {
		return err
	}
	listeners, err := s.Core.Listeners(r.Context())
	if err != nil {
		return err
	}
	for _, l := range listeners {
		if p := s.Relay.ListenerProblem(l.ID); p != "" {
			warnings = append(warnings, warning{"listener_down", l.Name, p, l.ID})
		}
	}
	providers, err := s.Core.Providers(r.Context())
	if err != nil {
		return err
	}
	for _, p := range providers {
		t, auth := s.Relay.ProviderProblem(p.ID)
		code := "provider_down"
		if auth {
			code = "provider_sign_in"
		}
		if t != "" && p.Enabled {
			warnings = append(warnings, warning{code, p.Name, t, p.ID})
		}
	}
	if s.Relay.Settings().AutoApprove {
		warnings = append(warnings, warning{Code: "auto_approve"})
	}
	if len(providers) > 0 && !s.Relay.Ready() {
		warnings = append(warnings, warning{Code: "default_provider_off"})
	}
	clients, err := s.Core.Clients(r.Context())
	if err != nil {
		return err
	}
	waiting, approved := []store.Client{}, 0
	for _, c := range clients {
		switch c.State {
		case "pending":
			waiting = append(waiting, c)
		case "approved":
			approved++
			if slices.ContainsFunc(c.Networks, wide) {
				warnings = append(warnings, warning{"open_client", c.Name, "", c.ID})
			}
		}
	}
	counts, err := s.Mail.Counts(r.Context(), time.Now().Add(-24*time.Hour).UnixMilli())
	if err != nil {
		return err
	}
	masterKey := s.Config.MasterKey()
	if st := s.Updates.State(); st.InstallError != "" {
		warnings = append(warnings, warning{Code: "update_failed", Text: st.InstallError})
	} else if st.Available {
		warnings = append(warnings, warning{Code: "update_available", Name: st.Latest.Version})
	}
	if !u.may(mayAdmin) {
		warnings, recent, masterKey = []warning{}, []store.Entry{}, ""
	}
	if !u.may(mayClients) {
		waiting = []store.Client{}
	}
	return reply(w, http.StatusOK, map[string]any{
		"counts":    counts,
		"waiting":   waiting,
		"setup":     map[string]bool{"provider": len(providers) > 0, "client": approved > 0, "mail": s.Mail.HasSent(r.Context())},
		"warnings":  warnings,
		"masterKey": masterKey,
		"version":   s.Version,
		"startedAt": s.started.UnixMilli(),
		"sizes":     map[string]int64{"core": s.Core.Size(), "mail": s.Mail.Size()},
		"recent":    recent,
	})
}

// keyBackup notes that somebody has put a copy of the master key in a safe place.
func (s *Server) keyBackup(w http.ResponseWriter, r *http.Request, u *User) error {
	if err := s.Core.SetSetting(r.Context(), keyBackupSetting, time.Now().UnixMilli()); err != nil {
		return err
	}
	s.record(r, u.Name, "key.backed_up", "Confirmed a copy of the master key", nil)
	return done(w)
}

var pageSizes = []int{10, 25, 50, 100, 250}

func auditQuery(r *http.Request) store.AuditQuery {
	v := r.URL.Query()
	num := func(k string) int64 { n, _ := strconv.ParseInt(v.Get(k), 10, 64); return n }
	return store.AuditQuery{Action: v.Get("action"), Text: v.Get("text"), From: num("from"), To: num("to"), Sort: v.Get("sort"), Asc: v.Get("dir") == "asc"}
}

func (s *Server) audit(w http.ResponseWriter, r *http.Request, u *User) error {
	q := auditQuery(r)
	q.Limit, _ = strconv.Atoi(r.URL.Query().Get("size"))
	if !slices.Contains(pageSizes, q.Limit) {
		q.Limit = 25
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	q.Offset = min(max(page, 1)-1, 1_000_000) * q.Limit
	rows, total, err := s.Core.Audit(r.Context(), q)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"rows": rows, "total": total})
}

func (s *Server) auditCSV(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, _, err := s.Core.Audit(r.Context(), auditQuery(r))
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="audit-log.csv"`)
	c := csv.NewWriter(w)
	c.Write([]string{"time", "actor", "ip", "action", "summary"})
	for _, e := range rows {
		c.Write([]string{time.UnixMilli(e.At).UTC().Format(time.RFC3339), cell(e.Actor), e.IP, e.Action, cell(e.Summary)})
	}
	c.Flush()
	return nil
}

// cell keeps a spreadsheet from running text that somebody typed as a formula.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
