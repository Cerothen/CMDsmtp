package api

import (
	"crypto/rand"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Cerothen/CMDsmtp/internal/message"
)

const (
	// maxShown is how much of a mail the interface gets as text. The download has all of it.
	maxShown   = 1 << 20
	maxChanges = 5000
	maxFrame   = 5 << 20
)

func (s *Server) contentRoutes(user func(string, string, userHandler)) {
	s.frames = &frames{list: map[string]frame{}}
	user(mayMail, "GET /api/mail/{id}/content", s.mailContent)
	user(mayMail, "GET /api/mail/{id}/raw", s.mailRaw)
	user(mayMail, "GET /api/mail/{id}/files/{n}", s.mailFile)
	user(mayMail, "POST /api/frame", s.makeFrame)
	user(mayMail, "GET /api/frame/{key}", s.showFrame)
}

func shown(b []byte) (string, bool) {
	cut := len(b) > maxShown
	if cut {
		b = b[:maxShown]
	}
	return strings.ToValidUTF8(strings.ReplaceAll(string(b), "\r\n", "\n"), "\uFFFD"), cut
}

// changes compares two mails, and stops where nobody would read on.
func changes(a, b []byte) []message.Change {
	list, left := message.Diff(a, b), maxChanges
	for i, c := range list {
		if len(c.Lines) > left {
			skipped := len(c.Lines) - left
			for _, x := range list[i+1:] {
				skipped += len(x.Lines) + x.Skipped
			}
			list[i].Lines = c.Lines[:left]
			return append(list[:i+1], message.Change{Lines: []string{}, Skipped: skipped})
		}
		left -= len(c.Lines)
	}
	return list
}

// readMail gets the mail that the address names.
func (s *Server) readMail(r *http.Request, u *User, what string) (original, sent []byte, err error) {
	return s.readMailID(r, u, number(r, "id"), what)
}

// readMailID gets a mail as it came and as it goes to one delivery, both without secrets, and notes who read it.
func (s *Server) readMailID(r *http.Request, u *User, id int64, what string) (original, sent []byte, err error) {
	delivery, _ := strconv.ParseInt(r.URL.Query().Get("delivery"), 10, 64)
	original, changed, added, err := s.Mail.Content(r.Context(), id, delivery)
	if err != nil {
		return nil, nil, err
	}
	if changed == nil {
		changed = original
	}
	s.record(r, u.Name, "mail.read", fmt.Sprintf("%s mail %d", what, id), nil)
	return message.Redact(original), message.Redact(message.Outgoing(changed, added)), nil
}

// readable is a mail taken apart for looking at it.
func readable(b []byte) map[string]any {
	v, d := message.Read(b), message.NewDraft(b)
	html, cut := shown([]byte(v.HTML))
	text, cutText := shown([]byte(v.Text))
	files := v.Files
	if files == nil {
		files = []message.File{}
	}
	return map[string]any{"html": html, "text": text, "files": files, "inline": v.Inline, "cut": cut || cutText,
		"from": d.Raw("From"), "to": d.Raw("To"), "replyTo": d.Raw("Reply-To"), "subject": d.Raw("Subject")}
}

func (s *Server) mailContent(w http.ResponseWriter, r *http.Request, u *User) error {
	original, sent, err := s.readMail(r, u, "Read")
	if err != nil {
		return err
	}
	out := readable(sent)
	out["changes"] = changes(original, sent)
	out["original"], out["originalCut"] = shown(original)
	out["sent"], out["sentCut"] = shown(sent)
	w.Header().Set("Cache-Control", "no-store")
	return reply(w, http.StatusOK, out)
}

// download never lets a browser show what came with a mail.
func download(w http.ResponseWriter, name string, b []byte) error {
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("Content-Length", strconv.Itoa(len(b)))
	h.Set("Cache-Control", "no-store")
	w.Write(b)
	return nil
}

func (s *Server) mailRaw(w http.ResponseWriter, r *http.Request, u *User) error {
	original, sent, err := s.readMail(r, u, "Downloaded")
	if err != nil {
		return err
	}
	name := fmt.Sprintf("mail-%d", number(r, "id"))
	if r.URL.Query().Get("which") == "original" {
		return download(w, name+"-original.eml", original)
	}
	return download(w, name+".eml", sent)
}

func (s *Server) mailFile(w http.ResponseWriter, r *http.Request, u *User) error {
	_, sent, err := s.readMail(r, u, "Downloaded an attachment of")
	if err != nil {
		return err
	}
	files, n := message.Read(sent).Files, number(r, "n")
	if n < 0 || n >= int64(len(files)) {
		return errNotFound
	}
	return download(w, files[n].Name, files[n].Data)
}

// frames holds HTML of mails for the moment until the browser has loaded it into its frame. It needs an address of
// its own, because the page's policy would also apply to HTML inside the page, and that one never allows pictures
// from elsewhere.
type frames struct {
	sync.Mutex
	list map[string]frame
}

type frame struct {
	html, user string
	images     bool
	until      time.Time
}

func (s *Server) makeFrame(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		HTML   string `json:"html"`
		Images bool   `json:"images"`
	}
	if err := bigBody(w, r, &in, 2*maxFrame); err != nil {
		return err
	}
	if len(in.HTML) > maxFrame {
		return invalid("html", "too_long")
	}
	f, key, now := s.frames, rand.Text(), time.Now()
	f.Lock()
	defer f.Unlock()
	mine, oldest := 0, ""
	for k, x := range f.list {
		if now.After(x.until) {
			delete(f.list, k)
		} else if x.user == u.Name {
			mine++
			if oldest == "" || x.until.Before(f.list[oldest].until) {
				oldest = k
			}
		}
	}
	if mine >= 5 {
		delete(f.list, oldest)
	}
	f.list[key] = frame{in.HTML, u.Name, in.Images, now.Add(5 * time.Minute)}
	return reply(w, http.StatusOK, map[string]any{"key": key})
}

// showFrame relies on nothing the browser did to the HTML before: the policy here stops scripts, forms, links and
// loading by itself.
func (s *Server) showFrame(w http.ResponseWriter, r *http.Request, u *User) error {
	s.frames.Lock()
	x, ok := s.frames.list[r.PathValue("key")]
	s.frames.Unlock()
	if !ok || x.user != u.Name || time.Now().After(x.until) {
		return errNotFound
	}
	images := "data:"
	if x.images {
		images += " https: http:"
	}
	h := w.Header()
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src "+images+"; form-action 'none'; base-uri 'none'; frame-ancestors 'self'")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("X-DNS-Prefetch-Control", "off")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(x.html))
	return nil
}
