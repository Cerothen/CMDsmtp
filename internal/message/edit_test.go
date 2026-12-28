package message

import (
	"bytes"
	"strings"
	"testing"
)

const mixed = "From: A <a@example.com>\r\nSubject: =?iso-8859-1?q?Gr=FC=DFe?=\r\nX-Odd:   keep  this \r\nDKIM-Signature: v=1; h=From:Subject;\r\n\tb=abc\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"B\"\r\n\r\npreamble\r\n" +
	"--B\r\nContent-Type: multipart/alternative; boundary=C\r\n\r\n" +
	"--C\r\nContent-Type: text/plain; charset=iso-8859-1\r\nContent-Transfer-Encoding: quoted-printable\r\nX-Part: 1\r\n\r\nPreis: 5 =A4 f=FCr alle\r\n" +
	"--C\r\nContent-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\nPGh0bWw+PGJvZHk+PHA+UHJlaXM8L3A+PC9ib2R5PjwvaHRtbD4=\r\n--C--\r\n" +
	"--B\r\nContent-Type: application/pdf; name=\"=?utf-8?q?=C3=BC.pdf?=\"\r\nContent-Disposition: attachment; filename=\"../b.pdf\"\r\nContent-Transfer-Encoding: base64\r\n\r\nUHJlaXM=\r\n--B--\r\nepilogue\r\n"

func TestDraftLeavesTheRestAlone(t *testing.T) {
	d := NewDraft([]byte(mixed))
	if string(d.Bytes()) != mixed {
		t.Fatal("not the same without a change")
	}
	d.Set("X-New", "Grüße")
	d.Edit("subject", func(s string) string { return "[x] " + s })
	got := string(d.Bytes())
	for _, want := range []string{"X-Odd:   keep  this \r\n", "Subject: =?utf-8?q?[x]_Gr=C3=BC=C3=9Fe?=\r\n", "X-New: =?utf-8?q?Gr=C3=BC=C3=9Fe?=\r\n", mixed[strings.Index(mixed, "\r\n\r\npreamble"):]} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if !d.Broken() {
		t.Error("the signature covers the subject")
	}
}

func TestEditText(t *testing.T) {
	d := NewDraft([]byte(mixed))
	var seen []string
	d.EditText(func(s string, html bool) string {
		seen = append(seen, s)
		return strings.ReplaceAll(s, "Preis", "Prix")
	})
	if len(seen) != 2 || !strings.Contains(seen[0], "¤ für alle") {
		t.Fatalf("%q", seen)
	}
	got := d.Bytes()
	v := Read(got)
	if v.Text != "Prix: 5 ¤ für alle" || !strings.Contains(v.HTML, "<p>Prix</p>") || len(v.Files) != 1 || v.Files[0].Name != "._b.pdf" && v.Files[0].Name != "_b.pdf" || string(v.Files[0].Data) != "Preis" {
		t.Fatalf("%+v", v)
	}
	for _, same := range []string{"\r\n\r\npreamble\r\n--B\r\n", "X-Part: 1\r\n", "\r\n\r\nUHJlaXM=\r\n--B--\r\nepilogue\r\n"} {
		if !bytes.Contains(got, []byte(same)) {
			t.Errorf("lost %q in\n%s", same, got)
		}
	}
}

func TestSealed(t *testing.T) {
	for _, m := range []string{
		"Content-Type: multipart/signed; boundary=B\r\n\r\n--B\r\nContent-Type: text/plain\r\n\r\nhi\r\n--B--\r\n",
		"Content-Type: application/pkcs7-mime\r\n\r\nabc",
		"\r\n-----BEGIN PGP MESSAGE-----\r\n",
	} {
		d := NewDraft([]byte(m))
		if d.EditText(func(s string, _ bool) string { return s + "x" }) || len(d.Notes) != 1 || d.Notes[0] != "sealed" || string(d.Bytes()) != m {
			t.Errorf("%q %v", d.Bytes(), d.Notes)
		}
	}
}

func TestHeaderInjection(t *testing.T) {
	d := NewDraft([]byte("Subject: a\r\n\r\nbody"))
	d.Set("Subject", "x\r\nBcc: evil@example.com\r\n\r\nnew body")
	d.Add("X-Long", strings.Repeat("word ", 100)+"  ")
	f, _ := split(d.Bytes())
	if len(f) != 2 || !strings.HasSuffix(string(d.Bytes()), "\r\n\r\nbody") {
		t.Fatalf("%q", d.Bytes())
	}
	for _, l := range strings.Split(string(d.Bytes()), "\r\n") {
		if len(l) > 78 || strings.TrimSpace(l) == "" && l != "" {
			t.Errorf("%q", l)
		}
	}
}

func TestDiff(t *testing.T) {
	a := strings.Repeat("same\r\n", 50) + "old\r\n" + "end\r\n"
	got := Diff([]byte(a), []byte(strings.Replace(a, "old", "new", 1)))
	if len(got) != 5 || got[0].Skipped != 47 || got[2].Op != "-" || got[3].Lines[0] != "new" {
		t.Fatalf("%+v", got)
	}
}

func FuzzDraft(f *testing.F) {
	f.Add([]byte(mixed))
	f.Add([]byte("Content-Type: multipart/x; boundary=B\n\n--B\n\n--B\n--B--"))
	f.Fuzz(func(t *testing.T, b []byte) {
		d := NewDraft(b)
		d.EditText(func(s string, _ bool) string { return s })
		if out := d.Bytes(); !bytes.Equal(out, Normalize(out)) || len(d.Changed) != 0 {
			t.Fatalf("%q", out)
		}
		before := d.Bytes()
		d.EditText(func(s string, _ bool) string { return s + "!" })
		if len(d.Changed) == 0 && !bytes.Equal(before, d.Bytes()) {
			t.Fatal("changed without saying so")
		}
		d.Set("Subject", "x")
		Read(d.Bytes())
	})
}
