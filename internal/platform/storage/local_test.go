package storage

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestLocalStorageRoundTrip(t *testing.T) {
	s, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key, err := s.Save(context.Background(), "avatars/test.txt", strings.NewReader("hello"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := s.Open(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	if string(b) != "hello" {
		t.Fatalf("got %q", b)
	}
	if err = s.Delete(context.Background(), key); err != nil {
		t.Fatal(err)
	}
}
func TestLocalStorageRejectsTraversal(t *testing.T) {
	s, _ := NewLocal(t.TempDir())
	if _, err := s.Save(context.Background(), "../escape.txt", strings.NewReader("bad")); err == nil {
		t.Fatal("path traversal accepted")
	}
}
