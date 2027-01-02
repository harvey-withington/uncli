package remote

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"testing"
)

// The Android app answers for the phone's screen lock itself (decision
// 0063). The same values are in its UnlockPartsTest, which checks that it
// makes them; this checks that a PC takes them.
func TestUnlockFromTheAndroidApp(t *testing.T) {
	const want, host, port = "Y2hhbGxlbmdl", "pc.example.ts.net", 9871
	b64 := base64.RawURLEncoding.EncodeToString
	sum := sha256.Sum256([]byte(host))
	auth := func(rest string) []byte {
		b, err := hex.DecodeString(rest)
		if err != nil {
			t.Fatal(err)
		}
		return append(sum[:], b...)
	}
	client := func(kind string) []byte {
		return []byte(`{"type":"` + kind + `","challenge":"Y2hhbGxlbmdl","origin":"https://PC.example.ts.net:9871","crossOrigin":false}`)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}

	const credential = "ABEiM0RVZneImaq7zN3u_w"
	setUp := auth("45" + "00000000" + "00000000000000000000000000000000" + "0010" + "00112233445566778899aabbccddeeff")
	k, err := newKey(UnlockAnswer{Credential: credential, ClientData: b64(client("webauthn.create")), AuthData: b64(setUp), Key: b64(der)}, want, host, port)
	if err != nil {
		t.Fatalf("setting up: %v", err)
	}

	c, a := client("webauthn.get"), auth("05"+"00000000")
	hash := sha256.Sum256(c)
	signed := sha256.Sum256(append(append([]byte{}, a...), hash[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, key, signed[:])
	if err != nil {
		t.Fatal(err)
	}
	answer := UnlockAnswer{Credential: credential, ClientData: b64(c), AuthData: b64(a), Signature: b64(sig)}
	if err := k.verify(answer, want, port); err != nil {
		t.Errorf("unlocking: %v", err)
	}
	if err := k.verify(answer, "b3RoZXI", port); err == nil {
		t.Error("an answer to another challenge was taken")
	}
}
