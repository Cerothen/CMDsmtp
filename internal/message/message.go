// Package message reads the header of a mail and prepares the bytes to send, without rebuilding the mail.
package message

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"mime"
	"net"
	"strings"
	"time"

	"github.com/emersion/go-message/charset"
)

// TraceHeader marks mail that passed this installation, to notice loops.
const TraceHeader = "X-CMDsmtp-Trace"

// Info is what the relay needs to know about a mail.
type Info struct {
	Subject, From, MessageID string
	HasDate                  bool
	// Received counts the servers so far.
	Received int
	// Traces holds the values of our own trace header.
	Traces []string
	// Secrets says that a header carries a credential, which the archive must not keep.
	Secrets bool
}

// Headers that some programs put credentials into.
var secretHeaders = map[string]bool{"authorization": true, "proxy-authorization": true, "x-api-key": true, "x-auth-token": true}

// Normalize ends every line with CR LF. Stray ones let a mail mean different things to two servers.
func Normalize(b []byte) []byte {
	clean := true
	for i, c := range b {
		if c == '\n' && (i == 0 || b[i-1] != '\r') || c == '\r' && (i+1 == len(b) || b[i+1] != '\n') {
			clean = false
			break
		}
	}
	if clean {
		return b
	}
	out := make([]byte, 0, len(b)+len(b)/40+2)
	for i := 0; i < len(b); i++ {
		switch b[i] {
		case '\r':
			out = append(out, '\r', '\n')
			if i+1 < len(b) && b[i+1] == '\n' {
				i++
			}
		case '\n':
			out = append(out, '\r', '\n')
		default:
			out = append(out, b[i])
		}
	}
	return out
}

type field struct {
	name string // lower case
	raw  []byte // with its line ends
}

// split separates the header fields of a normalized mail from the rest, which starts with the empty line.
// Lines that are no header end it, as in mail from simple devices that send only text.
func split(b []byte) (fields []field, rest []byte) {
	for len(b) > 0 {
		end := bytes.Index(b, []byte("\r\n"))
		if end < 0 {
			end = len(b)
		} else {
			end += 2
		}
		line := b[:end]
		if (line[0] == ' ' || line[0] == '\t') && len(fields) > 0 {
			f := &fields[len(fields)-1]
			f.raw = f.raw[:len(f.raw)+end] // the next bytes of the same mail
			b = b[end:]
			continue
		}
		name, _, ok := bytes.Cut(line, []byte(":"))
		name = bytes.TrimRight(name, " \t")
		if !ok || !validName(name) {
			break
		}
		fields = append(fields, field{strings.ToLower(string(name)), line})
		b = b[end:]
	}
	return fields, b
}

func validName(b []byte) bool {
	for _, c := range b {
		if c <= ' ' || c > '~' {
			return false
		}
	}
	return len(b) > 0
}

func (f field) value() string {
	_, v, _ := bytes.Cut(f.raw, []byte(":"))
	return strings.TrimSpace(strings.ReplaceAll(string(v), "\r\n", ""))
}

var words = mime.WordDecoder{CharsetReader: charset.Reader}

func decode(s string) string {
	if d, err := words.DecodeHeader(s); err == nil {
		s = d
	}
	s = strings.ToValidUTF8(s, "\uFFFD")
	if r := []rune(s); len(r) > 500 {
		return string(r[:500]) + "…"
	}
	return s
}

func Inspect(b []byte) Info {
	var in Info
	fields, _ := split(Normalize(b))
	for _, f := range fields {
		switch f.name {
		case "subject":
			in.Subject = decode(f.value())
		case "from":
			in.From = decode(f.value())
		case "message-id":
			in.MessageID = decode(f.value())
		case "date":
			in.HasDate = true
		case "received":
			in.Received++
		case strings.ToLower(TraceHeader):
			in.Traces = append(in.Traces, f.value())
		}
		in.Secrets = in.Secrets || secretHeaders[f.name]
	}
	return in
}

// Hop describes how a mail came in.
type Hop struct {
	Helo, IP, Host, Trace string
	TLS, Auth             bool
	At                    time.Time
}

// Added returns the header lines to put before a mail, and its Message-ID.
func Added(in Info, h Hop) (lines, messageID string) {
	with := "ESMTP"
	if h.TLS {
		with += "S"
	}
	if h.Auth {
		with += "A"
	}
	date := h.At.Format("Mon, 02 Jan 2006 15:04:05 -0700")
	var b strings.Builder
	fmt.Fprintf(&b, "Received: from %s ([%s])\r\n\tby %s (CMDsmtp) with %s;\r\n\t%s\r\n", token(h.Helo), h.IP, token(h.Host), with, date)
	fmt.Fprintf(&b, "%s: %s\r\n", TraceHeader, h.Trace)
	messageID = in.MessageID
	if messageID == "" {
		messageID = "<" + strings.ToLower(rand.Text()) + "@" + token(h.Host) + ">"
		fmt.Fprintf(&b, "Message-ID: %s\r\n", messageID)
	}
	if !in.HasDate {
		fmt.Fprintf(&b, "Date: %s\r\n", date)
	}
	return b.String(), messageID
}

// token keeps what a stranger typed from adding lines or comments to the header.
func token(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || strings.ContainsRune(".-_:[]", r) {
			return r
		}
		return -1
	}, s)
	if s == "" {
		return "unknown"
	}
	return s[:min(len(s), 255)]
}

// Outgoing returns the bytes to send: the added lines, then the mail as it came, without Bcc.
func Outgoing(original []byte, added string) []byte {
	b := Normalize(original)
	fields, rest := split(b)
	out := make([]byte, 0, len(b)+len(added)+2)
	out = append(out, added...)
	for _, f := range fields {
		if f.name != "bcc" {
			out = append(out, f.raw...)
		}
	}
	if !bytes.HasPrefix(rest, []byte("\r\n")) {
		out = append(out, '\r', '\n') // text without a header gets the empty line that starts the body
	}
	return append(out, rest...)
}

// Redact replaces credentials in the header, for the archive.
func Redact(original []byte) []byte {
	fields, rest := split(Normalize(original))
	var out []byte
	for _, f := range fields {
		if secretHeaders[f.name] {
			name, _, _ := bytes.Cut(f.raw, []byte(":"))
			out = append(append(out, name...), ": [redacted]\r\n"...)
		} else {
			out = append(out, f.raw...)
		}
	}
	return append(out, rest...)
}

// Domain returns the part after the @, or "".
func Domain(address string) string {
	if i := strings.LastIndexByte(address, '@'); i >= 0 {
		return address[i+1:]
	}
	return ""
}

// ValidAddress is a loose check: one @, something before it, a domain after it, and no control characters.
func ValidAddress(s string) bool {
	d := Domain(s)
	if len(s) > 320 || d == "" || len(d) == len(s)-1 || strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r == 0x7f || r == '<' || r == '>' }) {
		return false
	}
	if strings.HasPrefix(d, "[") {
		return net.ParseIP(strings.TrimPrefix(strings.Trim(d, "[]"), "IPv6:")) != nil
	}
	return true
}
