package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"strings"
)

const CSRFCookieName = "company_chat_csrf"

type CSRF struct{ secret []byte }

func NewCSRF(secret string) *CSRF { return &CSRF{secret: []byte(secret)} }
func (c *CSRF) Issue() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	nonce := base64.RawURLEncoding.EncodeToString(raw)
	return nonce + "." + c.sign(nonce), nil
}
func (c *CSRF) Verify(token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.sign(parts[0])), []byte(parts[1])) == 1
}
func (c *CSRF) Equal(a, b string) bool {
	return len(a) == len(b) && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
func (c *CSRF) sign(value string) string {
	mac := hmac.New(sha256.New, c.secret)
	_, _ = mac.Write([]byte(value))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
