package chat

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var ErrInvalid = errors.New("data chat tidak valid")
var ErrEditExpired = errors.New("Pesan hanya bisa diedit dalam 2 menit sejak dikirim")
var ErrForbidden = errors.New("percakapan tidak tersedia")

type Person struct {
	ID             uint64 `json:"id"`
	Name           string `json:"name"`
	EmployeeCode   string `json:"employee_code"`
	DepartmentName string `json:"department_name"`
	JobTitle       string `json:"job_title"`
	AvatarURL      string `json:"avatar_url,omitempty"`
}
type Conversation struct {
	ID          uint64 `json:"id"`
	Type        string `json:"type"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MemberCount int    `json:"member_count"`
	MyRole      string `json:"my_role"`
	Peer        Person `json:"peer"`
	Preview     string `json:"preview"`
}
type Message struct {
	ID             uint64      `json:"id"`
	ConversationID uint64      `json:"conversation_id"`
	SenderID       uint64      `json:"sender_id"`
	ClientID       string      `json:"client_message_id"`
	Body           string      `json:"body"`
	CreatedAt      time.Time   `json:"created_at"`
	EditedAt       *time.Time  `json:"edited_at,omitempty"`
	ReplyID        *uint64     `json:"reply_to_message_id,omitempty"`
	ReplyBody      string      `json:"reply_body,omitempty"`
	Forwarded      bool        `json:"is_forwarded"`
	SenderName     string      `json:"sender_name"`
	Attachment     *Attachment `json:"attachment,omitempty"`
}

const messageColumns = "id,conversation_id,sender_id,client_message_id,body,created_at,edited_at,reply_to_message_id,is_forwarded,COALESCE((SELECT parent.body FROM messages parent WHERE parent.id=messages.reply_to_message_id AND parent.conversation_id=messages.conversation_id AND parent.deleted_at IS NULL),''),COALESCE((SELECT sender.name FROM users sender WHERE sender.id=messages.sender_id),'Pengguna')"

func (r *Repository) decryptMessage(m *Message) error {
	var err error
	m.Body, err = r.cipher.Decrypt(m.ConversationID, m.Body)
	if err != nil {
		return err
	}
	m.ReplyBody, err = r.cipher.Decrypt(m.ConversationID, m.ReplyBody)
	return err
}

type SendOptions struct {
	ReplyID   *uint64
	Forwarded bool
}

type Repository struct {
	db     *sql.DB
	cipher *MessageCipher
}

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }
func NewEncryptedRepository(db *sql.DB, cipher *MessageCipher) *Repository {
	return &Repository{db: db, cipher: cipher}
}

func (r *Repository) People(ctx context.Context, uid uint64, q string) ([]Person, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT u.id,u.name,u.employee_code,COALESCE(d.name,''),COALESCE(u.job_title,''),COALESCE(u.avatar_path,'') FROM users u LEFT JOIN departments d ON d.id=u.department_id WHERE u.is_active=1 AND u.id<>? AND (u.name LIKE ? OR u.employee_code LIKE ?) ORDER BY u.name,u.id`, uid, "%"+q+"%", "%"+q+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Person{}
	for rows.Next() {
		var p Person
		var avatarPath string
		if err = rows.Scan(&p.ID, &p.Name, &p.EmployeeCode, &p.DepartmentName, &p.JobTitle, &avatarPath); err != nil {
			return nil, err
		}
		if avatarPath != "" {
			p.AvatarURL = fmt.Sprintf("/api/v1/chat/people/%d/avatar", p.ID)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (r *Repository) List(ctx context.Context, uid uint64) ([]Conversation, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT c.id,c.type,COALESCE(c.name,''),COALESCE(c.description,''),own.member_role,
 (SELECT COUNT(*) FROM conversation_members members WHERE members.conversation_id=c.id AND members.left_at IS NULL),
 COALESCE(u.id,0),COALESCE(u.name,''),COALESCE(u.employee_code,''),COALESCE(d.name,''),COALESCE(u.job_title,''),COALESCE(u.avatar_path,''),COALESCE(m.body,'')
 FROM conversations c JOIN conversation_members own ON own.conversation_id=c.id AND own.user_id=? AND own.left_at IS NULL
 LEFT JOIN conversation_members peer ON peer.conversation_id=c.id AND peer.user_id<>? AND peer.left_at IS NULL AND c.type='DIRECT'
 LEFT JOIN users u ON u.id=peer.user_id LEFT JOIN departments d ON d.id=u.department_id
 LEFT JOIN messages m ON m.id=c.last_message_id AND m.deleted_at IS NULL
 WHERE c.type IN ('DIRECT','GROUP') ORDER BY COALESCE(m.created_at,c.created_at) DESC,c.id DESC`, uid, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Conversation{}
	for rows.Next() {
		var c Conversation
		var avatarPath string
		if err = rows.Scan(&c.ID, &c.Type, &c.Name, &c.Description, &c.MyRole, &c.MemberCount, &c.Peer.ID, &c.Peer.Name, &c.Peer.EmployeeCode, &c.Peer.DepartmentName, &c.Peer.JobTitle, &avatarPath, &c.Preview); err != nil {
			return nil, err
		}
		if avatarPath != "" {
			c.Peer.AvatarURL = fmt.Sprintf("/api/v1/chat/people/%d/avatar", c.Peer.ID)
		}
		if c.Preview, err = r.cipher.Decrypt(c.ID, c.Preview); err != nil {
			return nil, err
		}
		if c.Type == "GROUP" {
			c.Peer.Name = c.Name
			c.Peer.EmployeeCode = fmt.Sprintf("%d anggota", c.MemberCount)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
func (r *Repository) Direct(ctx context.Context, uid, peer uint64) (uint64, error) {
	if uid == peer || peer == 0 {
		return 0, ErrInvalid
	}
	a, b := uid, peer
	if a > b {
		a, b = b, a
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// A unique canonical key makes simultaneous starts converge on one conversation.
	var active uint64
	if err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=? AND is_active=1 LOCK IN SHARE MODE`, peer).Scan(&active); errors.Is(err, sql.ErrNoRows) {
		return 0, ErrForbidden
	} else if err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO conversations(type,direct_key,created_by) VALUES('DIRECT',?,?) ON DUPLICATE KEY UPDATE id=LAST_INSERT_ID(id)`, fmt.Sprintf("%d:%d", a, b), uid)
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO conversation_members(conversation_id,user_id) VALUES(?,?),(?,?) ON DUPLICATE KEY UPDATE user_id=VALUES(user_id)`, id, a, id, b)
	if err != nil {
		return 0, err
	}
	return uint64(id), tx.Commit()
}

type memberQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (r *Repository) Members(ctx context.Context, cid, uid uint64) ([]uint64, error) {
	return members(ctx, r.db, cid, uid)
}
func members(ctx context.Context, q memberQuerier, cid, uid uint64) ([]uint64, error) {
	rows, err := q.QueryContext(ctx, `SELECT cm.user_id,c.type FROM conversation_members cm JOIN conversations c ON c.id=cm.conversation_id JOIN users u ON u.id=cm.user_id WHERE cm.conversation_id=? AND c.type IN ('DIRECT','GROUP') AND cm.left_at IS NULL AND u.is_active=1`, cid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []uint64{}
	allowed := false
	kind := ""
	for rows.Next() {
		var id uint64
		if err = rows.Scan(&id, &kind); err != nil {
			return nil, err
		}
		ids = append(ids, id)
		if id == uid {
			allowed = true
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if !allowed || (kind == "DIRECT" && len(ids) != 2) {
		return nil, ErrForbidden
	}
	return ids, nil
}
func (r *Repository) History(ctx context.Context, cid, uid, before uint64) ([]Message, error) {
	if _, err := r.Members(ctx, cid, uid); err != nil {
		return nil, err
	}
	query := `SELECT ` + messageColumns + ` FROM messages WHERE conversation_id=? AND deleted_at IS NULL`
	args := []any{cid}
	if before > 0 {
		query += ` AND id<?`
		args = append(args, before)
	}
	query += ` ORDER BY id DESC LIMIT 50`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var m Message
		if err = rows.Scan(&m.ID, &m.ConversationID, &m.SenderID, &m.ClientID, &m.Body, &m.CreatedAt, &m.EditedAt, &m.ReplyID, &m.Forwarded, &m.ReplyBody, &m.SenderName); err != nil {
			return nil, err
		}
		if err = r.decryptMessage(&m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		out[i].Attachment, err = r.attachmentForMessage(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
func (r *Repository) Send(ctx context.Context, cid, uid uint64, client, body string, options ...SendOptions) (Message, []uint64, error) {
	if !validBody(body) || !validUUID(client) {
		return Message{}, nil, ErrInvalid
	}
	var option SendOptions
	if len(options) > 0 {
		option = options[0]
	}
	ids, err := r.Members(ctx, cid, uid)
	if err != nil {
		return Message{}, nil, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Message{}, nil, err
	}
	defer tx.Rollback()
	// Serialize only this conversation, preserving message order and last_message_id.
	var locked uint64
	if err = tx.QueryRowContext(ctx, `SELECT id FROM conversations WHERE id=? FOR UPDATE`, cid).Scan(&locked); err != nil {
		return Message{}, nil, err
	}
	ids, err = members(ctx, tx, cid, uid)
	if err != nil {
		return Message{}, nil, err
	}
	if option.ReplyID != nil {
		var reply uint64
		if err = tx.QueryRowContext(ctx, "SELECT id FROM messages WHERE id=? AND conversation_id=? AND deleted_at IS NULL LOCK IN SHARE MODE", *option.ReplyID, cid).Scan(&reply); errors.Is(err, sql.ErrNoRows) {
			return Message{}, nil, ErrForbidden
		} else if err != nil {
			return Message{}, nil, err
		}
	}
	encrypted, encryptErr := r.cipher.Encrypt(cid, body)
	if encryptErr != nil {
		return Message{}, nil, encryptErr
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO messages(conversation_id,sender_id,client_message_id,body,reply_to_message_id,is_forwarded) VALUES(?,?,?,?,?,?) ON DUPLICATE KEY UPDATE id=LAST_INSERT_ID(id)`, cid, uid, client, encrypted, option.ReplyID, option.Forwarded)
	if err != nil {
		return Message{}, nil, err
	}
	var m Message
	err = tx.QueryRowContext(ctx, `SELECT `+messageColumns+` FROM messages WHERE sender_id=? AND client_message_id=?`, uid, client).Scan(&m.ID, &m.ConversationID, &m.SenderID, &m.ClientID, &m.Body, &m.CreatedAt, &m.EditedAt, &m.ReplyID, &m.Forwarded, &m.ReplyBody, &m.SenderName)
	if err != nil {
		return Message{}, nil, err
	}
	if err = r.decryptMessage(&m); err != nil {
		return Message{}, nil, err
	}
	if m.ConversationID != cid || m.Body != body || !sameReply(m.ReplyID, option.ReplyID) || m.Forwarded != option.Forwarded {
		return Message{}, nil, ErrInvalid
	}
	_, err = tx.ExecContext(ctx, `UPDATE conversations SET last_message_id=GREATEST(COALESCE(last_message_id,0),?) WHERE id=?`, m.ID, cid)
	if err != nil {
		return Message{}, nil, err
	}
	err = tx.Commit()
	return m, ids, err
}

// Edit uses database time and the original creation time, so edits never extend the deadline.
func (r *Repository) Edit(ctx context.Context, cid, mid, uid uint64, body string) (Message, []uint64, error) {
	if !validBody(body) {
		return Message{}, nil, ErrInvalid
	}
	ids, err := r.Members(ctx, cid, uid)
	if err != nil {
		return Message{}, nil, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Message{}, nil, err
	}
	defer tx.Rollback()
	var locked uint64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM conversations WHERE id=? FOR UPDATE", cid).Scan(&locked); err != nil {
		return Message{}, nil, err
	}
	ids, err = members(ctx, tx, cid, uid)
	if err != nil {
		return Message{}, nil, err
	}
	var m Message
	err = tx.QueryRowContext(ctx, "SELECT "+messageColumns+" FROM messages WHERE id=? AND conversation_id=? AND sender_id=? AND deleted_at IS NULL FOR UPDATE", mid, cid, uid).Scan(&m.ID, &m.ConversationID, &m.SenderID, &m.ClientID, &m.Body, &m.CreatedAt, &m.EditedAt, &m.ReplyID, &m.Forwarded, &m.ReplyBody, &m.SenderName)
	if errors.Is(err, sql.ErrNoRows) {
		return Message{}, nil, ErrForbidden
	}
	if err != nil {
		return Message{}, nil, err
	}
	if err = r.decryptMessage(&m); err != nil {
		return Message{}, nil, err
	}
	encrypted, encryptErr := r.cipher.Encrypt(cid, body)
	if encryptErr != nil {
		return Message{}, nil, encryptErr
	}
	result, err := tx.ExecContext(ctx, "UPDATE messages SET body=?,edited_at=NOW(3) WHERE id=? AND created_at<=NOW(3) AND created_at>DATE_SUB(NOW(3),INTERVAL 2 MINUTE)", encrypted, mid)
	if err != nil {
		return Message{}, nil, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return Message{}, nil, err
	}
	if changed == 0 {
		return Message{}, nil, ErrEditExpired
	}
	if err = tx.QueryRowContext(ctx, "SELECT body,edited_at FROM messages WHERE id=?", mid).Scan(&m.Body, &m.EditedAt); err != nil {
		return Message{}, nil, err
	}
	if err = r.decryptMessage(&m); err != nil {
		return Message{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return Message{}, nil, err
	}
	return m, ids, nil
}
