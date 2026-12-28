package api

import (
	"net/http"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/Cerothen/CMDsmtp/internal/backup"
	"github.com/Cerothen/CMDsmtp/internal/secret"
)

// backup makes the file first, so that a mistake shows in the form and not as a broken download. The browser
// fetches it with the key it gets, once.
func (s *Server) backup(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Password   string      `json:"password"`
		Passphrase secret.Text `json:"passphrase"`
		Mail       bool        `json:"mail"`
		Key        bool        `json:"key"`
	}
	if err := body(w, r, &in); err != nil {
		return err
	}
	var c checks
	n := utf8.RuneCountInString(in.Passphrase.Reveal())
	c.that(n > 0 || !in.Key, "passphrase", "required")
	c.that(n == 0 || n >= backup.MinPassphrase && n <= maxPassword, "passphrase", "too_short")
	if err := c.err(); err != nil {
		return err
	}
	ip := s.clientIP(r)
	if s.Limiter.Wait(ip) > 0 {
		return &Error{Status: http.StatusTooManyRequests, Code: "too_many_attempts", Message: "Too many wrong passwords. Wait a little and try again."}
	}
	if len(in.Password) > maxPassword*utf8.UTFMax {
		return invalid("password", "wrong")
	}
	if ok, err := secret.CheckPassword(r.Context(), s.Config.Superuser().PasswordHash, in.Password); err != nil {
		return err
	} else if !ok {
		s.Limiter.Failed(ip)
		return invalid("password", "wrong")
	}
	http.NewResponseController(w).SetWriteDeadline(time.Time{})
	f, err := os.CreateTemp(filepath.Dir(s.Core.Path), backup.WorkPrefix+"*")
	if err != nil {
		return err
	}
	err = backup.Write(r.Context(), f, backup.Source{Core: s.Core, Mail: s.Mail, Config: s.Config, Version: s.Version, WithMail: in.Mail, WithKey: in.Key, Passphrase: in.Passphrase})
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(f.Name())
		return err
	}
	key := secret.NewToken()
	name := "cmdsmtp-" + time.Now().Format("20060102-1504") + ".zip"
	if in.Passphrase != "" {
		name += ".age"
	}
	s.backups.Store(key, [2]string{f.Name(), name})
	time.AfterFunc(5*time.Minute, func() { s.dropBackup(key) })
	s.record(r, u.Name, "backup.made", "Made a backup", map[string]bool{"mail": in.Mail, "key": in.Key, "encrypted": in.Passphrase != ""})
	return reply(w, http.StatusOK, map[string]any{"key": key})
}

func (s *Server) dropBackup(key string) {
	if x, ok := s.backups.LoadAndDelete(key); ok {
		os.Remove(x.([2]string)[0])
	}
}

func (s *Server) fetchBackup(w http.ResponseWriter, r *http.Request, u *User) error {
	x, ok := s.backups.LoadAndDelete(r.PathValue("key"))
	if !ok {
		return errNotFound
	}
	file := x.([2]string)
	defer os.Remove(file[0])
	f, err := os.Open(file[0])
	if err != nil {
		return err
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+file[1]+`"`)
	http.ServeContent(w, r, "", time.Time{}, f)
	return nil
}
