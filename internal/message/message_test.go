package message

import (
	"strings"
	"testing"
	"time"
)

const sample = "Subject: =?utf-8?q?Gr=C3=BC=C3=9Fe?=\r\nBcc: secret@example.com,\r\n more@example.com\r\nFrom: A <a@example.com>\r\nAuthorization: Bearer abc\r\n x\r\n\r\nBcc: body stays\r\n.\r\n"

func TestInspectAndOutgoing(t *testing.T) {
	in := Inspect([]byte(sample))
	if in.Subject != "Grüße" || in.From != "A <a@example.com>" || in.MessageID != "" || in.HasDate || !in.Secrets {
		t.Fatalf("%+v", in)
	}
	added, id := Added(in, Hop{Helo: "evil\r\nX: y (", IP: "192.0.2.1", Host: "relay.example", Trace: "abc", At: time.Unix(0, 0).UTC()})
	if !strings.Contains(added, "Message-ID: "+id) || !strings.Contains(added, "from evilX:y ([192.0.2.1])") || !strings.Contains(added, "Date: ") {
		t.Fatal(added)
	}
	out := string(Outgoing([]byte(sample), added))
	if strings.Contains(out, "secret@") || strings.Contains(out, "more@") || !strings.HasSuffix(out, "\r\n\r\nBcc: body stays\r\n.\r\n") {
		t.Fatal(out)
	}
	// Apart from that, nothing may change, or signatures would break.
	plain := "Subject:  odd   spacing\r\nDKIM-Signature: v=1;\r\n\tb=abc\r\n\r\nbody \r\n"
	if got := string(Outgoing([]byte(plain), "X: y\r\n")); got != "X: y\r\n"+plain {
		t.Fatalf("%q", got)
	}
	again := Inspect([]byte(out))
	if again.Received != 1 || len(again.Traces) != 1 || again.Traces[0] != "abc" || again.MessageID != id {
		t.Fatalf("%+v", again)
	}
}

func TestOddMail(t *testing.T) {
	for in, want := range map[string]string{
		"just text\nand more":       "H: 1\r\n\r\njust text\r\nand more",
		"Subject: x\n\nhi\n.\nMAIL": "H: 1\r\nSubject: x\r\n\r\nhi\r\n.\r\nMAIL",
		"a\rb":                      "H: 1\r\n\r\na\r\nb",
		"Subject: only":             "H: 1\r\nSubject: only\r\n",
		"":                          "H: 1\r\n\r\n",
		"\r\nbody":                  "H: 1\r\n\r\nbody",
	} {
		if got := string(Outgoing([]byte(in), "H: 1\r\n")); got != want && got != want+"\r\n" {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestRedact(t *testing.T) {
	got := string(Redact([]byte(sample)))
	if strings.Contains(got, "abc") || !strings.Contains(got, "Authorization: [redacted]\r\n\r\nBcc") {
		t.Fatal(got)
	}
}

func TestValidAddress(t *testing.T) {
	for s, want := range map[string]bool{"a@b": true, "a@[192.0.2.1]": true, "a@[x]": false, "@b": false, "a@": false, "a": false, "a b@c": false, "a@b\r\n": false} {
		if ValidAddress(s) != want {
			t.Error(s)
		}
	}
}

func FuzzOutgoing(f *testing.F) {
	f.Add([]byte(sample))
	f.Add([]byte(" x: y\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		Inspect(b)
		Redact(b)
		out := string(Outgoing(b, "H: 1\r\n"))
		if !strings.HasPrefix(out, "H: 1\r\n") || strings.Contains(strings.ReplaceAll(out, "\r\n", ""), "\n") {
			t.Fatalf("%q", out)
		}
	})
}
