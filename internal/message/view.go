package message

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"strings"

	gomessage "github.com/emersion/go-message"
	"github.com/sergi/go-diff/diffmatchpatch"
)

// View is a mail taken apart for reading.
type View struct {
	HTML, Text string
	Files      []File
	// Inline holds small pictures that the HTML refers to by their Content-ID, as data addresses.
	Inline map[string]string
}

type File struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Size int    `json:"size"`
	Data []byte `json:"-"`
}

const maxInline = 2 << 20

// Read is patient: a part it can't decode is shown as far as possible.
func Read(b []byte) View {
	v := View{Inline: map[string]string{}}
	e, err := gomessage.Read(bytes.NewReader(Normalize(b)))
	if e == nil || err != nil && !gomessage.IsUnknownCharset(err) && !gomessage.IsUnknownEncoding(err) {
		v.Text = strings.ToValidUTF8(string(b), "\uFFFD")
		return v
	}
	inline := 0
	e.Walk(func(path []int, p *gomessage.Entity, err error) error {
		if p == nil || len(path) > 20 {
			return nil
		}
		kind, params, _ := p.Header.ContentType()
		if strings.HasPrefix(kind, "multipart/") {
			return nil
		}
		data, _ := io.ReadAll(p.Body)
		disposition, dp, _ := p.Header.ContentDisposition()
		name := dp["filename"]
		if name == "" {
			name = params["name"]
		}
		if n, err := words.DecodeHeader(name); err == nil {
			name = n
		}
		text := strings.ToValidUTF8(string(data), "\uFFFD")
		switch {
		case disposition != "attachment" && kind == "text/html" && name == "":
			v.HTML += text
			return nil
		case disposition != "attachment" && (kind == "text/plain" || kind == "") && name == "":
			v.Text += text
			return nil
		}
		if name == "" {
			ext := ""
			if x, _ := mime.ExtensionsByType(kind); len(x) > 0 {
				ext = x[0]
			}
			name = "unnamed" + ext
		}
		v.Files = append(v.Files, File{Name: clean(name), Type: kind, Size: len(data), Data: data})
		id := strings.Trim(p.Header.Get("Content-Id"), "<> ")
		switch kind {
		case "image/png", "image/jpeg", "image/gif", "image/webp":
			if inline += len(data); id != "" && inline <= maxInline {
				v.Inline[id] = "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data)
			}
		}
		return nil
	})
	return v
}

// clean keeps the name of a file from naming a folder.
func clean(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	if r := []rune(name); len(r) > 200 {
		name = string(r[len(r)-200:])
	}
	return strings.TrimLeft(name, ".")
}

// Change is a run of lines that is the same (""), removed ("-") or added ("+").
type Change struct {
	Op    string   `json:"op"`
	Lines []string `json:"lines"`
	// Skipped counts equal lines that were left out.
	Skipped int `json:"skipped,omitempty"`
}

const context = 3

// Diff compares two mails line by line and leaves out long equal parts.
func Diff(a, b []byte) []Change {
	d := diffmatchpatch.New()
	x, y, lines := d.DiffLinesToChars(text(a), text(b))
	all := d.DiffCharsToLines(d.DiffMain(x, y, false), lines)
	out := []Change{}
	for i, c := range all {
		l := strings.Split(strings.TrimSuffix(c.Text, "\n"), "\n")
		switch c.Type {
		case diffmatchpatch.DiffDelete:
			out = append(out, Change{Op: "-", Lines: l})
		case diffmatchpatch.DiffInsert:
			out = append(out, Change{Op: "+", Lines: l})
		default:
			before, after := context, context
			if i == 0 {
				before = 0
			}
			if i == len(all)-1 {
				after = 0
			}
			if len(l) <= before+after+3 {
				out = append(out, Change{Lines: l})
				continue
			}
			if before > 0 {
				out = append(out, Change{Lines: l[:before]})
			}
			out = append(out, Change{Lines: []string{}, Skipped: len(l) - before - after})
			if after > 0 {
				out = append(out, Change{Lines: l[len(l)-after:]})
			}
		}
	}
	return out
}

func text(b []byte) string {
	return strings.ToValidUTF8(strings.ReplaceAll(string(b), "\r\n", "\n"), "\uFFFD")
}
