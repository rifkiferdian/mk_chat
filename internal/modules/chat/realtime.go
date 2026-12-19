package chat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"company-chat/internal/config"
	"company-chat/internal/modules/auth"
	"company-chat/internal/platform/httpx"
	"company-chat/internal/platform/storage"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

type client struct {
	conn  *websocket.Conn
	queue chan []byte
}
type Hub struct {
	mu        sync.Mutex
	clients   map[uint64]map[*client]bool
	closed    bool
	onMessage func(Message)
}

func NewHub() *Hub { return &Hub{clients: make(map[uint64]map[*client]bool)} }
func (h *Hub) add(uid uint64, c *client) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || len(h.clients[uid]) >= 8 {
		return false
	}
	if h.clients[uid] == nil {
		h.clients[uid] = map[*client]bool{}
	}
	h.clients[uid][c] = true
	return true
}
func (h *Hub) remove(uid uint64, c *client) {
	h.mu.Lock()
	delete(h.clients[uid], c)
	if len(h.clients[uid]) == 0 {
		delete(h.clients, uid)
	}
	h.mu.Unlock()
	c.conn.Close()
}

// Configure before accepting connections. The hook only receives committed messages.
func (h *Hub) SetMessageHook(hook func(Message)) { h.onMessage = hook }
func (h *Hub) publish(ids []uint64, m Message) {
	h.publishEvent(ids, m, "message.created")
	if h.onMessage != nil {
		h.onMessage(m)
	}
}
func (h *Hub) publishEvent(ids []uint64, m Message, event string) {
	data, _ := json.Marshal(gin.H{"type": event, "message": m})
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, id := range ids {
		for c := range h.clients[id] {
			select {
			case c.queue <- data:
			default:
				c.conn.Close()
			}
		}
	}
}
func (h *Hub) online(ids []uint64) []uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	result := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if len(h.clients[id]) > 0 {
			result = append(result, id)
		}
	}
	return result
}
func (h *Handler) Presence(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	raw := strings.Split(c.Query("ids"), ",")
	if len(raw) > 200 {
		httpx.Error(c, 400, "Terlalu banyak pengguna")
		return
	}
	ids := make([]uint64, 0, len(raw))
	for _, item := range raw {
		if item == "" {
			continue
		}
		id, err := strconv.ParseUint(item, 10, 64)
		if err != nil || id == 0 {
			httpx.Error(c, 400, "ID pengguna tidak valid")
			return
		}
		if id != u.ID {
			ids = append(ids, id)
		}
	}
	httpx.Success(c, 200, "OK", gin.H{"online_user_ids": h.hub.online(ids)}, nil)
}
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for _, clients := range h.clients {
		for c := range clients {
			c.conn.Close()
		}
	}
}

type Handler struct {
	repo       *Repository
	hub        *Hub
	auth       *auth.Service
	timeout    time.Duration
	appName    string
	origin     string
	webOrigins string
	storage    *storage.Local
	maxUpload  int64
}

func NewHandler(r *Repository, h *Hub, a *auth.Service, cfg config.Config) *Handler {
	return &Handler{repo: r, hub: h, auth: a, timeout: cfg.Database.QueryTimeout, appName: cfg.App.Name, origin: strings.TrimRight(cfg.App.BaseURL, "/"), webOrigins: cfg.CORSOrigins, maxUpload: cfg.Storage.MaxUploadBytes}
}
func (h *Handler) SetAttachmentStorage(s *storage.Local) { h.storage = s }
func (h *Handler) Page(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	department := "-"
	if u.DepartmentID != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
		defer cancel()
		var name string
		if err := h.repo.db.QueryRowContext(ctx, "SELECT name FROM departments WHERE id=?", *u.DepartmentID).Scan(&name); err == nil && strings.TrimSpace(name) != "" {
			department = name
		}
	}
	c.HTML(200, "chat", gin.H{"Title": "Chat pribadi", "AppName": h.appName, "User": u, "Active": "chat", "MyDepartment": department})
}
func (h *Handler) result(c *gin.Context, data any, err error) {
	if err != nil {
		status := 500
		message := "Gagal memproses chat"
		if err == ErrGroupAdmin {
			status = 403
			message = err.Error()
		}
		if err == ErrGroupFull {
			status = 400
			message = err.Error()
		}
		if err == ErrEditExpired {
			status = 409
			message = err.Error()
		}
		if err == ErrInvalid {
			status = 400
			message = err.Error()
		}
		if err == ErrForbidden {
			status = 404
			message = err.Error()
		}
		httpx.Error(c, status, message)
		return
	}
	httpx.Success(c, 200, "OK", data, nil)
}
func (h *Handler) People(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	q := c.Query("q")
	if len(q) > 150 {
		h.result(c, nil, ErrInvalid)
		return
	}
	v, e := h.repo.People(ctx, u.ID, q)
	h.result(c, v, e)
}
func (h *Handler) List(c *gin.Context) {
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	v, e := h.repo.List(ctx, u.ID)
	h.result(c, v, e)
}
func (h *Handler) Direct(c *gin.Context) {
	var req struct {
		UserID uint64 `json:"user_id"`
	}
	if c.ShouldBindJSON(&req) != nil {
		h.result(c, nil, ErrInvalid)
		return
	}
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	id, e := h.repo.Direct(ctx, u.ID, req.UserID)
	h.result(c, gin.H{"id": id}, e)
}
func (h *Handler) History(c *gin.Context) {
	cid, e := parseID(c.Param("id"))
	if e != nil {
		h.result(c, nil, e)
		return
	}
	var before uint64
	if c.Query("before_id") != "" {
		before, e = parseID(c.Query("before_id"))
		if e != nil {
			h.result(c, nil, e)
			return
		}
	}
	u, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	v, e := h.repo.History(ctx, cid, u.ID, before)
	h.result(c, v, e)
}

type sendRequest struct {
	ConversationID uint64  `json:"conversation_id"`
	ClientID       string  `json:"client_message_id"`
	Body           string  `json:"body"`
	ReplyID        *uint64 `json:"reply_to_message_id"`
}

func validBody(body string) bool {
	return utf8.ValidString(body) && strings.TrimSpace(body) != "" && utf8.RuneCountInString(body) <= 4000 && len(body) <= 16000
}
func validMessage(req sendRequest) bool {
	return req.ConversationID > 0 && validUUID(req.ClientID) && validBody(req.Body)
}
func (h *Handler) Socket(c *gin.Context) {
	upgrader := websocket.Upgrader{Subprotocols: []string{"mk-chat"}, ReadBufferSize: 1024, WriteBufferSize: 4096, CheckOrigin: func(r *http.Request) bool {
		o := r.Header.Get("Origin")
		if o == "" {
			_, cookieAuth := auth.TokenFromRequest(c)
			return cookieAuth == "bearer"
		}
		u, e := url.Parse(o)
		if e == nil && u.User == nil && (u.Scheme == "https" || u.Scheme == "http") {
			_, source := auth.TokenFromRequest(c)
			if source == "bearer" {
				for _, allowed := range strings.Split(h.webOrigins, ",") {
					if strings.TrimSpace(allowed) == o {
						return true
					}
				}
			}
		}
		return e == nil && (u.Scheme == "https" || u.Scheme == "http") && u.User == nil && (o == h.origin || u.Host == r.Host)
	}}
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	u, _ := auth.CurrentUser(c)
	token, _ := auth.TokenFromRequest(c)
	cl := &client{conn, make(chan []byte, 64)}
	if !h.hub.add(u.ID, cl) {
		conn.Close()
		return
	}
	defer h.hub.remove(u.ID, cl)
	// Exactly one writer; bounded queues isolate slow clients. No goroutine per message.
	done := make(chan struct{})
	defer close(done)
	go func() {
		defer conn.Close()
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case data := <-cl.queue:
				conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if conn.WriteMessage(websocket.TextMessage, data) != nil {
					return
				}
			case <-ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), h.timeout)
				_, _, e := h.auth.Authenticate(ctx, token)
				cancel()
				if e != nil {
					return
				}
				if conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second)) != nil {
					return
				}
			}
		}
	}()
	conn.SetReadLimit(20000)
	conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(60 * time.Second)) })
	allowance := 20.0
	last := time.Now()
	for {
		var req sendRequest
		if conn.ReadJSON(&req) != nil {
			return
		}
		now := time.Now()
		allowance += now.Sub(last).Seconds() * 5
		if allowance > 20 {
			allowance = 20
		}
		last = now
		var e error
		var m Message
		var ids []uint64
		if allowance < 1 {
			e = ErrInvalid
		} else {
			allowance--
			if !validMessage(req) {
				e = ErrInvalid
			} else {
				ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
				_, _, e = h.auth.Authenticate(ctx, token)
				if e == nil {
					m, ids, e = h.repo.Send(ctx, req.ConversationID, u.ID, req.ClientID, req.Body, SendOptions{ReplyID: req.ReplyID})
				}
				cancel()
			}
		}
		if e != nil {
			data, _ := json.Marshal(gin.H{"type": "message.error", "client_message_id": req.ClientID, "error": "Pesan gagal dikirim. Periksa akses, koneksi, dan isi pesan."})
			select {
			case cl.queue <- data:
			default:
				return
			}
			continue
		}
		h.hub.publish(ids, m)
	}
}

func (h *Handler) Edit(c *gin.Context) {
	cid, err := parseID(c.Param("id"))
	if err != nil {
		h.result(c, nil, err)
		return
	}
	mid, err := parseID(c.Param("messageID"))
	if err != nil {
		h.result(c, nil, err)
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	if c.ShouldBindJSON(&req) != nil || !validBody(req.Body) {
		h.result(c, nil, ErrInvalid)
		return
	}
	user, _ := auth.CurrentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()
	message, ids, err := h.repo.Edit(ctx, cid, mid, user.ID, req.Body)
	if err == nil {
		h.hub.publishEvent(ids, message, "message.updated")
	}
	h.result(c, message, err)
}
