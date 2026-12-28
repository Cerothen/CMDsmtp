// Package secret keeps credentials: the master key, encryption of stored values and hashes of passwords.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

const keySize = 32

// ErrWrongKey means that a value was sealed with another key, or changed since.
var ErrWrongKey = errors.New("the value can't be decrypted with this key")

// Text is a credential in memory. Logs and JSON show only that there is one; Reveal gives the value.
type Text string

func (Text) String() string               { return "[redacted]" }
func (Text) GoString() string             { return "[redacted]" }
func (Text) MarshalText() ([]byte, error) { return []byte("[redacted]"), nil }
func (t Text) Reveal() string             { return string(t) }

// CreateMasterKey writes a new random key. It never replaces a file.
func CreateMasterKey(path string) error {
	return WritePrivateFile(path, base64.StdEncoding.EncodeToString(randomBytes(keySize))+"\n")
}

func ReadMasterKey(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(key) != keySize {
		return nil, fmt.Errorf("%s is not a key made by CMDsmtp", path)
	}
	return key, nil
}

// Box encrypts stored values with the data key.
type Box struct {
	aead cipher.AEAD
	mac  []byte
}

// NewDataKey makes a data key and returns it sealed with the master key, ready to store.
func NewDataKey(master []byte) (wrapped []byte, err error) {
	m, err := newAEAD(master)
	if err != nil {
		return nil, err
	}
	return seal(m, randomBytes(keySize), dataKeyPlace), nil
}

const dataKeyPlace = "cmdsmtp data key"

// OpenBox unwraps the data key.
func OpenBox(master, wrapped []byte) (*Box, error) {
	m, err := newAEAD(master)
	if err != nil {
		return nil, err
	}
	key, err := open(m, wrapped, dataKeyPlace)
	if err != nil {
		return nil, err
	}
	enc, err := hkdf.Key(sha256.New, key, nil, "cmdsmtp encrypt", keySize)
	if err != nil {
		return nil, err
	}
	mac, err := hkdf.Key(sha256.New, key, nil, "cmdsmtp token hash", keySize)
	if err != nil {
		return nil, err
	}
	a, err := newAEAD(enc)
	if err != nil {
		return nil, err
	}
	return &Box{aead: a, mac: mac}, nil
}

// Seal encrypts a value for one place, so it can't be moved to another row or column.
func (b *Box) Seal(v Text, table, row, column string) []byte {
	return seal(b.aead, []byte(v), place(table, row, column))
}

func (b *Box) Open(sealed []byte, table, row, column string) (Text, error) {
	v, err := open(b.aead, sealed, place(table, row, column))
	return Text(v), err
}

// HashToken is for long random values only: sessions, API tokens and generated app passwords.
func (b *Box) HashToken(token string) []byte {
	h := hmac.New(sha256.New, b.mac)
	h.Write([]byte(token))
	return h.Sum(nil)
}

// NewToken returns 256 random bits as text.
func NewToken() string { return base64.RawURLEncoding.EncodeToString(randomBytes(32)) }

func place(table, row, column string) string {
	return fmt.Sprintf("%q %q %q", table, row, column)
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	c, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(c)
}

const version = 1

// seal returns the version, a random nonce and the ciphertext.
func seal(a cipher.AEAD, plain []byte, place string) []byte {
	nonce := randomBytes(a.NonceSize())
	out := append([]byte{version}, nonce...)
	return a.Seal(out, nonce, plain, []byte(place))
}

func open(a cipher.AEAD, sealed []byte, place string) ([]byte, error) {
	n := a.NonceSize()
	if len(sealed) < 1+n || sealed[0] != version {
		return nil, ErrWrongKey
	}
	plain, err := a.Open(nil, sealed[1:1+n], sealed[1+n:], []byte(place))
	if err != nil {
		return nil, ErrWrongKey
	}
	return plain, nil
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // never fails
	return b
}
