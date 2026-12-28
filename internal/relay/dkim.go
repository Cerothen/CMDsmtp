package relay

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"

	"github.com/emersion/go-msgauth/dkim"
	"golang.org/x/net/idna"

	"github.com/Cerothen/CMDsmtp/internal/message"
	"github.com/Cerothen/CMDsmtp/internal/secret"
	"github.com/Cerothen/CMDsmtp/internal/store"
)

// signer signs the mail of one domain and of the names below it.
type signer struct {
	domain, selector string
	key              crypto.Signer
}

// signed are the headers that a signature covers. None of them is ever hidden in the archive, so a mail that is
// sent again later still fits its signature.
var signed = []string{"From", "Reply-To", "To", "Cc", "Subject", "Date", "Message-ID", "In-Reply-To", "References", "MIME-Version", "Content-Type", "Content-Transfer-Encoding"}

func (r *Relay) loadSigners(ctx context.Context, s *state) error {
	list, err := r.Core.DKIMKeys(ctx)
	if err != nil {
		return err
	}
	s.signers = map[string]signer{}
	for _, k := range list {
		if !k.Enabled {
			continue
		}
		text, err := r.Box.Open(k.KeySealed, "dkim_keys", fmt.Sprint(k.ID), "key")
		if err != nil {
			r.Log.Error("DKIM key can't be used", "domain", k.Domain, "error", err)
			continue
		}
		key, err := ParseDKIMKey(text)
		if err != nil {
			r.Log.Error("DKIM key can't be used", "domain", k.Domain, "error", err)
			continue
		}
		s.signers[k.Domain] = signer{k.Domain, k.Selector, key}
	}
	return nil
}

// signature returns the DKIM-Signature line for a mail, or "" if there is no key for its sender.
func (s *state) signature(content []byte, added string) (string, error) {
	_, domain, ok := strings.Cut(headerFrom(content), "@")
	if !ok || len(s.signers) == 0 {
		return "", nil
	}
	if ascii, err := idna.Lookup.ToASCII(domain); err == nil {
		domain = ascii
	}
	for domain = strings.ToLower(domain); domain != ""; _, domain, _ = strings.Cut(domain, ".") {
		x, ok := s.signers[domain]
		if !ok {
			continue
		}
		w, err := dkim.NewSigner(&dkim.SignOptions{Domain: x.domain, Selector: x.selector, Signer: x.key, Hash: crypto.SHA256,
			HeaderCanonicalization: dkim.CanonicalizationRelaxed, BodyCanonicalization: dkim.CanonicalizationRelaxed, HeaderKeys: signed})
		if err != nil {
			return "", err
		}
		_, err = w.Write(message.Outgoing(content, added))
		if err := errors.Join(err, w.Close()); err != nil {
			return "", err
		}
		return w.Signature(), nil
	}
	return "", nil
}

const dkimBits = 2048

func NewDKIMKey() (secret.Text, error) {
	k, err := rsa.GenerateKey(rand.Reader, dkimBits)
	if err != nil {
		return "", err
	}
	b, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return "", err
	}
	return secret.Text(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: b})), nil
}

// ParseDKIMKey takes an RSA key in PEM form. Receivers know nothing else reliably.
func ParseDKIMKey(text secret.Text) (*rsa.PrivateKey, error) {
	b, _ := pem.Decode([]byte(text.Reveal()))
	if b == nil {
		return nil, errors.New("no key in PEM form")
	}
	k, err := x509.ParsePKCS1PrivateKey(b.Bytes)
	if err != nil {
		any, e := x509.ParsePKCS8PrivateKey(b.Bytes)
		if e != nil {
			return nil, errors.New("no RSA key")
		}
		var ok bool
		if k, ok = any.(*rsa.PrivateKey); !ok {
			return nil, errors.New("no RSA key")
		}
	}
	if k.N.BitLen() < 1024 || k.N.BitLen() > 4096 {
		return nil, errors.New("the key must have 1024 to 4096 bits")
	}
	return k, nil
}

// DKIMPublic is the public key as it stands in the DNS record.
func DKIMPublic(k *rsa.PrivateKey) (string, error) {
	b, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	return base64.StdEncoding.EncodeToString(b), err
}

// DKIMRecord is the name and the text of the DNS record that receivers check a signature with.
func DKIMRecord(k store.DKIMKey) (name, text string) {
	return k.Selector + "._domainkey." + k.Domain, "v=DKIM1; k=rsa; p=" + k.Public
}
