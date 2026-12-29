// Package config reads and writes config.yaml, which holds only what is needed before the database opens.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

type Config struct {
	UI            UI     `yaml:"ui"`
	Admin         Admin  `yaml:"admin"`
	Log           Log    `yaml:"log"`
	MasterKeyFile string `yaml:"master_key_file"`

	path string
	dir  string
	mu   sync.RWMutex // guards Admin, the only part that changes while the program runs
}

type UI struct {
	Bind           string   `yaml:"bind"`
	TLS            TLS      `yaml:"tls"`
	TrustedProxies []string `yaml:"trusted_proxies"`
}

type TLS struct {
	CertFile string `yaml:"cert_file"`
	KeyFile  string `yaml:"key_file"`
	// Automatic is on unless the file says false. The server then answers HTTPS and plain HTTP on the same port.
	Automatic *bool `yaml:"self_signed"`
}

// SelfSigned says whether the program makes the certificate of the web interface itself.
func (t TLS) SelfSigned() bool { return t.CertFile == "" && (t.Automatic == nil || *t.Automatic) }

type Admin struct {
	Username           string `yaml:"username"`
	PasswordHash       string `yaml:"password_hash"`
	MustChangePassword bool   `yaml:"must_change_password"`
}

type Log struct {
	Level      string `yaml:"level"`
	Format     string `yaml:"format"`
	File       string `yaml:"file"`
	MaxSizeMB  int    `yaml:"max_size_mb"`
	MaxAgeDays int    `yaml:"max_age_days"`
	MaxFiles   int    `yaml:"max_files"`
}

// DefaultBind lets every device in the network open the web interface.
const DefaultBind = "0.0.0.0:8025"

const template = `# CMDsmtp: what the program needs before its database opens.
# Everything else is set in the web interface. Restart after changing this file.

ui:
  # Address of the web interface. 0.0.0.0 stands for every address of this computer;
  # 127.0.0.1:8025 keeps it to this computer.
  bind: %s
  # Files in PEM format. Without them the web interface makes a self-signed certificate.
  tls:
    cert_file: ""
    key_file: ""
    # self_signed: false   # plain HTTP instead, such as behind a proxy that brings HTTPS
  # Reverse proxies whose X-Forwarded-For and X-Forwarded-Proto are believed, such as 10.0.0.2 or 10.0.0.0/24.
  trusted_proxies: []

admin:
  username: %s
  # Argon2id. "cmdsmtp reset-password" sets a new one.
  password_hash: %s
  must_change_password: true

log:
  level: info    # debug, info, warn, error
  format: text   # text, json
  file: ""       # empty: standard error only
  max_size_mb: 20
  max_age_days: 30
  max_files: 5

# Relative to the data directory. Without this file, stored credentials can't be read.
master_key_file: master.key
`

// Create writes a new config.yaml. It never replaces one.
func Create(path, dataDir, bind, username, passwordHash string) (*Config, error) {
	if _, err := os.Stat(path); err == nil {
		return nil, fmt.Errorf("%s exists already", path)
	}
	text := fmt.Sprintf(template, strconv.Quote(bind), strconv.Quote(username), strconv.Quote(passwordHash))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := writeFile(path, []byte(text)); err != nil {
		return nil, err
	}
	return Load(path, dataDir)
}

func Load(path, dataDir string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c := &Config{path: path, dir: dataDir}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if err := d.Decode(c); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	c.defaults()
	if err := c.check(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

func (c *Config) defaults() {
	set := func(p *string, v string) {
		if *p == "" {
			*p = v
		}
	}
	set(&c.UI.Bind, DefaultBind)
	set(&c.Log.Level, "info")
	set(&c.Log.Format, "text")
	set(&c.MasterKeyFile, "master.key")
}

func (c *Config) check() error {
	if err := CheckBind(c.UI.Bind); err != nil {
		return fmt.Errorf("ui.bind: %w", err)
	}
	if (c.UI.TLS.CertFile == "") != (c.UI.TLS.KeyFile == "") {
		return errors.New("ui.tls: set both cert_file and key_file, or neither")
	}
	if _, err := c.UI.Proxies(); err != nil {
		return err
	}
	if c.Admin.Username == "" || c.Admin.PasswordHash == "" {
		return errors.New(`admin: username and password_hash are needed; run "cmdsmtp reset-password"`)
	}
	if !slices.Contains([]string{"debug", "info", "warn", "error"}, c.Log.Level) {
		return fmt.Errorf("log.level: %q is not debug, info, warn or error", c.Log.Level)
	}
	if !slices.Contains([]string{"text", "json"}, c.Log.Format) {
		return fmt.Errorf("log.format: %q is not text or json", c.Log.Format)
	}
	return nil
}

func CheckBind(s string) error {
	_, port, err := net.SplitHostPort(s)
	if err != nil {
		return err
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return fmt.Errorf("%q is not a port", port)
	}
	return nil
}

// Proxies returns the trusted proxies as networks.
func (u UI) Proxies() ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, s := range u.TrustedProxies {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			a, err2 := netip.ParseAddr(s)
			if err2 != nil {
				return nil, fmt.Errorf("ui.trusted_proxies: %q is neither an address nor a network", s)
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// Resolve makes a path from the file absolute; relative ones start at the data directory.
func (c *Config) Resolve(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(c.dir, p)
}

// Superuser returns the account as it is now.
func (c *Config) Superuser() Admin {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.Admin
}

func (c *Config) Path() string      { return c.path }
func (c *Config) MasterKey() string { return c.Resolve(c.MasterKeyFile) }

// SetPassword changes the superuser's hash in the file and keeps its comments and other values.
func (c *Config) SetPassword(hash string, mustChange bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, err := os.ReadFile(c.path)
	if err != nil {
		return err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return err
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("%s: not a list of settings", c.path)
	}
	admin := child(doc.Content[0], "admin", yaml.MappingNode)
	setScalar(admin, "password_hash", "!!str", hash)
	setScalar(admin, "must_change_password", "!!bool", strconv.FormatBool(mustChange))
	var out bytes.Buffer
	e := yaml.NewEncoder(&out)
	e.SetIndent(2)
	if err := e.Encode(&doc); err != nil {
		return err
	}
	if err := writeFile(c.path, out.Bytes()); err != nil {
		return err
	}
	c.Admin.PasswordHash, c.Admin.MustChangePassword = hash, mustChange
	return nil
}

func child(m *yaml.Node, key string, kind yaml.Kind) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	n := &yaml.Node{Kind: kind}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, n)
	return n
}

func setScalar(m *yaml.Node, key, tag, value string) {
	n := child(m, key, yaml.ScalarNode)
	n.Kind, n.Tag, n.Value, n.Style = yaml.ScalarNode, tag, value, 0
	if tag == "!!str" {
		n.Style = yaml.DoubleQuotedStyle
	}
}

// writeFile replaces a file in one step. A file mounted on its own into a container
// can't be renamed over, so that one is written in place.
func writeFile(path string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*")
	if err != nil {
		return os.WriteFile(path, b, 0o600)
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	err = errors.Join(err, tmp.Sync(), tmp.Close())
	if err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		if _, e := os.Stat(path); e != nil {
			return err
		}
		return os.WriteFile(path, b, 0o600)
	}
	return nil
}

// Loopback says whether the web interface can only be reached from this machine.
func (u UI) Loopback() bool {
	host, _, _ := net.SplitHostPort(u.Bind)
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.IsLoopback()
}
