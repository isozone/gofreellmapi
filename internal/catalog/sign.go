package catalog

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
)

// VerifySigned verifies base64 Ed25519 signature over the raw document bytes
// against a public key. pubKey may be a PEM (SPKI) block or a base64/hex raw
// 32-byte key. Mirrors crypto.verify(null, bytes, publicKey, base64sig).
func VerifySigned(bytes []byte, sigB64 string, pubKey string) (bool, error) {
	pub, err := ParsePublicKey(pubKey)
	if err != nil {
		return false, err
	}
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		return false, fmt.Errorf("signature not base64: %w", err)
	}
	if len(sig) != ed25519.SignatureSize {
		return false, fmt.Errorf("bad signature length %d", len(sig))
	}
	return ed25519.Verify(pub, bytes, sig), nil
}

// ParsePublicKey accepts a PEM SPKI/PKIX block or a base64/hex raw seed.
func ParsePublicKey(s string) (ed25519.PublicKey, error) {
	if b, _ := pem.Decode([]byte(s)); b != nil {
		key, err := x509.ParsePKIXPublicKey(b.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse SPKI: %w", err)
		}
		pub, ok := key.(ed25519.PublicKey)
		if !ok {
			return nil, fmt.Errorf("public key is not ed25519")
		}
		return pub, nil
	}
	// raw key: try base64 then hex
	if raw, err := base64.StdEncoding.DecodeString(s); err == nil && len(raw) == ed25519.PublicKeySize {
		return ed25519.PublicKey(raw), nil
	}
	return nil, fmt.Errorf("unrecognised public key format")
}

// LocalKeypair is the re-signing keypair for this node acting as a catalog
// source (catalog-local equivalent). Private half is persisted owner-only.
type LocalKeypair struct {
	Priv ed25519.PrivateKey
	Pub  ed25519.PublicKey
}

// EnsureLocalKeypair loads (or first-use generates and persists) the local
// signing keypair in dir, matching the .encryption-key persistence pattern.
func EnsureLocalKeypair(dir string) (*LocalKeypair, error) {
	privPath := filepath.Join(dir, "catalog-signing-key.pem")
	pubPath := filepath.Join(dir, "catalog-signing-pub.pem")
	if b, err := os.ReadFile(privPath); err == nil {
		blk, _ := pem.Decode(b)
		if blk != nil {
			k, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
			if err == nil {
				if pk, ok := k.(ed25519.PrivateKey); ok {
					return &LocalKeypair{Priv: pk, Pub: pk.Public().(ed25519.PublicKey)}, nil
				}
			}
		}
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, err
	}
	pubDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, err
	}
	privPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	if err := os.WriteFile(privPath, privPEM, 0o600); err != nil {
		return nil, err
	}
	if err := os.WriteFile(pubPath, pubPEM, 0o644); err != nil {
		return nil, err
	}
	return &LocalKeypair{Priv: priv, Pub: pub}, nil
}

// PublicKeyPEM returns the local public key in PEM (for downstream sources).
func (k *LocalKeypair) PublicKeyPEM() string {
	der, _ := x509.MarshalPKIXPublicKey(k.Pub)
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

// Sign re-signs the raw document bytes and returns the base64 signature.
func (k *LocalKeypair) Sign(bytes []byte) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(k.Priv, bytes))
}

// GenerateKeypair returns a fresh ed25519 keypair plus its base64 raw public
// key and PEM, for tests and source registration.
func GenerateKeypair() (priv ed25519.PrivateKey, pubPEM string, pubB64 string, err error) {
	pub, p, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", "", err
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, "", "", err
	}
	return p,
		string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})),
		base64.StdEncoding.EncodeToString(pub),
		nil
}

// SignWith signs bytes with a raw private key, returning base64 (test helper).
func SignWith(priv ed25519.PrivateKey, bytes []byte) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(priv, bytes))
}
