package api

import (
	"encoding/csv"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/Cerothen/CMDsmtp/internal/store"
)

var statColumns = map[string][]string{
	"time": {"received", "recipients", "delivered", "failed", "bytes"}, "client": {"received", "recipients", "delivered", "failed", "bytes"},
	"provider": {"attempts", "sent", "deferred", "failed", "uncertain", "delivered", "ms"}, "route": {"recipients"}, "transform": {"recipients"},
}

func (s *Server) statRows(r *http.Request) (string, []store.StatRow, error) {
	v := r.URL.Query()
	num := func(k string) int64 { n, _ := strconv.ParseInt(v.Get(k), 10, 64); return n }
	about := v.Get("about")
	from, to := num("from"), num("to")
	if to <= 0 {
		to = time.Now().Add(time.Hour).UnixMilli()
	}
	if _, ok := statColumns[about]; !ok {
		return "", nil, errNotFound
	}
	if about != "time" {
		rows, err := s.Mail.StatsByName(r.Context(), about, from, to)
		return about, rows, err
	}
	hours := num("hours")
	if hours != 1 {
		hours = 24
	}
	shift := min(max(num("shift"), -14*60), 14*60) * 60_000
	rows, err := s.Mail.StatsByTime(r.Context(), from, to, hours, shift)
	return about, rows, err
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request, u *User) error {
	_, rows, err := s.statRows(r)
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, map[string]any{"rows": rows})
}

func (s *Server) statsCSV(w http.ResponseWriter, r *http.Request, u *User) error {
	about, rows, err := s.statRows(r)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="statistics.csv"`)
	c := csv.NewWriter(w)
	c.Write(append([]string{about}, statColumns[about]...))
	for _, x := range rows {
		line := []string{cell(x.Name)}
		if about == "time" {
			line[0] = time.UnixMilli(x.At).UTC().Format(time.RFC3339)
		}
		for _, k := range statColumns[about] {
			line = append(line, strconv.FormatInt(x.Counts[k], 10))
		}
		c.Write(line)
	}
	c.Flush()
	return nil
}

// metrics reads everything when Prometheus asks, so that nothing is counted twice.
type metrics struct{ s *Server }

func desc(name, help string, labels ...string) *prometheus.Desc {
	return prometheus.NewDesc("cmdsmtp_"+name, help, labels, nil)
}

var (
	descBuild      = desc("build_info", "The running version.", "version")
	descMail       = desc("deliveries", "Deliveries that wait, by state.", "state")
	descReceived   = desc("messages_received_total", "Mails taken in, by client.", "client")
	descBytes      = desc("received_bytes_total", "Size of the mails taken in, by client.", "client")
	descRecipients = desc("recipients_total", "Recipients by client and result.", "client", "result")
	descAttempts   = desc("attempts_total", "Attempts to send, by provider and outcome.", "provider", "outcome")
	descSeconds    = desc("attempt_seconds_total", "Time spent on attempts, by provider.", "provider")
	descProvider   = desc("provider_up", "1 if a provider that is turned on isn't paused.", "provider")
	descListener   = desc("listener_up", "1 if a listener that is turned on works.", "listener")
	descSize       = desc("database_bytes", "Size of a database on the disk.", "database")
)

func (m metrics) Describe(c chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{descBuild, descMail, descReceived, descBytes, descRecipients, descAttempts, descSeconds, descProvider, descListener, descSize} {
		c <- d
	}
}

func (m metrics) Collect(c chan<- prometheus.Metric) {
	s, ctx := m.s, m.s.live.ctx
	bad := func(d *prometheus.Desc, err error) bool {
		if err != nil {
			c <- prometheus.NewInvalidMetric(d, err)
		}
		return err != nil
	}
	gauge := func(d *prometheus.Desc, v float64, labels ...string) {
		c <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v, labels...)
	}
	total := func(d *prometheus.Desc, v float64, labels ...string) {
		c <- prometheus.MustNewConstMetric(d, prometheus.CounterValue, v, labels...)
	}
	up := func(ok bool) float64 {
		if ok {
			return 1
		}
		return 0
	}
	gauge(descBuild, 1, s.Version)
	gauge(descSize, float64(s.Core.Size()), "core")
	gauge(descSize, float64(s.Mail.Size()), "mail")
	counts, err := s.Mail.Counts(ctx, time.Now().UnixMilli())
	if !bad(descMail, err) {
		for _, x := range []string{store.Held, store.Queued, store.Sending, store.Deferred} {
			gauge(descMail, float64(counts[x]), x)
		}
	}
	end := time.Now().Add(time.Hour).UnixMilli()
	clients, err := s.Mail.StatsByName(ctx, "client", 0, end)
	if !bad(descReceived, err) {
		for _, x := range clients {
			total(descReceived, float64(x.Counts["received"]), x.Name)
			total(descBytes, float64(x.Counts["bytes"]), x.Name)
			total(descRecipients, float64(x.Counts["delivered"]), x.Name, "delivered")
			total(descRecipients, float64(x.Counts["failed"]), x.Name, "failed")
		}
	}
	sent, err := s.Mail.StatsByName(ctx, "provider", 0, end)
	if !bad(descAttempts, err) {
		for _, x := range sent {
			for _, k := range []string{"sent", "deferred", "failed", "uncertain"} {
				total(descAttempts, float64(x.Counts[k]), x.Name, k)
			}
			total(descSeconds, float64(x.Counts["ms"])/1000, x.Name)
		}
	}
	providers, err := s.Core.Providers(ctx)
	if !bad(descProvider, err) {
		for _, p := range providers {
			if why, _ := s.Relay.ProviderProblem(p.ID); p.Enabled {
				gauge(descProvider, up(why == ""), p.Name)
			}
		}
	}
	listeners, err := s.Core.Listeners(ctx)
	if !bad(descListener, err) {
		for _, l := range listeners {
			if l.Enabled {
				gauge(descListener, up(s.Relay.ListenerProblem(l.ID) == ""), l.Name)
			}
		}
	}
}

// metricsPage doesn't exist for anybody who may not see it.
func (s *Server) metricsPage() http.Handler {
	reg := prometheus.NewRegistry()
	reg.MustRegister(metrics{s}, collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	page := promhttp.HandlerFor(reg, promhttp.HandlerOpts{MaxRequestsInFlight: 3})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		set := s.Relay.Settings()
		ok := set.Metrics && within(s.clientIP(r), set.MetricsNetworks)
		if token, has := bearer(r); set.Metrics && !ok && has {
			u, err := s.byToken(r, token)
			ok = err == nil && slices.Contains(u.can, mayMetrics)
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		page.ServeHTTP(w, r)
	})
}
