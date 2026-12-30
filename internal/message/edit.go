package message

import (
	"bytes"
	"encoding/base64"
	"html"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"slices"
	"strings"

	"github.com/emersion/go-message/charset"
)

// Draft is a mail that rules change. What they don't touch keeps its exact bytes.
type Draft struct {
	fields []field
	rest   []byte // from the empty line on
	// Changed holds the names of changed headers in small letters, and "body".
	Changed map[string]bool
	// Notes say in codes why something was not done.
	Notes []string
}

func NewDraft(original []byte) *Draft {
	f, rest := split(Normalize(original))
	return &Draft{fields: slices.Clone(f), rest: rest, Changed: map[string]bool{}}
}

func (d *Draft) Bytes() []byte {
	var out []byte
	for _, f := range d.fields {
		out = append(out, f.raw...)
	}
	if !bytes.HasPrefix(d.rest, []byte("\r\n")) {
		out = append(out, '\r', '\n')
	}
	return append(out, d.rest...)
}

func (d *Draft) note(code string) {
	if !slices.Contains(d.Notes, code) {
		d.Notes = append(d.Notes, code)
	}
}

// Header returns the readable values of all headers with this name.
func (d *Draft) Header(name string) (out []string) {
	for _, f := range d.fields {
		if f.name == strings.ToLower(name) {
			out = append(out, decodeAll(f.value()))
		}
	}
	return
}

func decodeAll(s string) string {
	if v, err := words.DecodeHeader(s); err == nil {
		s = v
	}
	return strings.ToValidUTF8(s, "\uFFFD")
}

// addressHeaders hold addresses, in which only the names are encoded.
var addressHeaders = map[string]bool{"from": true, "sender": true, "reply-to": true, "to": true, "cc": true, "bcc": true}

// Fixed says that rules may not touch a header, since the relay or the structure of the mail depends on it.
func Fixed(name string) bool {
	n := strings.ToLower(name)
	return n == "received" || n == "return-path" || n == "mime-version" || n == strings.ToLower(TraceHeader) || strings.HasPrefix(n, "content-")
}

// ValidHeader checks the name of a header.
func ValidHeader(name string) bool {
	return len(name) <= 100 && validName([]byte(name)) && !strings.Contains(name, ":")
}

func ValidAddresses(v string) bool {
	_, err := mail.ParseAddressList(v)
	return err == nil
}

func line(name, value string) field {
	value = strings.Map(func(r rune) rune {
		if r < ' ' && r != '\t' || r == 0x7f {
			return ' '
		}
		return r
	}, value)
	low := strings.ToLower(name)
	if ascii := !strings.ContainsFunc(value, func(r rune) bool { return r > '~' }); !ascii {
		list, err := mail.ParseAddressList(value)
		if addressHeaders[low] && err == nil {
			all := make([]string, len(list))
			for i, a := range list {
				all[i] = a.String()
			}
			value = strings.Join(all, ", ")
		} else {
			value = mime.QEncoding.Encode("utf-8", value)
		}
	}
	return field{low, []byte(fold(name + ": " + value))}
}

// fold breaks long lines at spaces, as the standard asks.
func fold(s string) string {
	var b strings.Builder
	for len(s) > 76 {
		at := strings.LastIndexByte(s[:76], ' ')
		if colon := strings.IndexByte(s, ':'); at <= 0 || b.Len() == 0 && at <= colon+1 {
			next := strings.IndexByte(s[76:], ' ')
			if next < 0 {
				break
			}
			at = 76 + next
		}
		if strings.TrimSpace(s[at:]) == "" || strings.TrimSpace(s[:at]) == "" {
			break // a line of spaces alone would end the header for some servers
		}
		b.WriteString(s[:at] + "\r\n")
		s = s[at:]
	}
	return b.String() + s + "\r\n"
}

// Add puts one more header at the end.
func (d *Draft) Add(name, value string) {
	d.fields = append(d.fields, line(name, value))
	d.Changed[strings.ToLower(name)] = true
}

// Set replaces the first header of this name and removes the others, or adds it.
func (d *Draft) Set(name, value string) {
	low, done := strings.ToLower(name), false
	out := d.fields[:0:0]
	for _, f := range d.fields {
		if f.name == low {
			if done {
				continue
			}
			f, done = line(name, value), true
		}
		out = append(out, f)
	}
	d.fields = out
	d.Changed[low] = true
	if !done {
		d.Add(name, value)
	}
}

// SetFrom changes the address or the name in the From header, and keeps what is empty here.
func (d *Draft) SetFrom(address, name string) bool {
	all := d.Header("From")
	var a mail.Address
	raw := get(d.fields, "from")
	list, err := (&mail.AddressParser{WordDecoder: &words}).ParseList(raw)
	switch {
	case err == nil && len(list) > 0:
		a = *list[0]
	case address == "":
		return false // without an address, a name is of no use
	default: // not a proper address: keep what looks like the name
		if n, _, ok := strings.Cut(raw, "<"); ok {
			a.Name = strings.Trim(decodeAll(strings.TrimSpace(n)), `"`)
		}
	}
	old := a
	if address != "" {
		a.Address = address
	}
	if name != "" {
		a.Name = name
	}
	if err == nil && a == old && len(all) == 1 && len(list) == 1 {
		return false
	}
	value := a.String()
	if a.Name == "" {
		value = a.Address
	}
	d.Set("From", value)
	return true
}

func (d *Draft) Remove(name string) bool {
	low := strings.ToLower(name)
	n := len(d.fields)
	d.fields = slices.DeleteFunc(slices.Clone(d.fields), func(f field) bool { return f.name == low })
	if len(d.fields) == n {
		return false
	}
	d.Changed[low] = true
	return true
}

// Edit changes the values of all headers with this name.
func (d *Draft) Edit(name string, f func(string) string) (changed bool) {
	for i, x := range d.fields {
		if x.name != strings.ToLower(name) {
			continue
		}
		old := decodeAll(x.value())
		if v := f(old); v != old {
			n, _, _ := bytes.Cut(x.raw, []byte(":"))
			d.fields[i] = line(strings.TrimSpace(string(n)), v)
			d.Changed[x.name] = true
			changed = true
		}
	}
	return
}

// Broken says whether the changes break a DKIM signature that the mail came with.
func (d *Draft) Broken() bool {
	for _, f := range d.fields {
		if f.name != "dkim-signature" {
			continue
		}
		if d.Changed["body"] {
			return true
		}
		for _, tag := range strings.Split(f.value(), ";") {
			if k, v, ok := strings.Cut(tag, "="); ok && strings.TrimSpace(k) == "h" {
				for _, n := range strings.Split(v, ":") {
					if d.Changed[strings.ToLower(strings.Join(strings.Fields(n), ""))] {
						return true
					}
				}
			}
		}
	}
	return false
}

// maxText is how much of a text rules read. Longer ones are left alone.
const maxText = 1 << 20

func get(fields []field, name string) string {
	for _, f := range fields {
		if f.name == name {
			return f.value()
		}
	}
	return ""
}

// part is one text of a mail.
type part struct {
	html    bool
	text    string
	sealed  bool // signed or encrypted
	tooLong bool
}

// walk goes through the texts of a mail. edit returns a new text for one, or false to leave its bytes alone.
func walk(fields []field, rest []byte, depth int, edit func(part) (string, bool)) (newFields []field, newRest []byte) {
	kind, params, err := mime.ParseMediaType(get(fields, "content-type"))
	if err != nil && kind == "" {
		kind = "text/plain"
	}
	switch {
	case kind == "multipart/signed" || kind == "multipart/encrypted" || strings.HasPrefix(kind, "application/") && strings.Contains(kind, "pkcs7-mime"):
		edit(part{sealed: true})
		return fields, rest
	case strings.HasPrefix(kind, "multipart/"):
		if depth > 20 || params["boundary"] == "" {
			return fields, rest
		}
		return fields, walkParts(rest, params["boundary"], depth, edit)
	case kind != "text/plain" && kind != "text/html":
		return fields, rest
	}
	if disposition, _, _ := mime.ParseMediaType(get(fields, "content-disposition")); disposition == "attachment" {
		return fields, rest
	}
	body := bytes.TrimPrefix(rest, []byte("\r\n"))
	text, long, ok := decodeText(fields, params["charset"], body)
	if !ok {
		return fields, rest
	}
	if strings.Contains(text, "-----BEGIN PGP ") {
		edit(part{sealed: true})
		return fields, rest
	}
	edited, changed := edit(part{html: kind == "text/html", text: text, tooLong: long})
	if !changed || long {
		return fields, rest
	}
	if params == nil {
		params = map[string]string{}
	}
	params["charset"] = "utf-8"
	kindLine := mime.FormatMediaType(kind, params)
	if kindLine == "" {
		kindLine = kind + "; charset=utf-8"
	}
	newFields = slices.DeleteFunc(slices.Clone(fields), func(f field) bool {
		return f.name == "content-type" || f.name == "content-transfer-encoding"
	})
	newFields = append(newFields, field{"content-type", []byte(fold("Content-Type: " + kindLine))}, field{"content-transfer-encoding", []byte("Content-Transfer-Encoding: quoted-printable\r\n")})
	out := bytes.NewBufferString("\r\n")
	q := quotedprintable.NewWriter(out)
	io.WriteString(q, strings.ReplaceAll(strings.ReplaceAll(edited, "\r\n", "\n"), "\n", "\r\n"))
	q.Close()
	return newFields, out.Bytes()
}

func walkParts(rest []byte, boundary string, depth int, edit func(part) (string, bool)) []byte {
	mark := []byte("--" + boundary)
	var out []byte
	start := -1 // of the current part
	flush := func(end int) {
		if start < 0 {
			return
		}
		// The line end before the next mark belongs to the mark.
		seg := rest[start:end]
		tail := []byte{}
		if bytes.HasSuffix(seg, []byte("\r\n")) {
			seg, tail = seg[:len(seg)-2], []byte("\r\n")
		}
		f, r := split(seg)
		if len(seg) > 0 && bytes.HasPrefix(seg, []byte("\r\n")) {
			f, r = nil, seg
		}
		nf, nr := walk(f, r, depth+1, edit)
		for _, x := range nf {
			out = append(out, x.raw...)
		}
		out = append(append(out, nr...), tail...)
	}
	for at := 0; at < len(rest); {
		end := bytes.Index(rest[at:], []byte("\r\n"))
		if end < 0 {
			end = len(rest)
		} else {
			end += at + 2
		}
		l := bytes.TrimRight(rest[at:end], " \t\r\n")
		if bytes.HasPrefix(l, mark) && (len(l) == len(mark) || string(l[len(mark):]) == "--") {
			if start < 0 {
				out = append(out, rest[:at]...)
			}
			flush(at)
			if len(l) > len(mark) {
				return append(out, rest[at:]...)
			}
			out = append(out, rest[at:end]...)
			start = end
		}
		at = end
	}
	if start < 0 {
		return rest
	}
	flush(len(rest))
	return out
}

func decodeText(fields []field, set string, body []byte) (text string, long, ok bool) {
	var r io.Reader = bytes.NewReader(body)
	switch strings.ToLower(get(fields, "content-transfer-encoding")) {
	case "quoted-printable":
		r = quotedprintable.NewReader(r)
	case "base64":
		r = base64.NewDecoder(base64.StdEncoding, r)
	}
	if set != "" {
		c, err := charset.Reader(set, r)
		if err != nil {
			return "", false, false
		}
		r = c
	}
	b, err := io.ReadAll(io.LimitReader(r, maxText+1))
	if err != nil && len(b) == 0 {
		return "", false, false
	}
	if len(b) > maxText {
		return strings.ToValidUTF8(string(b[:maxText]), "\uFFFD"), true, true
	}
	return strings.ToValidUTF8(string(b), "\uFFFD"), false, err == nil
}

// Text returns the readable text for conditions, at most 1 MB.
func (d *Draft) Text() string {
	var b strings.Builder
	walk(d.fields, d.rest, 0, func(p part) (string, bool) {
		if b.Len() < maxText {
			b.WriteString(p.text + "\n")
		}
		return "", false
	})
	s := b.String()
	return s[:min(len(s), maxText)]
}

// EditText changes the texts. f gets each one and says whether it is HTML.
func (d *Draft) EditText(f func(text string, isHTML bool) string) (changed bool) {
	fields, rest := walk(d.fields, d.rest, 0, func(p part) (string, bool) {
		switch {
		case p.sealed:
			d.note("sealed")
			return "", false
		case p.tooLong:
			d.note("too_long")
			return "", false
		}
		v := f(p.text, p.html)
		if v == p.text {
			return "", false
		}
		changed = true
		return v, true
	})
	if changed {
		d.fields, d.rest = fields, rest
		d.Changed["body"] = true
	}
	return
}

// AsHTML makes text safe to put into HTML.
func AsHTML(s string) string {
	return strings.ReplaceAll(html.EscapeString(s), "\n", "<br>\n")
}

// Attachments returns the file names of all attached files.
func (d *Draft) Attachments() (out []string) {
	for _, a := range Read(d.Bytes()).Files {
		out = append(out, a.Name)
	}
	return
}

// Raw shows a header the way it is written, for the list of changes.
func (d *Draft) Raw(name string) string {
	return strings.Join(d.Header(name), "\n")
}
