package secret

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func box(t *testing.T) (*Box, []byte, []byte) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "master.key")
	if err := CreateMasterKey(path); err != nil {
		t.Fatal(err)
	}
	if err := CreateMasterKey(path); err == nil {
		t.Fatal("an existing key was replaced")
	}
	if st, _ := os.Stat(path); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("key has mode %v", st.Mode())
	}
	master, err := ReadMasterKey(path)
	if err != nil {
		t.Fatal(err)
	}
	wrapped, err := NewDataKey(master)
	if err != nil {
		t.Fatal(err)
	}
	b, err := OpenBox(master, wrapped)
	if err != nil {
		t.Fatal(err)
	}
	return b, master, wrapped
}

func TestSealIsBoundToItsPlace(t *testing.T) {
	b, _, wrapped := box(t)
	sealed := b.Seal("hunter2", "providers", "1", "password")
	if got, err := b.Open(sealed, "providers", "1", "password"); err != nil || got.Reveal() != "hunter2" {
		t.Fatal(got.Reveal(), err)
	}
	if _, err := b.Open(sealed, "providers", "2", "password"); !errors.Is(err, ErrWrongKey) {
		t.Fatal("opened in another row")
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := b.Open(sealed, "providers", "1", "password"); !errors.Is(err, ErrWrongKey) {
		t.Fatal("opened after a change")
	}
	if _, err := OpenBox(make([]byte, 32), wrapped); !errors.Is(err, ErrWrongKey) {
		t.Fatal("opened with another master key")
	}
	if _, err := b.Open(nil, "a", "b", "c"); !errors.Is(err, ErrWrongKey) {
		t.Fatal("opened nothing")
	}
}

func TestTextNeverPrints(t *testing.T) {
	v := struct{ P Text }{"hunter2"}
	j, _ := json.Marshal(v)
	for _, s := range []string{fmt.Sprint(v), fmt.Sprintf("%+v %#v %s %q", v, v, v.P, v.P), string(j)} {
		if strings.Contains(s, "hunter2") {
			t.Errorf("leaked: %s", s)
		}
	}
}

func TestPasswords(t *testing.T) {
	pw := GeneratePassword()
	h, err := HashPassword(t.Context(), pw)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := CheckPassword(t.Context(), h, pw); !ok || err != nil {
		t.Fatal("right password refused", err)
	}
	if ok, _ := CheckPassword(t.Context(), h, pw+"x"); ok {
		t.Fatal("wrong password accepted")
	}
	for _, bad := range []string{"", "plain", "$argon2id$v=19$m=64,t=0,p=1$AAAA$AAAA", "$argon2id$v=19$m=99999999,t=1,p=1$AAAA$AAAA"} {
		if ok, err := CheckPassword(t.Context(), bad, pw); ok || err == nil {
			t.Errorf("hash %q accepted", bad)
		}
	}
}
