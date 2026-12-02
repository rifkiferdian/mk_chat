package security

import "testing"

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("Correct-Horse-42")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := VerifyPassword("Correct-Horse-42", h)
	if err != nil || !ok {
		t.Fatalf("verify: ok=%v err=%v", ok, err)
	}
	ok, _ = VerifyPassword("wrong-password", h)
	if ok {
		t.Fatal("wrong password accepted")
	}
}
func TestRejectWeakPassword(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected error")
	}
}
