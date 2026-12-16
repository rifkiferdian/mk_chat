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

func TestUserPasswordPolicy(t *testing.T) {
	cases := []struct {
		password string
		valid    bool
	}{
		{"Abc123", true}, {"abcdef", true}, {"123456", true},
		{"abc12", false}, {"", false}, {"Abc123!", false},
		{"Abc 123", false}, {"Abc123\n", false}, {"Abc123\u00e9", false},
	}
	for _, tc := range cases {
		if got := ValidUserPassword(tc.password); got != tc.valid {
			t.Errorf("ValidUserPassword(%q) = %v, want %v", tc.password, got, tc.valid)
		}
	}
}
