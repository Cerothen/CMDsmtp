package secret

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemory = 64 * 1024 // KiB
	argonTime   = 2
	argonLanes  = 1
	saltSize    = 16
)

// Each check takes 64 MiB, so only a few run at once.
var checks = make(chan struct{}, 2)

var b64 = base64.RawStdEncoding

// HashPassword returns an Argon2id hash in the usual text form.
func HashPassword(ctx context.Context, password string) (string, error) {
	if err := enter(ctx); err != nil {
		return "", err
	}
	defer leave()
	salt := randomBytes(saltSize)
	sum := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonLanes, keySize)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonLanes,
		b64.EncodeToString(salt), b64.EncodeToString(sum)), nil
}

// CheckPassword says whether a password fits a hash. An error means that the hash is unusable or ctx ended.
func CheckPassword(ctx context.Context, hash, password string) (bool, error) {
	p := strings.Split(hash, "$")
	var v int
	var m, t uint32
	var lanes uint8
	if len(p) != 6 || p[1] != "argon2id" {
		return false, fmt.Errorf("not an Argon2id hash")
	}
	if _, err := fmt.Sscanf(p[2], "v=%d", &v); err != nil || v != argon2.Version {
		return false, fmt.Errorf("unknown Argon2 version")
	}
	if _, err := fmt.Sscanf(p[3], "m=%d,t=%d,p=%d", &m, &t, &lanes); err != nil || t == 0 || lanes == 0 || m > 1024*1024 || t > 100 {
		return false, fmt.Errorf("unusable Argon2 settings")
	}
	salt, err := b64.DecodeString(p[4])
	if err != nil {
		return false, err
	}
	want, err := b64.DecodeString(p[5])
	if err != nil || len(want) < 16 {
		return false, fmt.Errorf("unusable Argon2 hash")
	}
	if err := enter(ctx); err != nil {
		return false, err
	}
	defer leave()
	got := argon2.IDKey([]byte(password), salt, t, m, lanes, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func enter(ctx context.Context) error {
	select {
	case checks <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func leave() { <-checks }

// GeneratePassword returns about 119 random bits in groups that are easy to type.
func GeneratePassword() string {
	const letters = "abcdefghjkmnpqrstuvwxyz23456789" // 31, without look-alikes
	var out strings.Builder
	for i := 0; i < 24; {
		b := randomBytes(1)[0]
		if int(b) >= 256/len(letters)*len(letters) {
			continue // keeps every letter equally likely
		}
		if i > 0 && i%6 == 0 {
			out.WriteByte('-')
		}
		out.WriteByte(letters[int(b)%len(letters)])
		i++
	}
	return out.String()
}
