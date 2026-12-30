package rules

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
)

const mail = "From: Shop <shop@example.com>\r\nTo: b@example.com\r\nSubject: Order 12\r\nX-Kind: invoice\r\nContent-Type: multipart/mixed; boundary=B\r\n\r\n--B\r\n\r\nTotal: 5 $\r\n--B\r\nContent-Disposition: attachment; filename=Bill.PDF\r\n\r\nx\r\n--B--\r\n"

var env = Envelope{Listener: "Main", Tag: "office", Client: "Printer", Auth: "address", MailFrom: "shop@example.com", IP: netip.MustParseAddr("192.0.2.9"), To: []string{"a@one.example", "b@two.example", "c@one.example"}}

func rule(t *testing.T, id int64, c Conditions, a ...Action) *Rule {
	t.Helper()
	r, err := Compile(id, "r", c, a)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestConditions(t *testing.T) {
	for _, x := range []struct {
		c    Condition
		want bool
	}{
		{Condition{Field: "listener", Op: "is", Value: "main"}, true},
		{Condition{Field: "tag", Op: "wildcard", Value: "off*"}, true},
		{Condition{Field: "client", Op: "regex", Value: "^print"}, true},
		{Condition{Field: "ip", Op: "network", Value: "192.0.2.0/24"}, true},
		{Condition{Field: "ip", Op: "network", Value: "192.0.2.8"}, false},
		{Condition{Field: "auth", Op: "is", Value: "password", Not: true}, true},
		{Condition{Field: "from", Op: "is", Value: "shop@example.com"}, true},
		{Condition{Field: "subject", Op: "contains", Value: "ORDER"}, true},
		{Condition{Field: "header", Header: "x-kind", Op: "is", Value: "Invoice"}, true},
		{Condition{Field: "header", Header: "X-None", Op: "exists"}, false},
		{Condition{Field: "attachment", Op: "wildcard", Value: "*.pdf"}, true},
		{Condition{Field: "attachment", Op: "exists", Not: true}, false},
		{Condition{Field: "body", Op: "contains", Value: "total: 5"}, true},
		{Condition{Field: "size", Op: "over", Value: "1"}, false},
		{Condition{Field: "size", Op: "under", Value: "1"}, true},
	} {
		r := rule(t, 1, Conditions{List: []Condition{x.c}})
		if got := Plan([]*Rule{r}, nil, env, []byte(mail))[0].Route == r; got != x.want {
			t.Errorf("%+v: %v", x.c, got)
		}
	}
	yes, no := Condition{Field: "tag", Op: "is", Value: "office"}, Condition{Field: "tag", Op: "is", Value: "x"}
	for _, c := range []Conditions{{Any: true, List: []Condition{no, yes}}, {List: []Condition{yes, yes}}, {}} {
		if Plan([]*Rule{rule(t, 1, c)}, nil, env, []byte(mail))[0].Route == nil {
			t.Error(c)
		}
	}
	if Plan([]*Rule{rule(t, 1, Conditions{List: []Condition{yes, no}})}, nil, env, []byte(mail))[0].Route != nil {
		t.Error("all must match")
	}
}

func TestPlanSplitsRecipients(t *testing.T) {
	one := rule(t, 1, Conditions{List: []Condition{{Field: "recipient", Op: "wildcard", Value: "*@one.example"}}})
	rest := rule(t, 2, Conditions{})
	mark := rule(t, 3, Conditions{List: []Condition{{Field: "recipient", Op: "is", Value: "c@one.example"}}}, Action{Kind: "subject_prefix", Value: "[C] "})
	ps := Plan([]*Rule{one, rest}, []*Rule{mark}, env, []byte(mail))
	if len(ps) != 3 || ps[0].Route != one || ps[1].Route != rest || ps[0].Content != nil || !strings.Contains(string(ps[2].Content), "Subject: [C] Order 12\r\n") {
		t.Fatalf("%+v", ps)
	}
}

func TestActions(t *testing.T) {
	r := rule(t, 1, Conditions{},
		Action{Kind: "header_remove", Header: "X-Kind"},
		Action{Kind: "header_remove", Header: "X-None"},
		Action{Kind: "header_set", Header: "Reply-To", Value: "Büro <office@example.com>"},
		Action{Kind: "header_replace", Header: "From", Find: "shop@", Value: "store@"},
		Action{Kind: "subject_replace", Find: `(\d+)`, Regex: true, Value: "no. $1"},
		Action{Kind: "envelope", Value: "bounce@example.com"},
		Action{Kind: "bcc", Value: "archive@example.com"},
		Action{Kind: "body_replace", Find: "5 $", Value: "$1 <b>"},
		Action{Kind: "body_append", Value: "Bye"},
	)
	p := Plan(nil, []*Rule{r}, env, []byte(mail))[0]
	got := string(p.Content)
	for _, want := range []string{"From: Shop <store@example.com>\r\n", "Subject: Order no. 12\r\n", "Reply-To: =?utf-8?q?B=C3=BCro?= <office@example.com>\r\n", "Total: $1 <b>\r\n\r\nBye", "filename=Bill.PDF\r\n\r\nx\r\n--B--\r\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "X-Kind") || p.MailFrom != "bounce@example.com" || !slices.Contains(p.To, "archive@example.com") || len(p.Edits) != 9 || !p.Edits[1].Same {
		t.Errorf("%+v", p.Edits)
	}
	html := "Content-Type: text/html\r\n\r\n<html><body>A &amp; B</body></html>"
	r = rule(t, 1, Conditions{}, Action{Kind: "body_replace", Find: "A & B", Value: "<C>"}, Action{Kind: "body_append", Value: "x < y"})
	if got := string(Plan(nil, []*Rule{r}, env, []byte(html))[0].Content); !strings.Contains(got, "&lt;C&gt;<p>x &lt; y</p></body>") {
		t.Error(got)
	}
}

// Without conditions, a rule replaces the sender that people see and the one that servers use.
func TestSender(t *testing.T) {
	with := func(from, mailFrom string, a ...Action) Parcel {
		e := env
		e.MailFrom = mailFrom
		return Plan(nil, []*Rule{rule(t, 1, Conditions{}, a...)}, e, []byte(from+"Subject: x\r\n\r\nHi\r\n"))[0]
	}
	to := Action{Kind: "sender", Value: "me@home.example"}
	for _, x := range []struct{ from, want string }{
		{"From: Shop <shop@example.com>\r\n", `From: "Shop" <me@home.example>`},
		{"From: shop@example.com\r\n", "From: me@home.example"},
		{"From: =?utf-8?q?M=C3=BCller=2C_A?= <a@example.com>\r\nSender: b@example.com\r\n", "From: =?utf-8?b?TcO8bGxlciwgQQ==?= <me@home.example>"},
		{"From: root\r\n", "From: me@home.example"},
		{"From: Cron Job <root@>\r\n", `From: "Cron Job" <me@home.example>`},
		{"From: a@example.com, b@example.com\r\n", "From: me@home.example"},
		{"", "From: me@home.example"},
	} {
		p := with(x.from, "shop@example.com", to)
		if got := string(p.Content); !strings.Contains(got, x.want+"\r\n") || strings.Contains(got, "Sender:") || strings.Count(got, "From:") != 1 || p.MailFrom != "me@home.example" {
			t.Errorf("%q: %q %s", x.from, got, p.MailFrom)
		}
	}
	if p := with("From: Me <me@home.example>\r\n", "me@home.example", to); p.Content != nil || len(p.Edits) != 1 || !p.Edits[0].Same {
		t.Errorf("%+v", p)
	}
	if p := with("From: Me <me@home.example>\r\n", "other@example.com", to); p.MailFrom != "me@home.example" || len(p.Edits) != 1 || p.Edits[0].Kind != "envelope" {
		t.Errorf("%+v", p)
	}
	if p := with("From: a@example.com\r\n", "", to); p.MailFrom != "" || !strings.Contains(string(p.Content), "From: me@home.example") {
		t.Errorf("a bounce: %+v", p)
	}
	if p := with("From: a@example.com\r\n", "a@example.com", Action{Kind: "sender_name", Value: "Büro"}); !strings.Contains(string(p.Content), "From: =?utf-8?q?B=C3=BCro?= <a@example.com>\r\n") || p.MailFrom != "a@example.com" {
		t.Errorf("%s", p.Content)
	}
}

func TestWholeSubjectAndBody(t *testing.T) {
	both := "Subject: One\r\nContent-Type: multipart/alternative; boundary=B\r\n\r\n--B\r\n\r\nOld\r\n--B\r\nContent-Type: text/html\r\n\r\n<html><body class=\"a\"><b>Old</b></body></html>\r\n--B--\r\n"
	for name, x := range map[string]struct {
		a          []Action
		want, gone []string
	}{
		"around":  {[]Action{{Kind: "subject_prefix", Value: "[A] "}, {Kind: "subject_append", Value: " (B)"}, {Kind: "body_prepend", Value: "1 < 2"}, {Kind: "body_append", Value: "End"}}, []string{"Subject: [A] One (B)\r\n", "\r\n1 < 2\r\n\r\nOld\r\n\r\nEnd", "<body class=3D\"a\"><p>1 &lt; 2</p><b>Old</b><p>End</p></body>"}, nil},
		"replace": {[]Action{{Kind: "subject_set", Value: "Two"}, {Kind: "body_set", Value: "New"}, {Kind: "reply_to", Value: "r@example.com"}}, []string{"Subject: Two\r\n", "\r\nNew\r\n", "<p>New</p>", "Reply-To: r@example.com\r\n"}, []string{"Old", "One"}},
		"html":    {[]Action{{Kind: "body_set", Value: "<i>New</i>", In: "html"}}, []string{"\r\nOld\r\n", "<i>New</i>"}, []string{"<b>Old"}},
	} {
		got := string(Plan(nil, []*Rule{rule(t, 1, Conditions{}, x.a...)}, env, []byte(both))[0].Content)
		for _, w := range x.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: no %q in\n%s", name, w, got)
			}
		}
		for _, w := range x.gone {
			if strings.Contains(got, w) {
				t.Errorf("%s: still %q in\n%s", name, w, got)
			}
		}
	}
}

func TestCompileRefuses(t *testing.T) {
	for want, x := range map[string]struct {
		c []Condition
		a []Action
	}{
		"conditions.0.value: not_a_pattern": {c: []Condition{{Field: "subject", Op: "regex", Value: "("}}},
		"conditions.0.op: not_usable":       {c: []Condition{{Field: "ip", Op: "is", Value: "1"}}},
		"actions.0.header: fixed":           {a: []Action{{Kind: "header_set", Header: "Content-Type", Value: "x"}}},
		"actions.0.header: use_bcc":         {a: []Action{{Kind: "header_add", Header: "Bcc", Value: "a@b"}}},
		"actions.0.header: not_a_header":    {a: []Action{{Kind: "header_add", Header: "X\r\nY", Value: "a"}}},
		"actions.0.value: not_usable":       {a: []Action{{Kind: "header_add", Header: "X", Value: "a\r\nBcc: b"}}},
		"actions.0.value: not_an_address":   {a: []Action{{Kind: "sender", Value: "nobody"}}},
	} {
		_, err := Compile(1, "r", Conditions{List: x.c}, x.a)
		var p *Problem
		if !errors.As(err, &p) || p.Error() != want {
			t.Errorf("%s: %v", want, err)
		}
	}
}
