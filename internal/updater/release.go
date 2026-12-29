// Package updater finds newer releases of CMDsmtp and installs them. Where the program may write its own file, it
// replaces it and starts again; as a service of systemd it asks a helper that runs as root. Every download is
// checked against the checksums of the release, and a version that doesn't start gives way to the one before.
package updater

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// List is where the releases are. Only a build for tests changes it (-ldflags -X): the helper runs as root, so it
// must not take the address from a file that the service can write.
var List = "https://api.github.com/repos/Cerothen/CMDsmtp/releases?per_page=30"

// What the files of a release are called. Installed programs look for these names, so they must stay.
const (
	program  = "cmdsmtp"
	sumsName = "SHA256SUMS"
	maxFile  = 200 << 20
)

func programName(v, goos, arch string) string {
	name := fmt.Sprintf("%s-%s-%s-%s", program, v, goos, arch)
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

// archiveName is what 2026.12.29.0400 had instead of a plain program. It is still needed for the way back to it.
func archiveName(v, goos, arch string) string {
	ext := "tar.gz"
	if goos == "windows" {
		ext = "zip"
	}
	return fmt.Sprintf("%s-%s-%s-%s.%s", program, v, goos, arch, ext)
}

var (
	ErrNoReleases = errors.New("there is no list of releases; the repository may still be private")
	ErrNewest     = errors.New("there is nothing newer to install")
	ErrBusy       = errors.New("an update is already being installed")
	ErrByHand     = errors.New("this installation can't update itself")
)

// Release is one published release.
type Release struct {
	Version   string    `json:"version"`
	URL       string    `json:"url"`
	Notes     string    `json:"notes"`
	Preview   bool      `json:"preview"`
	Published time.Time `json:"published"`
	files     map[string]string
}

// parts reads a version such as 2026.12.28.1530. A build without a version number has none.
func parts(v string) []int {
	list := strings.Split(v, ".")
	if len(list) < 3 || len(list) > 4 {
		return nil
	}
	out := make([]int, len(list))
	for i, p := range list {
		n, err := strconv.ParseUint(p, 10, 31)
		if err != nil {
			return nil
		}
		out[i] = int(n)
	}
	return out
}

func valid(v string) bool { return parts(v) != nil }

func newer(a, b string) bool { return slices.Compare(parts(a), parts(b)) > 0 }

// secure refuses plain http, except on this computer: the checksums come the same way as the program.
func secure(u *url.URL) error {
	ip := net.ParseIP(u.Hostname())
	if u.Scheme == "https" || u.Scheme == "http" && ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("%s isn't an https address", u.Redacted())
}

var client = &http.Client{
	Timeout: 10 * time.Minute,
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 {
			return errors.New("too many redirects")
		}
		return secure(r.URL)
	},
}

func get(ctx context.Context, address string, most int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if err := secure(req.URL); err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "CMDsmtp")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, &refused{res.StatusCode, fmt.Sprintf("%s answered %s", res.Request.URL.Host, res.Status)}
	}
	return readAll(res.Body, path.Base(req.URL.Path), most)
}

type refused struct {
	status int
	text   string
}

func (e *refused) Error() string { return e.text }

func readAll(r io.Reader, name string, most int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, most+1))
	if err == nil && int64(len(b)) > most {
		err = fmt.Errorf("%s is larger than %d MB", name, most>>20)
	}
	return b, err
}

// Fetch reads the published releases, newest first.
func Fetch(ctx context.Context) ([]Release, error) {
	b, err := get(ctx, List, 8<<20)
	var no *refused
	if errors.As(err, &no) && no.status == http.StatusNotFound {
		return nil, ErrNoReleases
	}
	if err != nil {
		return nil, err
	}
	var in []struct {
		Tag        string    `json:"tag_name"`
		URL        string    `json:"html_url"`
		Body       string    `json:"body"`
		Draft      bool      `json:"draft"`
		Prerelease bool      `json:"prerelease"`
		Published  time.Time `json:"published_at"`
		Assets     []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("the list of releases can't be read: %w", err)
	}
	out := []Release{}
	for _, g := range in {
		v := strings.TrimPrefix(g.Tag, "v")
		if g.Draft || !valid(v) {
			continue
		}
		r := Release{Version: v, URL: g.URL, Notes: g.Body, Preview: g.Prerelease, Published: g.Published, files: map[string]string{}}
		for _, a := range g.Assets {
			r.files[a.Name] = a.URL
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b Release) int {
		return cmp.Or(slices.Compare(parts(b.Version), parts(a.Version)), strings.Compare(a.Version, b.Version))
	})
	return out, nil
}

// Pick returns the release with this version, or the newest for "". nil: there is none.
func Pick(list []Release, v string, previews bool) *Release {
	for i := range list {
		if r := &list[i]; v == r.Version || v == "" && (previews || !r.Preview) {
			return r
		}
	}
	return nil
}

// download fetches the program of a release for a system, and checks it.
func (r *Release) download(ctx context.Context, goos, arch string) ([]byte, error) {
	plain, packed := programName(r.Version, goos, arch), archiveName(r.Version, goos, arch)
	if r.files[plain] != "" || r.files[packed] == "" {
		return r.verified(ctx, plain)
	}
	b, err := r.verified(ctx, packed)
	if err != nil {
		return nil, err
	}
	return unpack(b, goos)
}

// verified fetches a file of the release and compares it with its checksum.
func (r *Release) verified(ctx context.Context, name string) ([]byte, error) {
	if r.files[name] == "" || r.files[sumsName] == "" {
		return nil, fmt.Errorf("release %s has no %s with checksums", r.Version, name)
	}
	sums, err := get(ctx, r.files[sumsName], 1<<20)
	if err != nil {
		return nil, err
	}
	want := ""
	for lines := bufio.NewScanner(bytes.NewReader(sums)); lines.Scan(); {
		if f := strings.Fields(lines.Text()); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			want = strings.ToLower(f[0])
		}
	}
	if len(want) != 2*sha256.Size {
		return nil, fmt.Errorf("%s has no checksum for %s", sumsName, name)
	}
	b, err := get(ctx, r.files[name], maxFile)
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != want {
		return nil, fmt.Errorf("the checksum of %s is wrong; nothing was installed", name)
	}
	return b, nil
}

// unpack returns the program out of a release archive.
func unpack(archive []byte, goos string) ([]byte, error) {
	if goos == "windows" {
		z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, err
		}
		for _, f := range z.File {
			if path.Base(f.Name) == program+".exe" && f.Mode().IsRegular() {
				in, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer in.Close()
				return readAll(in, f.Name, maxFile)
			}
		}
		return nil, fmt.Errorf("the archive has no %s.exe", program)
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	for t := tar.NewReader(gz); ; {
		h, err := t.Next()
		if err != nil {
			return nil, fmt.Errorf("the archive has no %s: %w", program, err)
		}
		if h.Typeflag == tar.TypeReg && path.Base(h.Name) == program {
			return readAll(t, h.Name, maxFile)
		}
	}
}

// Newer says whether the release is newer than a version.
func (r *Release) Newer(v string) bool { return valid(v) && newer(r.Version, v) }
