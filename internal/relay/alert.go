package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/secret"
)

const alertKey = "alert"

// AlertKinds are the services that can take an alert.
var AlertKinds = []string{"ntfy", "discord", "slack", "webhook"}

// Alert is where news goes that somebody must see. The address is a secret: whoever has it can post there.
type Alert struct {
	Kind string `json:"kind"` // "": none
	URL  []byte `json:"url"`  // sealed
}

func (r *Relay) Alert(ctx context.Context) (a Alert, err error) {
	err = r.Core.Setting(ctx, alertKey, &a)
	return
}

// SaveAlert keeps the stored address if there is no new one.
func (r *Relay) SaveAlert(ctx context.Context, kind string, address secret.Text) error {
	a, err := r.Alert(ctx)
	if err != nil {
		return err
	}
	if a.Kind = kind; kind == "" {
		a.URL = nil
	} else if address != "" {
		a.URL = r.Box.Seal(address, "settings", alertKey, "url")
	}
	return r.Core.SetSetting(ctx, alertKey, a)
}

// SendAlert posts one message and says what went wrong, without the address.
func (r *Relay) SendAlert(ctx context.Context, title, text string) error {
	a, err := r.Alert(ctx)
	if err != nil || a.Kind == "" {
		return err
	}
	to, err := r.Box.Open(a.URL, "settings", alertKey, "url")
	if err != nil {
		return err
	}
	var body []byte
	kind := "application/json"
	switch a.Kind {
	case "ntfy":
		body, kind = []byte(text), "text/plain; charset=utf-8"
	case "discord":
		body, _ = json.Marshal(map[string]any{"content": title + "\n" + text, "allowed_mentions": map[string]any{"parse": []string{}}})
	case "slack":
		body, _ = json.Marshal(map[string]string{"text": title + "\n" + text})
	default:
		body, _ = json.Marshal(map[string]any{"title": title, "text": text, "at": time.Now().UTC().Format(time.RFC3339)})
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to.Reveal(), bytes.NewReader(body))
	if err != nil {
		return errors.New("the address can't be used")
	}
	req.Header.Set("Content-Type", kind)
	if a.Kind == "ntfy" {
		req.Header.Set("Title", title)
	}
	res, err := r.tokens.http.Do(req)
	if err != nil {
		var u *url.Error // its text holds the address
		if errors.As(err, &u) {
			err = u.Err
		}
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("the service answered %s", res.Status)
	}
	return nil
}

// alert sends in the background and tries again for a while.
func (r *Relay) alert(title, text string) {
	go func() {
		for wait := 10 * time.Second; ; wait *= 6 {
			err := r.SendAlert(context.Background(), title, text)
			if err == nil {
				return
			}
			r.Log.Warn("alert not sent", "title", title, "error", err)
			if wait > 10*time.Minute {
				return
			}
			time.Sleep(wait)
		}
	}()
}
