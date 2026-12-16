package chat

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func TestMessageValidation(t *testing.T) {
	good := sendRequest{ConversationID: 1, ClientID: "68ed7536-755c-491e-95cf-e1a42adebb72", Body: "Halo 👋"}
	if !validMessage(good) {
		t.Fatal("valid message rejected")
	}
	for _, change := range []func(*sendRequest){func(r *sendRequest) { r.ConversationID = 0 }, func(r *sendRequest) { r.ClientID = "invalid" }, func(r *sendRequest) { r.Body = " \n\t" }, func(r *sendRequest) { r.Body = strings.Repeat("a", 4001) }, func(r *sendRequest) { r.Body = string([]byte{255}) }} {
		r := good
		change(&r)
		if validMessage(r) {
			t.Fatal("invalid message accepted")
		}
	}
	good.Body = strings.Repeat("👋", 4000)
	if !validMessage(good) {
		t.Fatal("unicode boundary rejected")
	}
}

func TestHubOnlyPublishesToParticipantsAcrossDevices(t *testing.T) {
	h := NewHub()
	sender := &client{queue: make(chan []byte, 64)}
	receiver := &client{queue: make(chan []byte, 64)}
	secondDevice := &client{queue: make(chan []byte, 64)}
	outsider := &client{queue: make(chan []byte, 64)}
	h.add(1, sender)
	h.add(2, receiver)
	h.add(2, secondDevice)
	h.add(3, outsider)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); h.publish([]uint64{1, 2}, Message{ID: 9, Body: "private"}) }()
	}
	wg.Wait()
	for _, c := range []*client{sender, receiver, secondDevice} {
		if len(c.queue) != 20 {
			t.Fatalf("received %d events", len(c.queue))
		}
		var event struct {
			Type    string  `json:"type"`
			Message Message `json:"message"`
		}
		if err := json.Unmarshal(<-c.queue, &event); err != nil || event.Type != "message.created" || event.Message.ID != 9 {
			t.Fatal("invalid event")
		}
	}
	if len(outsider.queue) != 0 {
		t.Fatal("private message leaked")
	}
}
func TestConnectionLimit(t *testing.T) {
	h := NewHub()
	for i := 0; i < 8; i++ {
		if !h.add(1, &client{}) {
			t.Fatal("connection rejected early")
		}
	}
	if h.add(1, &client{}) {
		t.Fatal("unbounded connections")
	}
}

func TestSlowClientDoesNotBlockAndShutdownRejectsNewConnections(t *testing.T) {
	accepted := make(chan *websocket.Conn, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err == nil {
			accepted <- conn
		}
	}))
	defer s.Close()
	remote, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(s.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	conn := <-accepted
	defer conn.Close()
	h := NewHub()
	slow := &client{conn: conn, queue: make(chan []byte, 1)}
	fast := &client{queue: make(chan []byte, 4)}
	h.add(1, slow)
	h.add(2, fast)
	h.publish([]uint64{1, 2}, Message{ID: 1})
	done := make(chan struct{})
	go func() { h.publish([]uint64{1, 2}, Message{ID: 2}); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("slow receiver blocked hub")
	}
	if len(fast.queue) != 2 {
		t.Fatal("healthy receiver missed message")
	}
	// Remove the queue-only test client before closing real connections.
	h.mu.Lock()
	delete(h.clients, 2)
	h.mu.Unlock()
	h.Close()
	if h.add(3, &client{}) {
		t.Fatal("accepted a connection after shutdown")
	}
}

func TestSocketRejectsForeignAndMissingCookieOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{origin: "https://company.example"}
	r := gin.New()
	r.GET("/ws", h.Socket)
	s := httptest.NewServer(r)
	defer s.Close()
	for _, origin := range []string{"https://evil.example", ""} {
		headers := http.Header{"Cookie": []string{"company_chat_session=test"}}
		if origin != "" {
			headers.Set("Origin", origin)
		}
		conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(s.URL, "http")+"/ws", headers)
		if conn != nil {
			conn.Close()
		}
		if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
			t.Fatalf("origin %q was not rejected", origin)
		}
		resp.Body.Close()
	}
}
