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
		Action{Kind: "sender", Value: "bounce@example.com"},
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
	if strings.Contains(got, "X-Kind") || p.MailFrom != "bounce@example.com" || !slices.Contains(p.To, "archive@example.com") || len(p.Edits) != 8 {
		t.Errorf("%+v", p.Edits)
	}
	html := "Content-Type: text/html\r\n\r\n<html><body>A &amp; B</body></html>"
	r = rule(t, 1, Conditions{}, Action{Kind: "body_replace", Find: "A & B", Value: "<C>"}, Action{Kind: "body_append", Value: "x < y"})
	if got := string(Plan(nil, []*Rule{r}, env, []byte(html))[0].Content); !strings.Contains(got, "&lt;C&gt;<p>x &lt; y</p></body>") {
		t.Error(got)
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
