package chat

import (
	"company-chat/internal/config"
	"company-chat/internal/database"
	"context"
	"encoding/base64"
	"fmt"
	"github.com/joho/godotenv"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEncryptedMessagesIntegration(t *testing.T) {
	if os.Getenv("MKCHAT_CRYPTO_INTEGRATION") != "1" {
		t.Skip("set MKCHAT_CRYPTO_INTEGRATION=1 to test MariaDB")
	}
	if err := godotenv.Load(filepath.Join("..", "..", "..", ".env")); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := fmt.Sprintf("mkchat_crypto_test_%d", time.Now().UnixNano())
	if _, err = admin.ExecContext(ctx, "CREATE DATABASE "+name+" CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		t.Fatal(err)
	}
	defer admin.ExecContext(context.Background(), "DROP DATABASE "+name)
	cfg.Database.Name = name
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(db, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{1, 2} {
		_, err = db.ExecContext(ctx, "INSERT INTO users(id,employee_code,name,email,password_hash) VALUES(?,?,?,?,?)", id, fmt.Sprintf("E%d", id), fmt.Sprintf("User %d", id), fmt.Sprintf("u%d@test.invalid", id), "unused")
		if err != nil {
			t.Fatal(err)
		}
	}
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	cipher, err := NewMessageCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewEncryptedRepository(db, cipher)
	cid, err := repo.Direct(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	first, _, err := repo.Send(ctx, cid, 1, "11111111-1111-4111-8111-111111111111", "hello secret")
	if err != nil {
		t.Fatal(err)
	}
	var raw string
	if err = db.QueryRowContext(ctx, "SELECT body FROM messages WHERE id=?", first.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(raw, cipherPrefix) || strings.Contains(raw, "hello secret") {
		t.Fatal("message stored without encryption")
	}
	second, _, err := repo.Send(ctx, cid, 2, "22222222-2222-4222-8222-222222222222", "reply secret", SendOptions{ReplyID: &first.ID})
	if err != nil || second.ReplyBody != "hello secret" {
		t.Fatalf("reply failed %#v %v", second, err)
	}
	history, err := repo.History(ctx, cid, 1, 0)
	if err != nil || len(history) != 2 || history[0].Body != "reply secret" {
		t.Fatalf("history failed %#v %v", history, err)
	}
	edited, _, err := repo.Edit(ctx, cid, first.ID, 1, "edited secret")
	if err != nil || edited.Body != "edited secret" {
		t.Fatalf("edit failed %#v %v", edited, err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO message_bookmarks(user_id,message_id) VALUES(1,?)", first.ID); err != nil {
		t.Fatal(err)
	}
	page, err := repo.Bookmarks(ctx, 1, "edited secret", "DIRECT", "")
	if err != nil || len(page.Items) != 1 || page.Items[0].Body != "edited secret" {
		t.Fatalf("bookmark search failed %#v %v", page, err)
	}
	_, err = db.ExecContext(ctx, "INSERT INTO messages(conversation_id,sender_id,client_message_id,body) VALUES(?,?,?,?)", cid, 1, "33333333-3333-4333-8333-333333333333", "old plaintext")
	if err != nil {
		t.Fatal(err)
	}
	n, err := cipher.Migrate(ctx, db)
	if err != nil || n != 1 {
		t.Fatalf("migration failed %d %v", n, err)
	}
	var count int
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM messages WHERE body NOT LIKE 'enc:v1:%' AND body IS NOT NULL").Scan(&count); err != nil || count != 0 {
		t.Fatalf("plaintext remains %d %v", count, err)
	}
	wrong, _ := NewMessageCipher(base64.StdEncoding.EncodeToString([]byte("abcdef0123456789abcdef0123456789")))
	if _, err = wrong.Migrate(ctx, db); err == nil {
		t.Fatal("wrong key accepted")
	}
}
