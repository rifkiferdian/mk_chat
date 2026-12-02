package security

import "testing"

func TestCSRFSignAndVerify(t *testing.T) {
	c := NewCSRF("a-secret-with-more-than-32-characters")
	token, err := c.Issue()
	if err != nil {
		t.Fatal(err)
	}
	if !c.Verify(token) || !c.Equal(token, token) {
		t.Fatal("valid token rejected")
	}
	if c.Verify(token+"tampered") || c.Equal(token, token+"x") {
		t.Fatal("tampered token accepted")
	}
}
