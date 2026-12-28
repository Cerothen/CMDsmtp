package relay

import (
	"context"
	"encoding/json"
	"net/netip"
	"slices"
	"strings"

	"github.com/Cerothen/CMDsmtp/internal/message"
	"github.com/Cerothen/CMDsmtp/internal/rules"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

// loadRules gets the rules that are turned on ready. One that can't be used is left out and logged; the
// interface saves only rules that can.
func (r *Relay) loadRules(ctx context.Context, s *state) error {
	routes, err := r.Core.Routes(ctx)
	if err != nil {
		return err
	}
	s.routeOf = map[int64]store.Route{}
	for _, x := range routes {
		if !x.Enabled {
			continue
		}
		c, err := rules.Compile(x.ID, x.Name, x.Conditions, nil)
		if err != nil {
			r.Log.Error("routing rule can't be used", "rule", x.Name, "error", err)
			continue
		}
		s.routes = append(s.routes, c)
		s.routeOf[x.ID] = x
	}
	transforms, err := r.Core.Transforms(ctx)
	if err != nil {
		return err
	}
	for _, x := range transforms {
		if !x.Enabled {
			continue
		}
		c, err := rules.Compile(x.ID, x.Name, x.Conditions, x.Actions)
		if err != nil {
			r.Log.Error("transform rule can't be used", "rule", x.Name, "error", err)
			continue
		}
		s.transforms = append(s.transforms, c)
	}
	return nil
}

// record is what the interface shows about the work of the transform rules.
type record struct {
	Edits []rules.Edit `json:"edits"`
	Notes []string     `json:"notes"`
}

type prepared struct {
	added, messageID string
	ways             []way
}

type way struct {
	store.Way
	parcel rules.Parcel
}

// prepare decides everything about a new mail. The test of a mail uses it too, so both give the same bytes.
func (r *Relay) prepare(st *state, original []byte, env rules.Envelope, hop message.Hop) prepared {
	var p prepared
	p.added, p.messageID = message.Added(message.Inspect(original), hop)
	for _, x := range rules.Plan(st.routes, st.transforms, env, original) {
		w := way{store.Way{To: x.To, State: store.Queued, GiveUp: GiveUp, Refused: map[string]string{}, MailFrom: x.MailFrom, Content: x.Content, Uncertain: "same"}, x}
		destination := "default"
		if x.Route != nil {
			route := st.routeOf[x.Route.ID]
			destination, w.Route, w.Uncertain = route.Destination, route.Name, route.Uncertain
			switch {
			case destination == "capture":
				w.State = store.Captured
			case destination == "provider" && route.ProviderID != nil:
				w.Provider = *route.ProviderID
			case destination == "group" && route.GroupID != nil:
				w.Group = *route.GroupID
			}
		}
		if destination == "default" {
			if g := st.defaultGroup(); g != nil {
				w.Group = g.ID
			}
		}
		if w.State != store.Captured {
			for _, to := range w.To {
				if s, ok := st.suppressedFor(to); ok {
					w.Refused[to] = "On the suppression list: " + s.Reason
				}
			}
		}
		if len(x.Edits)+len(x.Notes) > 0 {
			b, _ := json.Marshal(record{x.Edits, x.Notes})
			w.Edits = string(b)
		}
		content := x.Content
		if content == nil {
			content = original
		}
		var err error
		if w.Signature, err = st.signature(content, p.added); err != nil {
			r.Log.Error("mail not signed", "error", err) // better without a signature than not at all
		}
		p.ways = append(p.ways, w)
	}
	return p
}

// sendable says whether anybody could send this. A provider that is off is replaced by the usual way.
func (s *state) sendable(w store.Way) bool {
	if w.Provider != 0 && s.provider(w.Provider) != nil {
		return true
	}
	if w.Group != 0 {
		g := s.group(w.Group)
		return g != nil && s.groupWorks(g)
	}
	return s.provider(0) != nil
}

// Sample is a mail that somebody tries the rules with.
type Sample struct {
	Listener, Client int64
	IP               netip.Addr
	Auth, MailFrom   string
	To               []string
	Original         []byte
}

// Outcome is what would happen to it, for some of its recipients.
type Outcome struct {
	To       []string          `json:"to"`
	Route    string            `json:"route"`
	State    string            `json:"state"`
	Provider string            `json:"provider"`
	Group    string            `json:"group"`
	MailFrom string            `json:"mailFrom"`
	Refused  map[string]string `json:"refused"`
	Edits    []rules.Edit      `json:"edits"`
	// Notes are codes; besides those of the rules: "no_provider" and "sender", if the provider may not accept it.
	Notes []string `json:"notes"`
	Bytes []byte   `json:"-"`
}

// Try shows what the rules make of a mail. Nothing is sent or stored.
func (r *Relay) Try(x Sample) ([]Outcome, error) {
	st := r.state.Load()
	env := rules.Envelope{Auth: x.Auth, MailFrom: x.MailFrom, IP: x.IP, To: x.To}
	if l, ok := st.listeners[x.Listener]; ok {
		env.Listener, env.Tag = l.Name, l.Tag
	}
	c := st.clients.byID(x.Client)
	if c != nil {
		env.Client = c.Name
	}
	p := r.prepare(st, x.Original, env, message.Hop{Helo: "test", IP: x.IP.String(), Host: st.host, Trace: r.instance, Auth: x.Auth != "address", At: r.now()})
	out := []Outcome{}
	for _, w := range p.ways {
		if c != nil && c.Capture {
			w.State, w.Refused = store.Captured, map[string]string{}
		}
		content := w.Content
		if content == nil {
			content = x.Original
		}
		o := Outcome{To: w.To, Route: w.Route, State: w.State, MailFrom: w.MailFrom, Refused: w.Refused, Edits: w.parcel.Edits, Notes: slices.Clone(w.parcel.Notes), Bytes: message.Outgoing(content, w.Signature+p.added)}
		if w.State != store.Captured {
			first := st.provider(w.Provider)
			if first == nil {
				first = st.provider(0)
			}
			if g := st.group(w.Group); g != nil && w.Group != 0 {
				o.Group = g.Name
				first = nil
				for _, id := range g.Providers {
					if first = st.provider(id); first != nil {
						break
					}
				}
			}
			if first == nil {
				o.Notes = append(o.Notes, "no_provider")
			} else {
				o.Provider = first.Name
				if !accepts(first.Senders, headerFrom(content)) {
					o.Notes = append(o.Notes, "sender")
				}
			}
		}
		out = append(out, o)
	}
	return out, nil
}

func headerFrom(b []byte) string {
	for _, v := range message.NewDraft(b).Header("From") {
		return rules.Mailbox(v)
	}
	return ""
}

func accepts(senders, from string) bool {
	list := strings.Fields(strings.ToLower(senders))
	from = strings.ToLower(from)
	return len(list) == 0 || slices.ContainsFunc(list, func(s string) bool {
		return s == from || strings.HasPrefix(s, "*@") && strings.HasSuffix(from, s[1:])
	})
}
