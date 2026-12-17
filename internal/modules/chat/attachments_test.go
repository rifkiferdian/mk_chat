package chat

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestAttachmentEncryptionAndType(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	cipher, err := NewMessageCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	original := []byte("private file contents")
	sealed, err := cipher.EncryptBytes(12, original)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, original) {
		t.Fatal("attachment was stored in plaintext")
	}
	if _, err = cipher.DecryptBytes(13, sealed); err == nil {
		t.Fatal("wrong conversation decrypted attachment")
	}
	sealed[len(sealed)-1] ^= 1
	if _, err = cipher.DecryptBytes(12, sealed); err == nil {
		t.Fatal("tampered attachment decrypted")
	}
	sealed[len(sealed)-1] ^= 1
	plain, err := cipher.DecryptBytes(12, sealed)
	if err != nil || !bytes.Equal(plain, original) {
		t.Fatal("attachment round trip failed", err)
	}
	if attachmentMIME([]byte("<html>bad</html>"), "report.txt") != "" {
		t.Fatal("HTML accepted as text attachment")
	}
	if attachmentMIME([]byte("hello"), "report.txt") != "text/plain; charset=utf-8" {
		t.Fatal("text file rejected")
	}
}
