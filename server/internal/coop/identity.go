package coop

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"math/big"
	"time"

	"golang.org/x/crypto/argon2"

	"kubesouls/internal/store"
)

// identity is the certificate of a host. It is made once and stays in the
// save, so that a guest recognizes the host the next time.
type identity struct {
	Cert, Key []byte // DER
}

func loadIdentity(ctx context.Context, s *store.Store) (tls.Certificate, error) {
	var id identity
	ok, err := s.Value(ctx, "identity", &id)
	if err != nil {
		return tls.Certificate{}, err
	}
	if !ok {
		if id, err = newIdentity(); err != nil {
			return tls.Certificate{}, err
		}
		if err := s.SetValue(ctx, "identity", id); err != nil {
			return tls.Certificate{}, err
		}
	}
	key, err := x509.ParsePKCS8PrivateKey(id.Key)
	return tls.Certificate{Certificate: [][]byte{id.Cert}, PrivateKey: key}, err
}

func newIdentity() (identity, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return identity{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return identity{}, err
	}
	// Nothing checks the name or the dates: the guest pins the certificate.
	t := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "KubeSouls co-op"},
		NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().AddDate(30, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	cert, err := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
	if err != nil {
		return identity{}, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	return identity{cert, der}, err
}

func fingerprint(cert []byte) string {
	sum := sha256.Sum256(cert)
	return hex.EncodeToString(sum[:])
}

// The alphabet of Crockford's base 32: no letter looks like a digit.
const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// ShortCode is what the two players compare by voice. It holds 40 bits of the
// certificate, and each guess costs an Argon2 hash: an impostor cannot look
// for a certificate with the same code while the two are on the phone.
func ShortCode(print string) string {
	b := argon2.IDKey([]byte(print), []byte("kubesouls co-op code"), 1, 19*1024, 1, 8)
	out := make([]byte, 0, 9)
	for i, x := range b {
		if i == 4 {
			out = append(out, '-')
		}
		out = append(out, alphabet[x&31])
	}
	return string(out)
}
