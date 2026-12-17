package chat

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

const cipherPrefix = "enc:v1:"

type MessageCipher struct{ aead cipher.AEAD }

func NewMessageCipher(encoded string) (*MessageCipher, error) {
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(key) != 32 {
		return nil, errors.New("CHAT_ENCRYPTION_KEY must be a base64 encoded 32-byte key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &MessageCipher{aead}, nil
}
func associatedData(cid uint64) []byte {
	var data [8]byte
	binary.BigEndian.PutUint64(data[:], cid)
	return data[:]
}
func (c *MessageCipher) Encrypt(cid uint64, body string) (string, error) {
	if c == nil {
		return body, nil
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := c.aead.Seal(nonce, nonce, []byte(body), associatedData(cid))
	return cipherPrefix + base64.RawStdEncoding.EncodeToString(sealed), nil
}
func (c *MessageCipher) Decrypt(cid uint64, body string) (string, error) {
	if c == nil || body == "" {
		return body, nil
	}
	if !strings.HasPrefix(body, cipherPrefix) {
		return body, nil
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(body, cipherPrefix))
	if err != nil || len(raw) < c.aead.NonceSize() {
		return "", errors.New("invalid encrypted message")
	}
	plain, err := c.aead.Open(nil, raw[:c.aead.NonceSize()], raw[c.aead.NonceSize():], associatedData(cid))
	if err != nil {
		return "", errors.New("message authentication failed")
	}
	return string(plain), nil
}
func (c *MessageCipher) EncryptBytes(cid uint64, plain []byte) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return c.aead.Seal(nonce, nonce, plain, associatedData(cid)), nil
}
func (c *MessageCipher) DecryptBytes(cid uint64, sealed []byte) ([]byte, error) {
	n := c.aead.NonceSize()
	if len(sealed) < n {
		return nil, errors.New("invalid encrypted attachment")
	}
	return c.aead.Open(nil, sealed[:n], sealed[n:], associatedData(cid))
}
func (c *MessageCipher) Migrate(ctx context.Context, db *sql.DB) (uint64, error) {
	if c == nil {
		return 0, errors.New("message cipher required")
	}
	var cursor, count uint64
	for {
		rows, err := db.QueryContext(ctx, "SELECT id,conversation_id,COALESCE(body,'') FROM messages WHERE id>? ORDER BY id LIMIT 200", cursor)
		if err != nil {
			return count, err
		}
		type row struct {
			id, cid uint64
			body    string
		}
		batch := []row{}
		for rows.Next() {
			var item row
			if err = rows.Scan(&item.id, &item.cid, &item.body); err != nil {
				rows.Close()
				return count, err
			}
			batch = append(batch, item)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return count, err
		}
		if len(batch) == 0 {
			return count, nil
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return count, err
		}
		for _, item := range batch {
			cursor = item.id
			if item.body == "" {
				continue
			}
			if strings.HasPrefix(item.body, cipherPrefix) {
				if _, e := c.Decrypt(item.cid, item.body); e != nil {
					tx.Rollback()
					return count, fmt.Errorf("verify encrypted message %d: %w", item.id, e)
				}
				continue
			}
			encrypted, e := c.Encrypt(item.cid, item.body)
			if e != nil {
				tx.Rollback()
				return count, e
			}
			result, e := tx.ExecContext(ctx, "UPDATE messages SET body=? WHERE id=? AND body=?", encrypted, item.id, item.body)
			if e != nil {
				tx.Rollback()
				return count, e
			}
			affected, e := result.RowsAffected()
			if e != nil {
				tx.Rollback()
				return count, e
			}
			if affected != 1 {
				tx.Rollback()
				return count, fmt.Errorf("message %d changed during migration", item.id)
			}
			count++
		}
		if err = tx.Commit(); err != nil {
			return count, err
		}
		if len(batch) < 200 {
			return count, nil
		}
	}
}
