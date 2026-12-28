package backup

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func made(t *testing.T, m manifest, files map[string][]byte) string {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, content := range files {
		w, _ := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		w.Write(content)
	}
	w, _ := z.Create(manifestName)
	json.NewEncoder(w).Encode(m)
	z.Close()
	path := filepath.Join(t.TempDir(), "x.zip")
	os.WriteFile(path, b.Bytes(), 0o600)
	return path
}

func TestUnpackRefusesWhatDoesNotFit(t *testing.T) {
	config, core := []byte("config"), []byte("core")
	hash := func(b []byte) string { h := sha256.New(); h.Write(b); return sum(h) }
	files := map[string][]byte{configName: config, "core.db": core, "../evil": []byte("x")}
	good := manifest{Format: 1, Files: map[string]string{configName: hash(config), "core.db": hash(core), "../evil": hash([]byte("x"))}}
	dir := filepath.Join(t.TempDir(), "work")
	os.Mkdir(dir, 0o700)
	if _, err := unpack(made(t, good, files), dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "../evil")); err == nil {
		t.Fatal("a file got out")
	}
	for name, m := range map[string]manifest{
		"changed content": {Format: 1, Files: map[string]string{configName: hash(config), "core.db": hash(config)}},
		"newer":           {Format: 2, Files: good.Files},
		"no database":     {Format: 1, Files: map[string]string{configName: hash(config)}},
	} {
		if _, err := unpack(made(t, m, files), t.TempDir()); err == nil {
			t.Error("took", name)
		}
	}
}
