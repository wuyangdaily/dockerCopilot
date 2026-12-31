package reverse

import (
	"bufio"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/onlyLTY/dockerCopilot/internal/dockup/agent"
	"github.com/onlyLTY/dockerCopilot/internal/dockup/config"
)

type Hub struct {
	store *config.Store
	log   *slog.Logger
	mu    sync.Mutex
	conns map[string]*agentConn
}

type agentConn struct {
	server  config.StoredAgent
	enc     *json.Encoder
	flusher http.Flusher
	body    io.Closer
	jobs    map[string]chan envelope
	mu      sync.Mutex
}

type envelope struct {
	Type  string          `json:"type"`
	ID    string          `json:"id,omitempty"`
	Path  string          `json:"path,omitempty"`
	Body  json.RawMessage `json:"body,omitempty"`
	Error string          `json:"error,omitempty"`
}

func NewHub(store *config.Store, log *slog.Logger) *Hub {
	return &Hub{store: store, log: log, conns: map[string]*agentConn{}}
}

func (h *Hub) Handle(w http.ResponseWriter, r *http.Request) {
	if rc := http.NewResponseController(w); rc != nil {
		_ = rc.EnableFullDuplex()
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	name := strings.TrimSpace(r.Header.Get("X-DockUP-Name"))
	if token == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !h.tokenKnown(token) {
		http.Error(w, "pair first", http.StatusUnauthorized)
		return
	}
	server, _, err := h.store.AddOrUpdateReverseServer(name, token)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// Hijack the connection and speak chunked HTTP directly. The panel's
	// go-zero middleware chain wraps the ResponseWriter in layers that
	// hide full-duplex support, so responses on this long-lived stream
	// get buffered and never reach the agent.
	var out io.Writer = w
	var in io.Reader = r.Body
	var closer io.Closer = r.Body
	var flusher http.Flusher
	if hj, ok := w.(http.Hijacker); ok {
		if netConn, rw, err := hj.Hijack(); err == nil {
			defer netConn.Close()
			_, _ = io.WriteString(rw, "HTTP/1.1 200 OK\r\nContent-Type: application/x-ndjson\r\nTransfer-Encoding: chunked\r\n\r\n")
			_ = rw.Flush()
			out = &chunkedWriter{w: rw}
			in = &chunkedReader{r: rw.Reader}
			closer = netConn
		}
	}
	if out == io.Writer(w) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		flusher, _ = w.(http.Flusher)
	}
	conn := &agentConn{server: server, enc: json.NewEncoder(out), flusher: flusher, body: closer, jobs: map[string]chan envelope{}}
	h.mu.Lock()
	h.conns[server.ID] = conn
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		if h.conns[server.ID] == conn {
			delete(h.conns, server.ID)
		}
		h.mu.Unlock()
	}()
	_ = conn.enc.Encode(envelope{Type: "hello", ID: server.ID})
	if h.log != nil {
		h.log.Info("reverse agent connected", "server", server.Name, "id", server.ID)
	}
	if flusher != nil {
		flusher.Flush()
	}
	dec := json.NewDecoder(in)
	for {
		var msg envelope
		if err := dec.Decode(&msg); err != nil {
			if err != io.EOF && h.log != nil {
				h.log.Warn("reverse agent disconnected", "server", server.Name, "error", err)
			}
			return
		}
		if msg.ID != "" {
			conn.mu.Lock()
			ch := conn.jobs[msg.ID]
			conn.mu.Unlock()
			if ch != nil {
				select {
				case ch <- msg:
				default:
				}
			}
		}
	}
}

func (h *Hub) tokenKnown(token string) bool {
	for _, s := range h.store.Servers() {
		if subtle.ConstantTimeCompare([]byte(s.Token), []byte(token)) == 1 {
			return true
		}
	}
	for _, p := range h.store.PendingPairs() {
		if subtle.ConstantTimeCompare([]byte(p.Token), []byte(token)) == 1 {
			return true
		}
	}
	return false
}

func (h *Hub) Request(ctx context.Context, id, path string, body any) (json.RawMessage, error) {
	h.mu.Lock()
	conn := h.conns[id]
	h.mu.Unlock()
	if conn == nil {
		return nil, fmt.Errorf("agent offline")
	}
	var raw json.RawMessage
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		raw = b
	}
	jobID := fmt.Sprintf("%d", time.Now().UnixNano())
	ch := make(chan envelope, 1)
	conn.mu.Lock()
	conn.jobs[jobID] = ch
	err := conn.enc.Encode(envelope{Type: "request", ID: jobID, Path: path, Body: raw})
	if err == nil && conn.flusher != nil {
		conn.flusher.Flush()
	}
	conn.mu.Unlock()
	if h.log != nil && err == nil {
		h.log.Info("reverse request sent", "server", conn.server.Name, "path", path)
	}
	if err != nil {
		return nil, err
	}
	defer func() { conn.mu.Lock(); delete(conn.jobs, jobID); conn.mu.Unlock() }()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case resp := <-ch:
		if resp.Error != "" {
			return nil, fmt.Errorf("%s", resp.Error)
		}
		return resp.Body, nil
	}
}

func (h *Hub) OnlineIDs() map[string]bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := map[string]bool{}
	for id := range h.conns {
		m[id] = true
	}
	return m
}

func (h *Hub) IsOnline(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.conns[id] != nil
}

var _ = agent.Snapshot{}

// Close drops every agent connection. Called when this hub is replaced
// (config reload) or DockUP stops: without it agents stay attached to the
// old hub, look offline to the new one, and never reconnect because their
// TCP connection is still open.
func (h *Hub) Close() {
	h.mu.Lock()
	conns := make([]*agentConn, 0, len(h.conns))
	for id, conn := range h.conns {
		conns = append(conns, conn)
		delete(h.conns, id)
	}
	h.mu.Unlock()
	for _, conn := range conns {
		if conn.body != nil {
			_ = conn.body.Close()
		}
	}
}

// chunkedWriter writes each Write as one HTTP chunk and flushes.
type chunkedWriter struct{ w *bufio.ReadWriter }

func (c *chunkedWriter) Write(p []byte) (int, error) {
	if _, err := fmt.Fprintf(c.w, "%x\r\n", len(p)); err != nil {
		return 0, err
	}
	if _, err := c.w.Write(p); err != nil {
		return 0, err
	}
	if _, err := io.WriteString(c.w, "\r\n"); err != nil {
		return 0, err
	}
	return len(p), c.w.Flush()
}

// chunkedReader decodes an HTTP chunked request body.
type chunkedReader struct {
	r    *bufio.Reader
	left int
	done bool
}

func (c *chunkedReader) Read(p []byte) (int, error) {
	if c.done {
		return 0, io.EOF
	}
	if c.left == 0 {
		line, err := c.r.ReadString('\n')
		if err != nil {
			return 0, err
		}
		size, err := strconv.ParseInt(strings.TrimSpace(strings.SplitN(line, ";", 2)[0]), 16, 64)
		if err != nil {
			return 0, err
		}
		if size == 0 {
			c.done = true
			return 0, io.EOF
		}
		c.left = int(size)
	}
	if len(p) > c.left {
		p = p[:c.left]
	}
	n, err := c.r.Read(p)
	c.left -= n
	if c.left == 0 {
		// consume trailing CRLF
		_, _ = c.r.ReadString('\n')
	}
	return n, err
}
