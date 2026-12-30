// Package rules decides where a mail goes and how it is changed. It does no input or output, so that a
// test in the web interface gives exactly what a delivery would.
package rules

import (
	"bytes"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Cerothen/CMDsmtp/internal/message"
)

// Condition compares one thing about a mail with a value.
type Condition struct {
	Field string `json:"field"`
	// Header is the name for the field "header".
	Header string `json:"header,omitempty"`
	Op     string `json:"op"`
	Value  string `json:"value"`
	Not    bool   `json:"not,omitempty"`
}

// Conditions of a rule. Without any, it matches every mail.
type Conditions struct {
	Any  bool        `json:"any"`
	List []Condition `json:"list"`
}

// Action is one change by a transform rule.
type Action struct {
	Kind   string `json:"kind"`
	Header string `json:"header,omitempty"`
	Find   string `json:"find,omitempty"`
	Regex  bool   `json:"regex,omitempty"`
	Value  string `json:"value,omitempty"`
	// In limits a change of the body to "text" or "html". In "html", the value is HTML itself.
	In string `json:"in,omitempty"`
}

var texts = []string{"is", "contains", "wildcard", "regex"}

// Fields are the things that conditions know, with their ways to compare.
var Fields = map[string][]string{
	"listener": texts, "tag": texts, "client": texts, "ip": {"network"}, "auth": {"is"}, "sender": texts, "from": texts, "recipient": texts,
	"subject": texts, "header": append([]string{"exists"}, texts...), "attachment": append([]string{"exists"}, texts...), "body": {"contains", "regex"}, "size": {"over", "under"},
}

// Kinds are the changes that transform rules can make.
var Kinds = []string{
	"subject_prefix", "subject_append", "subject_set", "subject_replace", "body_prepend", "body_append", "body_set", "body_replace",
	"sender", "sender_name", "envelope", "reply_to", "bcc", "header_set", "header_add", "header_replace", "header_remove",
}

// Envelope is what is known besides the mail itself.
type Envelope struct {
	Listener, Tag, Client, Auth, MailFrom string
	IP                                    netip.Addr
	To                                    []string
}

// Rule is ready to be used: its patterns are compiled.
type Rule struct {
	ID    int64
	Name  string
	any   bool
	conds []cond
	acts  []act
}

type cond struct {
	Condition
	match func(string) bool
	net   netip.Prefix
	size  int
}

type act struct {
	Action
	find *regexp.Regexp
	with string
}

// Problem names the part of a rule that is wrong, as a path into its JSON.
type Problem struct{ Path, Code string }

func (p *Problem) Error() string { return p.Path + ": " + p.Code }

func pattern(s string) (*regexp.Regexp, error) {
	if len(s) > 2000 {
		return nil, fmt.Errorf("too long")
	}
	return regexp.Compile("(?i)" + s)
}

func matcher(op, v string) (func(string) bool, error) {
	switch op {
	case "is":
		return func(s string) bool { return strings.EqualFold(strings.TrimSpace(s), strings.TrimSpace(v)) }, nil
	case "contains":
		low := strings.ToLower(v)
		return func(s string) bool { return strings.Contains(strings.ToLower(s), low) }, nil
	case "wildcard":
		q := strings.ReplaceAll(strings.ReplaceAll(regexp.QuoteMeta(strings.TrimSpace(v)), `\*`, ".*"), `\?`, ".")
		re, err := regexp.Compile("(?is)^" + q + "$")
		if err != nil {
			return nil, err
		}
		return re.MatchString, nil
	case "regex":
		re, err := pattern(v)
		if err != nil {
			return nil, err
		}
		return re.MatchString, nil
	}
	return func(string) bool { return true }, nil
}

// Compile checks a rule and prepares it. The error is a *Problem.
func Compile(id int64, name string, c Conditions, actions []Action) (*Rule, error) {
	r := &Rule{ID: id, Name: name, any: c.Any}
	bad := func(list string, i int, field, code string) error {
		return &Problem{fmt.Sprintf("%s.%d.%s", list, i, field), code}
	}
	if len(c.List) > 50 {
		return nil, &Problem{"conditions", "too_many"}
	}
	for i, x := range c.List {
		k := cond{Condition: x}
		ops, ok := Fields[x.Field]
		if !ok {
			return nil, bad("conditions", i, "field", "not_usable")
		}
		if !slices.Contains(ops, x.Op) {
			return nil, bad("conditions", i, "op", "not_usable")
		}
		if x.Field == "header" && !message.ValidHeader(x.Header) {
			return nil, bad("conditions", i, "header", "not_a_header")
		}
		if x.Op != "exists" && x.Value == "" {
			return nil, bad("conditions", i, "value", "required")
		}
		var err error
		switch x.Op {
		case "network":
			if k.net, err = netip.ParsePrefix(strings.TrimSpace(x.Value)); err != nil {
				var a netip.Addr
				if a, err = netip.ParseAddr(strings.TrimSpace(x.Value)); err == nil {
					k.net = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
				}
			}
			if err != nil {
				return nil, bad("conditions", i, "value", "not_a_network")
			}
		case "over", "under":
			if k.size, err = strconv.Atoi(strings.TrimSpace(x.Value)); err != nil || k.size < 0 || k.size > 1<<20 {
				return nil, bad("conditions", i, "value", "not_a_number")
			}
		default:
			if k.match, err = matcher(x.Op, x.Value); err != nil {
				return nil, bad("conditions", i, "value", "not_a_pattern")
			}
		}
		r.conds = append(r.conds, k)
	}
	if len(actions) > 50 {
		return nil, &Problem{"actions", "too_many"}
	}
	for i, x := range actions {
		a := act{Action: x, with: x.Value}
		if !slices.Contains(Kinds, x.Kind) {
			return nil, bad("actions", i, "kind", "not_usable")
		}
		if strings.HasPrefix(x.Kind, "header_") {
			if !message.ValidHeader(x.Header) {
				return nil, bad("actions", i, "header", "not_a_header")
			}
			if message.Fixed(x.Header) {
				return nil, bad("actions", i, "header", "fixed")
			}
		}
		inBody := strings.HasPrefix(x.Kind, "body_")
		if !slices.Contains([]string{"", "text", "html"}, x.In) {
			return nil, bad("actions", i, "in", "not_usable")
		}
		if len(x.Value) > 100_000 || !inBody && (len(x.Value) > 5000 || strings.ContainsAny(x.Value, "\r\n")) {
			return nil, bad("actions", i, "value", "not_usable")
		}
		low := strings.ToLower(x.Header)
		switch x.Kind {
		case "header_set", "header_add":
			if x.Value == "" {
				return nil, bad("actions", i, "value", "required")
			}
			if low == "bcc" {
				return nil, bad("actions", i, "header", "use_bcc")
			}
			if slices.Contains([]string{"from", "sender", "reply-to", "to", "cc"}, low) && !message.ValidAddresses(x.Value) {
				return nil, bad("actions", i, "value", "not_an_address")
			}
		case "sender", "envelope", "bcc":
			if !message.ValidAddress(x.Value) {
				return nil, bad("actions", i, "value", "not_an_address")
			}
		case "reply_to":
			if !message.ValidAddresses(x.Value) {
				return nil, bad("actions", i, "value", "not_an_address")
			}
		case "subject_prefix", "subject_append", "subject_set", "body_prepend", "body_append", "body_set", "sender_name":
			if x.Value == "" {
				return nil, bad("actions", i, "value", "required")
			}
		}
		if strings.HasSuffix(x.Kind, "_replace") {
			if x.Find == "" {
				return nil, bad("actions", i, "find", "required")
			}
			find := x.Find
			if !x.Regex {
				find, a.with = regexp.QuoteMeta(find), strings.ReplaceAll(x.Value, "$", "$$")
			}
			var err error
			if a.find, err = pattern(find); err != nil {
				return nil, bad("actions", i, "find", "not_a_pattern")
			}
		}
		r.acts = append(r.acts, a)
	}
	return r, nil
}

// Mailbox gives the address itself of a header such as "A <a@example.com>".
func Mailbox(s string) string {
	if i, j := strings.LastIndexByte(s, '<'), strings.LastIndexByte(s, '>'); i >= 0 && j > i {
		return s[i+1 : j]
	}
	return strings.TrimSpace(s)
}

// facts reads the slow things about a mail only when a rule asks, and once.
type facts struct {
	Envelope
	d     *message.Draft
	size  int
	files []string
	text  *string
	read  bool
}

func (f *facts) values(c cond, to string) []string {
	switch c.Field {
	case "listener":
		return []string{f.Listener}
	case "tag":
		return []string{f.Tag}
	case "client":
		return []string{f.Client}
	case "auth":
		return []string{f.Auth}
	case "sender":
		return []string{f.MailFrom}
	case "recipient":
		return []string{to}
	case "from":
		h := f.d.Header("From")
		for i := range h {
			h[i] = Mailbox(h[i])
		}
		return h
	case "subject":
		if h := f.d.Header("Subject"); len(h) > 0 {
			return h
		}
		return []string{""}
	case "header":
		return f.d.Header(c.Header)
	case "attachment":
		if !f.read {
			f.files, f.read = f.d.Attachments(), true
		}
		return f.files
	case "body":
		if f.text == nil {
			t := f.d.Text()
			f.text = &t
		}
		return []string{*f.text}
	}
	return nil
}

func (r *Rule) matches(f *facts, to string) bool {
	if len(r.conds) == 0 {
		return true
	}
	for _, c := range r.conds {
		var ok bool
		switch c.Field {
		case "ip":
			ok = f.IP.IsValid() && c.net.Contains(f.IP.Unmap())
		case "size":
			if c.Op == "over" {
				ok = f.size > c.size<<10
			} else {
				ok = f.size < c.size<<10
			}
		default:
			ok = slices.ContainsFunc(f.values(c, to), c.match)
		}
		ok = ok != c.Not
		if ok == r.any {
			return ok
		}
	}
	return !r.any
}

// Edit says what one action changed.
type Edit struct {
	Rule   string `json:"rule"`
	Kind   string `json:"kind"`
	Header string `json:"header,omitempty"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	// Same: the rule matched, but there was nothing to change.
	Same bool `json:"same,omitempty"`
}

// Parcel is a part of the recipients with the same way and the same content.
type Parcel struct {
	To []string
	// Route is the routing rule that matched, or nil.
	Route *Rule
	// Content is the changed mail, or nil if it stays as it came.
	Content  []byte
	MailFrom string
	Edits    []Edit
	// Notes: "sealed" and "too_long" say why the body wasn't changed, "dkim" that a signature broke.
	Notes []string
}

// Plan sorts the recipients by the first routing rule that matches and by the transform rules that match,
// and makes the changes. Conditions always look at the mail as it came.
func Plan(routes, transforms []*Rule, e Envelope, original []byte) []Parcel {
	f := &facts{Envelope: e, d: message.NewDraft(original), size: len(original)}
	var out []Parcel
	var chosen [][]*Rule
	for _, to := range e.To {
		var route *Rule
		if i := slices.IndexFunc(routes, func(r *Rule) bool { return r.matches(f, to) }); i >= 0 {
			route = routes[i]
		}
		var ts []*Rule
		for _, t := range transforms {
			if t.matches(f, to) {
				ts = append(ts, t)
			}
		}
		at := -1
		for i := range out {
			if out[i].Route == route && slices.Equal(chosen[i], ts) {
				at = i
			}
		}
		if at < 0 {
			at = len(out)
			out, chosen = append(out, Parcel{Route: route, MailFrom: e.MailFrom}), append(chosen, ts)
		}
		if !slices.Contains(out[at].To, to) {
			out[at].To = append(out[at].To, to)
		}
	}
	for i := range out {
		if len(chosen[i]) > 0 {
			out[i].transform(original, chosen[i])
		}
	}
	return out
}

func (p *Parcel) transform(original []byte, ts []*Rule) {
	d := message.NewDraft(original)
	for _, t := range ts {
		for _, a := range t.acts {
			p.apply(d, t, a)
		}
	}
	p.Notes = d.Notes
	if d.Broken() {
		p.Notes = append(p.Notes, "dkim")
	}
	if len(d.Changed) > 0 {
		if b := d.Bytes(); !bytes.Equal(b, message.Normalize(original)) {
			p.Content = b
		}
	}
}

func (p *Parcel) apply(d *message.Draft, t *Rule, a act) {
	name := a.Header
	switch {
	case strings.HasPrefix(a.Kind, "subject_"):
		name = "Subject"
	case strings.HasPrefix(a.Kind, "sender"):
		name = "From"
	case a.Kind == "reply_to":
		name = "Reply-To"
	}
	before, changed := d.Raw(name), true
	replace := func(s string) string { return a.find.ReplaceAllString(s, a.with) }
	e := Edit{Rule: t.Name, Kind: a.Kind, Header: name}
	var more []Edit
	switch a.Kind {
	case "header_set", "subject_set", "reply_to":
		if changed = len(d.Header(name)) != 1 || before != a.Value; changed {
			d.Set(name, a.Value)
		}
	case "header_add":
		d.Add(name, a.Value)
	case "header_remove":
		changed = d.Remove(name)
	case "header_replace", "subject_replace":
		changed = d.Edit(name, replace)
	case "subject_prefix":
		if len(d.Header(name)) == 0 {
			d.Set(name, a.Value)
		} else {
			changed = d.Edit(name, func(s string) string {
				if strings.HasPrefix(s, a.Value) {
					return s // an answer to a mail that has it already
				}
				return a.Value + s
			})
		}
	case "subject_append":
		if len(d.Header(name)) == 0 {
			d.Set(name, a.Value)
		} else {
			changed = d.Edit(name, func(s string) string {
				if strings.HasSuffix(s, strings.TrimRight(a.Value, " ")) {
					return s
				}
				return s + a.Value
			})
		}
	case "sender":
		changed = d.SetFrom(a.Value, "")
		// A Sender header with the old address would show as "on behalf of".
		if old := d.Raw("Sender"); changed && d.Remove("Sender") {
			more = append(more, Edit{Rule: t.Name, Kind: "header_remove", Header: "Sender", Before: old})
		}
		if old := p.MailFrom; p.returnTo(a.Value) {
			more = append(more, Edit{Rule: t.Name, Kind: "envelope", Before: old, After: a.Value})
		}
	case "sender_name":
		changed = d.SetFrom("", a.Value)
	case "envelope":
		e.Before = p.MailFrom
		if changed = p.returnTo(a.Value); changed {
			e.After = a.Value
		}
	case "bcc":
		if changed = !slices.ContainsFunc(p.To, func(x string) bool { return strings.EqualFold(x, a.Value) }); changed {
			p.To = append(p.To, a.Value)
			e.After = a.Value
		}
	case "body_replace":
		changed = d.EditText(func(s string, isHTML bool) string {
			switch {
			case a.In == "text" && isHTML || a.In == "html" && !isHTML:
				return s
			case isHTML && a.In == "":
				find := a.find
				if !a.Regex {
					find = regexp.MustCompile("(?i)" + regexp.QuoteMeta(message.AsHTML(a.Find)))
				}
				return find.ReplaceAllString(s, message.AsHTML(a.with))
			}
			return replace(s)
		})
		e.Before, e.After = a.Find, a.Value
	case "body_append":
		changed = d.EditText(func(s string, isHTML bool) string {
			switch {
			case a.In == "text" && isHTML || a.In == "html" && !isHTML:
				return s
			case isHTML:
				add := a.asHTML()
				if at := strings.LastIndex(strings.ToLower(s), "</body>"); at >= 0 && len(strings.ToLower(s)) == len(s) {
					return s[:at] + add + s[at:]
				}
				return s + add
			}
			return strings.TrimRight(s, "\r\n") + "\r\n\r\n" + a.Value + "\r\n"
		})
		e.After = a.Value
	case "body_prepend":
		changed = d.EditText(func(s string, isHTML bool) string {
			switch {
			case a.In == "text" && isHTML || a.In == "html" && !isHTML:
				return s
			case isHTML:
				at := 0
				for _, start := range starts {
					if m := start.FindStringIndex(s); m != nil {
						at = m[1]
						break
					}
				}
				return s[:at] + a.asHTML() + s[at:]
			}
			return a.Value + "\r\n\r\n" + s
		})
		e.After = a.Value
	case "body_set":
		done := map[bool]bool{} // a mail can have its text in several pieces: the first gets the new one
		changed = d.EditText(func(s string, isHTML bool) string {
			switch {
			case a.In == "text" && isHTML || a.In == "html" && !isHTML:
				return s
			case done[isHTML]:
				return ""
			}
			done[isHTML] = true
			if isHTML {
				return a.asHTML()
			}
			return a.Value + "\r\n"
		})
		e.After = a.Value
	}
	switch {
	case !changed:
		e.Same, e.Before, e.After = true, "", ""
	case e.Header != "":
		e.Before, e.After = before, d.Raw(name)
	}
	if changed || len(more) == 0 {
		p.Edits = append(p.Edits, e)
	}
	p.Edits = append(p.Edits, more...)
}

// starts are the places in HTML after which its content begins, the best one first.
var starts = []*regexp.Regexp{regexp.MustCompile(`(?i)<body(\s[^>]*)?>`), regexp.MustCompile(`(?i)</head\s*>`), regexp.MustCompile(`(?i)<html(\s[^>]*)?>`), regexp.MustCompile(`(?i)^\s*<!doctype[^>]*>`)}

// asHTML is the value as it goes into HTML.
func (a act) asHTML() string {
	if a.In == "html" {
		return a.Value
	}
	return "<p>" + message.AsHTML(a.Value) + "</p>"
}

// returnTo changes the address that gets a notice of failure. A bounce keeps its empty one, so that no
// notices about notices are sent.
func (p *Parcel) returnTo(address string) bool {
	if p.MailFrom == "" || p.MailFrom == address {
		return false
	}
	p.MailFrom = address
	return true
}
