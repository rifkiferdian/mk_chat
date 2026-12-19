package push

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"company-chat/internal/modules/auth"
	"company-chat/internal/modules/chat"
	"company-chat/internal/platform/httpx"
	"github.com/gin-gonic/gin"
)

type Service struct {
	db     *sql.DB
	sender Sender
}
type Delivery struct {
	ID, DeviceID, MessageID, ConversationID, UserID uint64
	Token                                           string
	Attempts                                        int
}

func New(db *sql.DB, sender Sender) *Service { return &Service{db, sender} }

var devicePattern = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-4[a-fA-F0-9]{3}-[89aAbB][a-fA-F0-9]{3}-[a-fA-F0-9]{12}$`)
var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_:\-]{20,512}$`)

func (s *Service) Register(c *gin.Context) {
	var in struct {
		DeviceID string `json:"device_id"`
		Token    string `json:"token"`
		Platform string `json:"platform"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2048)
	if c.ShouldBindJSON(&in) != nil || !devicePattern.MatchString(in.DeviceID) || !tokenPattern.MatchString(in.Token) || in.Platform != "android" {
		httpx.Error(c, 400, "Data perangkat tidak valid")
		return
	}
	user, userOK := auth.CurrentUser(c)
	session, sessionOK := auth.CurrentSession(c)
	if !userOK || !sessionOK {
		httpx.Error(c, 401, "Silakan login kembali")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	// Rebinding a device to a different staff account discards its previous queue.
	tx, err := s.db.BeginTx(ctx, nil)
	if err == nil {
		defer tx.Rollback()
		var lockedUser uint64
		err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=? FOR UPDATE`, user.ID).Scan(&lockedUser)
		if err == nil {
			_, err = tx.ExecContext(ctx, `DELETE d FROM push_devices d JOIN user_sessions us ON us.id=d.session_id WHERE d.user_id=? AND (us.revoked_at IS NOT NULL OR us.expires_at<=NOW(3))`, user.ID)
		}
		var devices int
		if err == nil {
			err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM push_devices WHERE user_id=? AND device_id<>?`, user.ID, in.DeviceID).Scan(&devices)
		}
		if err != nil {
			httpx.Error(c, 500, "Gagal mendaftarkan perangkat")
			return
		}
		if devices >= 10 {
			httpx.Error(c, 409, "Batas perangkat tercapai. Keluar dari perangkat lama terlebih dahulu.")
			return
		}
		_, err = tx.ExecContext(ctx, `DELETE q FROM push_deliveries q JOIN push_devices d ON d.id=q.device_id WHERE (d.device_id=? OR d.token=?) AND d.user_id<>?`, in.DeviceID, in.Token, user.ID)
		if err == nil {
			_, err = tx.ExecContext(ctx, `DELETE FROM push_devices WHERE token=? AND device_id<>?`, in.Token, in.DeviceID)
		}
		if err == nil {
			_, err = tx.ExecContext(ctx, `INSERT INTO push_devices(device_id,user_id,session_id,token) VALUES(?,?,?,?) ON DUPLICATE KEY UPDATE user_id=VALUES(user_id),session_id=VALUES(session_id),token=VALUES(token),updated_at=NOW(3)`, in.DeviceID, user.ID, session.ID, in.Token)
		}
		if err == nil {
			err = tx.Commit()
		}
	}
	if err != nil {
		httpx.Error(c, 500, "Gagal mendaftarkan perangkat")
		return
	}
	httpx.Success(c, 200, "Perangkat terdaftar", gin.H{}, nil)
}

// Enqueue is invoked only after a new chat message has committed. Unique keys
// deduplicate HTTP retries and websocket replays. No Firebase request runs here.
func (s *Service) Enqueue(m chat.Message) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := s.db.ExecContext(ctx, `INSERT IGNORE INTO push_deliveries(device_id,message_id,user_id,session_id)
 SELECT d.id,m.id,d.user_id,d.session_id FROM messages m
 JOIN conversation_members cm ON cm.conversation_id=m.conversation_id AND cm.left_at IS NULL AND cm.is_muted=0
 JOIN push_devices d ON d.user_id=cm.user_id
 JOIN user_sessions us ON us.id=d.session_id AND us.revoked_at IS NULL AND us.expires_at>NOW(3)
 JOIN users u ON u.id=d.user_id AND u.is_active=1
 WHERE m.id=? AND m.sender_id<>d.user_id AND m.deleted_at IS NULL AND m.created_at>=d.updated_at
 AND COALESCE(cm.last_read_message_id,0)<m.id`, m.ID)
	if err != nil {
		slog.Error("push_enqueue_failed", "message_id", m.ID)
	}
}

func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	cleanup := time.NewTicker(time.Hour)
	defer cleanup.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-cleanup.C:
			cleanupCtx, stop := context.WithTimeout(ctx, 5*time.Second)
			_, err := s.db.ExecContext(cleanupCtx, `DELETE FROM push_deliveries WHERE completed_at<DATE_SUB(NOW(3),INTERVAL 7 DAY)`)
			if err == nil {
				_, err = s.db.ExecContext(cleanupCtx, `DELETE d FROM push_devices d JOIN user_sessions us ON us.id=d.session_id WHERE us.revoked_at IS NOT NULL OR us.expires_at<=NOW(3)`)
			}
			stop()
			if err != nil {
				slog.Error("push_cleanup_failed")
			}
		case <-ticker.C:
			for n := 0; n < 50 && ctx.Err() == nil; n++ {
				ok, err := s.deliverNext(ctx)
				if err != nil {
					slog.Error("push_delivery_failed")
					break
				}
				if !ok {
					break
				}
			}
		}
	}
}

func (s *Service) deliverNext(parent context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var id uint64
	err = tx.QueryRowContext(ctx, `SELECT id FROM push_deliveries WHERE completed_at IS NULL AND available_at<=NOW(3) AND (lease_until IS NULL OR lease_until<NOW(3)) ORDER BY id LIMIT 1 FOR UPDATE`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE push_deliveries SET lease_until=DATE_ADD(NOW(3),INTERVAL 30 SECOND),attempts=attempts+1 WHERE id=?`, id)
	if err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	var d Delivery
	// Authorization is checked again immediately before sending, including logout,
	// staff deactivation, leaving a group, muting and messages already read.
	err = s.db.QueryRowContext(ctx, `SELECT q.id,d.id,m.id,m.conversation_id,d.user_id,d.token,q.attempts
 FROM push_deliveries q JOIN push_devices d ON d.id=q.device_id AND d.user_id=q.user_id AND d.session_id=q.session_id
 JOIN user_sessions us ON us.id=d.session_id AND us.revoked_at IS NULL AND us.expires_at>NOW(3)
 JOIN users u ON u.id=d.user_id AND u.is_active=1
 JOIN messages m ON m.id=q.message_id AND m.deleted_at IS NULL
 JOIN conversation_members cm ON cm.conversation_id=m.conversation_id AND cm.user_id=d.user_id AND cm.left_at IS NULL AND cm.is_muted=0
 WHERE q.id=? AND q.created_at>DATE_SUB(NOW(3),INTERVAL 15 MINUTE) AND COALESCE(cm.last_read_message_id,0)<m.id`, id).Scan(&d.ID, &d.DeviceID, &d.MessageID, &d.ConversationID, &d.UserID, &d.Token, &d.Attempts)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return true, err
	}
	if err == nil {
		sendCtx, stop := context.WithTimeout(ctx, 10*time.Second)
		err = s.sender.Send(sendCtx, d)
		stop()
		if err != nil && s.sender.Invalid(err) {
			_, deleteErr := s.db.ExecContext(ctx, `DELETE FROM push_devices WHERE id=? AND token=?`, d.DeviceID, d.Token)
			return true, deleteErr
		}
		if err != nil && d.Attempts < 5 {
			_, err = s.db.ExecContext(ctx, `UPDATE push_deliveries SET lease_until=NULL,available_at=DATE_ADD(NOW(3),INTERVAL ? SECOND) WHERE id=?`, 5*(1<<d.Attempts), id)
			return true, err
		}
	}
	_, err = s.db.ExecContext(ctx, `UPDATE push_deliveries SET completed_at=NOW(3),lease_until=NULL WHERE id=?`, id)
	return true, err
}
