package chat

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"company-chat/internal/modules/auth"
	"company-chat/internal/platform/httpx"
	"github.com/gin-gonic/gin"
)

type Attachment struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	MIME string `json:"mime_type"`
	Size int64  `json:"size"`
	URL  string `json:"url"`
}

func (r *Repository) attachmentForMessage(ctx context.Context, mid uint64) (*Attachment, error) {
	var a Attachment
	err := r.db.QueryRowContext(ctx, "SELECT id,original_name,mime_type,file_size FROM message_attachments WHERE message_id=? LIMIT 1", mid).Scan(&a.ID, &a.Name, &a.MIME, &a.Size)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a.URL = fmt.Sprintf("/api/v1/chat/attachments/%d", a.ID)
	return &a, nil
}

func attachmentMIME(data []byte, name string) string {
	detected := http.DetectContentType(data)
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".jpg", ".jpeg":
		if detected == "image/jpeg" && validImageDimensions(data) {
			return "image/jpeg"
		}
	case ".png":
		if detected == "image/png" && validImageDimensions(data) {
			return "image/png"
		}
	case ".webp":
		if detected == "image/webp" {
			return "image/webp"
		}
	case ".pdf":
		if detected == "application/pdf" {
			return "application/pdf"
		}
	case ".txt":
		if strings.HasPrefix(detected, "text/plain") {
			return "text/plain; charset=utf-8"
		}
	case ".docx":
		if detected == "application/zip" && validOfficeArchive(data, "word/document.xml") {
			return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
		}
	case ".xlsx":
		if detected == "application/zip" && validOfficeArchive(data, "xl/workbook.xml") {
			return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		}
	}
	return ""
}

func validImageDimensions(data []byte) bool {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	return err == nil && config.Width > 0 && config.Height > 0 && int64(config.Width)*int64(config.Height) <= 40_000_000
}

func validOfficeArchive(data []byte, mainFile string) bool {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) > 10_000 {
		return false
	}
	var contentTypes, document bool
	var uncompressed uint64
	for _, file := range archive.File {
		if strings.Contains(file.Name, "\\") || strings.HasPrefix(file.Name, "/") || strings.Contains(file.Name, "../") || strings.HasSuffix(strings.ToLower(file.Name), "vbaproject.bin") {
			return false
		}
		uncompressed += file.UncompressedSize64
		if uncompressed > 100*1024*1024 {
			return false
		}
		if file.Name == "[Content_Types].xml" {
			contentTypes = true
		}
		if file.Name == mainFile {
			document = true
		}
	}
	return contentTypes && document
}

func validAttachmentName(name string) bool {
	if name == "" || name == "." || name == "/" || len(name) > 255 || !utf8.ValidString(name) {
		return false
	}
	for _, char := range name {
		if unicode.IsControl(char) {
			return false
		}
	}
	return true
}

func (h *Handler) UploadAttachment(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.maxUpload+1024*1024)
	cid, err := parseID(c.PostForm("conversation_id"))
	if err != nil {
		h.result(c, nil, ErrInvalid)
		return
	}
	client := c.PostForm("client_message_id")
	if !validUUID(client) {
		h.result(c, nil, ErrInvalid)
		return
	}
	file, err := c.FormFile("file")
	if err != nil || file.Size < 1 || file.Size > h.maxUpload {
		httpx.Error(c, 400, "Ukuran file tidak valid atau melebihi batas unggah")
		return
	}
	name := filepath.Base(strings.ReplaceAll(file.Filename, "\\", "/"))
	if !validAttachmentName(name) {
		h.result(c, nil, ErrInvalid)
		return
	}
	ids, err := h.repo.Members(c.Request.Context(), cid, u.ID)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	source, err := file.Open()
	if err != nil {
		h.result(c, nil, err)
		return
	}
	defer source.Close()
	plain, err := io.ReadAll(io.LimitReader(source, h.maxUpload+1))
	if err != nil {
		h.result(c, nil, err)
		return
	}
	if int64(len(plain)) > h.maxUpload {
		httpx.Error(c, 413, "File terlalu besar")
		return
	}
	kind := attachmentMIME(plain, name)
	if kind == "" {
		httpx.Error(c, 400, "Jenis file tidak didukung. Gunakan JPG, PNG, WebP, PDF, TXT, DOCX, atau XLSX")
		return
	}
	sealed, err := h.repo.cipher.EncryptBytes(cid, plain)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	var random [16]byte
	if _, err = rand.Read(random[:]); err != nil {
		h.result(c, nil, err)
		return
	}
	key := "chat/" + hex.EncodeToString(random[:])
	_, err = h.storage.Save(c.Request.Context(), key, bytes.NewReader(sealed))
	if err != nil {
		h.result(c, nil, err)
		return
	}
	committed := false
	defer func() {
		if !committed {
			h.storage.Delete(c.Request.Context(), key)
		}
	}()
	tx, err := h.repo.db.BeginTx(c.Request.Context(), nil)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	defer tx.Rollback()
	var locked uint64
	err = tx.QueryRowContext(c.Request.Context(), "SELECT id FROM conversations WHERE id=? FOR UPDATE", cid).Scan(&locked)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	ids, err = members(c.Request.Context(), tx, cid, u.ID)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	encrypted, err := h.repo.cipher.Encrypt(cid, name)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	typ := "FILE"
	if strings.HasPrefix(kind, "image/") {
		typ = "IMAGE"
	}
	result, err := tx.ExecContext(c.Request.Context(), "INSERT INTO messages(conversation_id,sender_id,client_message_id,message_type,body) VALUES(?,?,?,?,?)", cid, u.ID, client, typ, encrypted)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	mid, err := result.LastInsertId()
	if err != nil {
		h.result(c, nil, err)
		return
	}
	result, err = tx.ExecContext(c.Request.Context(), "INSERT INTO message_attachments(message_id,original_name,storage_path,mime_type,file_size) VALUES(?,?,?,?,?)", mid, name, key, kind, len(plain))
	if err != nil {
		h.result(c, nil, err)
		return
	}
	aid, err := result.LastInsertId()
	if err != nil {
		h.result(c, nil, err)
		return
	}
	_, err = tx.ExecContext(c.Request.Context(), "UPDATE conversations SET last_message_id=? WHERE id=?", mid, cid)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	var m Message
	err = tx.QueryRowContext(c.Request.Context(), "SELECT "+messageColumns+" FROM messages WHERE id=?", mid).Scan(&m.ID, &m.ConversationID, &m.SenderID, &m.ClientID, &m.Body, &m.CreatedAt, &m.EditedAt, &m.ReplyID, &m.Forwarded, &m.ReplyBody, &m.SenderName)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	if err = h.repo.decryptMessage(&m); err != nil {
		h.result(c, nil, err)
		return
	}
	m.Attachment = &Attachment{ID: uint64(aid), Name: name, MIME: kind, Size: int64(len(plain)), URL: fmt.Sprintf("/api/v1/chat/attachments/%d", aid)}
	if err = tx.Commit(); err != nil {
		h.result(c, nil, err)
		return
	}
	committed = true
	h.hub.publish(ids, m)
	h.result(c, m, nil)
}

func (h *Handler) DownloadAttachment(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	aid, err := parseID(c.Param("id"))
	if err != nil {
		h.result(c, nil, ErrInvalid)
		return
	}
	var cid uint64
	var key, name, kind string
	err = h.repo.db.QueryRowContext(c.Request.Context(), `SELECT m.conversation_id,a.storage_path,a.original_name,a.mime_type FROM message_attachments a JOIN messages m ON m.id=a.message_id JOIN conversation_members cm ON cm.conversation_id=m.conversation_id AND cm.user_id=? AND cm.left_at IS NULL WHERE a.id=? AND m.deleted_at IS NULL`, u.ID, aid).Scan(&cid, &key, &name, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		h.result(c, nil, ErrForbidden)
		return
	}
	if err != nil {
		h.result(c, nil, err)
		return
	}
	source, err := h.storage.Open(c.Request.Context(), key)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	defer source.Close()
	sealed, err := io.ReadAll(source)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	plain, err := h.repo.cipher.DecryptBytes(cid, sealed)
	if err != nil {
		h.result(c, nil, err)
		return
	}
	disposition := "attachment"
	if strings.HasPrefix(kind, "image/") || kind == "application/pdf" {
		disposition = "inline"
	}
	c.Header("Content-Type", kind)
	c.Header("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": name}))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	c.Data(http.StatusOK, kind, plain)
}

func (h *Handler) PersonAvatar(c *gin.Context) {
	id, err := parseID(c.Param("id"))
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	var key string
	err = h.repo.db.QueryRowContext(c.Request.Context(), "SELECT COALESCE(avatar_path,'') FROM users WHERE id=? AND is_active=1", id).Scan(&key)
	if err != nil || key == "" {
		c.Status(http.StatusNotFound)
		return
	}
	kind := map[string]string{".jpg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"}[strings.ToLower(filepath.Ext(key))]
	if kind == "" {
		c.Status(http.StatusNotFound)
		return
	}
	file, err := h.storage.Open(c.Request.Context(), key)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer file.Close()
	c.Header("Content-Type", kind)
	c.Header("Content-Disposition", "inline")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	_, _ = io.Copy(c.Writer, file)
}
