package chat

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestMessageCipher(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	c, err := NewMessageCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	plain := "Halo, ini pesan rahasia"
	a, err := c.Encrypt(9, plain)
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.Encrypt(9, plain)
	if err != nil {
		t.Fatal(err)
	}
	if a == b || strings.Contains(a, plain) {
		t.Fatal("message encryption is deterministic or exposes plaintext")
	}
	got, err := c.Decrypt(9, a)
	if err != nil || got != plain {
		t.Fatalf("roundtrip failed: %q %v", got, err)
	}
	if _, err = c.Decrypt(10, a); err == nil {
		t.Fatal("ciphertext accepted in another conversation")
	}
	changed := a[:len(a)-1] + "A"
	if changed == a {
		changed = a[:len(a)-1] + "B"
	}
	if _, err = c.Decrypt(9, changed); err == nil {
		t.Fatal("modified ciphertext accepted")
	}
	if got, err = c.Decrypt(9, "legacy text"); err != nil || got != "legacy text" {
		t.Fatal("legacy message unreadable")
	}
}
func TestMessageCipherKeyRequired(t *testing.T) {
	if _, err := NewMessageCipher(""); err == nil {
		t.Fatal("accepted empty key")
	}
}
