// Package bridge menghubungkan bot ke server game (mis. plugin Minecraft)
// lewat websocket dengan protokol JSON minimal. Seam-nya adalah interface
// Bridge: mulai, berhenti, kirim permintaan, dan terima event.
package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"ashveil/internal/logx"
)

const (
	// EventQueueSize membatasi antrean event supaya server yang membanjiri
	// event tidak menghabiskan memori.
	EventQueueSize = 32

	maxFrameBytes    = 64 * 1024
	requestTimeout   = 5 * time.Second
	dialTimeout      = 10 * time.Second
	defaultBackoff   = time.Second
	defaultMaxBackof = 30 * time.Second
)

var (
	ErrNotConnected = errors.New("bridge belum terhubung")
	ErrDisconnected = errors.New("koneksi bridge terputus")
)

// Response adalah jawaban server untuk satu permintaan.
type Response struct {
	OK    bool
	Error string
	Data  json.RawMessage
}

// Status adalah isi data untuk permintaan "status".
type Status struct {
	Online  bool    `json:"online"`
	Players int     `json:"players"`
	Max     int     `json:"max"`
	TPS     float64 `json:"tps"`
	Version string  `json:"version"`
	MOTD    string  `json:"motd"`
}

// Online adalah isi data untuk permintaan "online".
type Online struct {
	Players []string `json:"players"`
}

// Event adalah kejadian dari server yang diteruskan ke grup mode terkait.
type Event struct {
	Event  string // "join" atau "leave"
	Player string
}

// Bridge adalah seam koneksi ke server game.
type Bridge interface {
	Start(ctx context.Context)
	Stop()
	Request(ctx context.Context, kind string) (Response, error)
	Events() <-chan Event
	Connected() bool
}

// wireRequest adalah frame yang dikirim bot ke server.
type wireRequest struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// wireFrame adalah frame yang diterima dari server: response, event, atau hello.
type wireFrame struct {
	Type   string          `json:"type"`
	ID     string          `json:"id"`
	OK     *bool           `json:"ok"`
	Error  string          `json:"error"`
	Data   json.RawMessage `json:"data"`
	Event  string          `json:"event"`
	Player string          `json:"player"`
}

type reply struct {
	resp Response
	err  error
}

// WSBridge adalah adapter websocket untuk seam Bridge. Satu koneksi dipakai
// bersama semua grup mode yang sama; koneksi tersambung ulang otomatis dengan
// jeda bertingkat.
type WSBridge struct {
	url   string
	token string

	events chan Event

	mu        sync.Mutex
	running   bool
	cancel    context.CancelFunc
	done      chan struct{}
	conn      *websocket.Conn
	connected bool
	pending   map[string]chan reply

	writeMu sync.Mutex
	nextID  atomic.Uint64

	initialBackoff time.Duration
	maxBackoff     time.Duration
}

// NewWebSocket membuat adapter websocket. URL harus ws:// atau wss:// dengan
// host yang valid; token opsional dikirim sebagai Authorization: Bearer.
func NewWebSocket(rawURL, token string) (*WSBridge, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "ws" && u.Scheme != "wss") || u.Host == "" {
		return nil, errors.New("URL bridge harus ws:// atau wss:// dengan host yang valid")
	}
	return &WSBridge{
		url:            u.String(),
		token:          strings.TrimSpace(token),
		events:         make(chan Event, EventQueueSize),
		pending:        map[string]chan reply{},
		initialBackoff: defaultBackoff,
		maxBackoff:     defaultMaxBackof,
	}, nil
}

// Start menjalankan koneksi di background; aman dipanggil berulang.
func (w *WSBridge) Start(parent context.Context) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running {
		return
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	w.running = true
	w.cancel = cancel
	w.done = make(chan struct{})
	done := w.done
	go func() {
		defer close(done)
		w.run(ctx)
	}()
}

// Stop menghentikan koneksi dan menunggu goroutine selesai; aman dipanggil berulang.
func (w *WSBridge) Stop() {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	cancel, done := w.cancel, w.done
	w.running = false
	w.mu.Unlock()
	cancel()
	w.mu.Lock()
	conn := w.conn
	w.mu.Unlock()
	if conn != nil {
		_ = conn.Close(websocket.StatusGoingAway, "berhenti")
	}
	<-done
}

// Connected melaporkan apakah websocket sedang tersambung.
func (w *WSBridge) Connected() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.connected
}

// Events mengembalikan antrean event dari server.
func (w *WSBridge) Events() <-chan Event {
	return w.events
}

// Request mengirim permintaan "status" atau "online" dan menunggu jawabannya.
func (w *WSBridge) Request(ctx context.Context, kind string) (Response, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != "status" && kind != "online" {
		return Response{}, fmt.Errorf("jenis permintaan bridge tidak dikenal: %s", kind)
	}
	id := strconv.FormatUint(w.nextID.Add(1), 10)
	payload, err := json.Marshal(wireRequest{Type: kind, ID: id})
	if err != nil {
		return Response{}, err
	}
	ch := make(chan reply, 1)
	w.mu.Lock()
	conn := w.conn
	if conn == nil || !w.connected {
		w.mu.Unlock()
		return Response{}, ErrNotConnected
	}
	w.pending[id] = ch
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		delete(w.pending, id)
		w.mu.Unlock()
	}()

	wctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	w.writeMu.Lock()
	err = conn.Write(wctx, websocket.MessageText, payload)
	w.writeMu.Unlock()
	if err != nil {
		return Response{}, fmt.Errorf("kirim permintaan bridge: %w", err)
	}
	select {
	case r := <-ch:
		return r.resp, r.err
	case <-wctx.Done():
		if ctx.Err() != nil {
			return Response{}, ctx.Err()
		}
		return Response{}, errors.New("server tidak menjawab tepat waktu")
	}
}

func (w *WSBridge) run(ctx context.Context) {
	backoff := w.initialBackoff
	for {
		if ctx.Err() != nil {
			return
		}
		conn, err := w.dial(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			logx.Warnf("bridge: gagal terhubung: %v", err)
			if !sleepCtx(ctx, backoff) {
				return
			}
			backoff = nextBackoff(backoff, w.maxBackoff)
			continue
		}
		backoff = w.initialBackoff
		w.setConn(conn)
		logx.Successf("bridge: terhubung ke server")
		err = w.readLoop(ctx, conn)
		w.clearConn(conn)
		if ctx.Err() != nil {
			return
		}
		logx.Warnf("bridge: koneksi terputus: %v", err)
		if !sleepCtx(ctx, backoff) {
			return
		}
		backoff = nextBackoff(backoff, w.maxBackoff)
	}
}

func (w *WSBridge) dial(ctx context.Context) (*websocket.Conn, error) {
	dctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	opts := &websocket.DialOptions{HTTPHeader: http.Header{}}
	if w.token != "" {
		opts.HTTPHeader.Set("Authorization", "Bearer "+w.token)
	}
	conn, _, err := websocket.Dial(dctx, w.url, opts)
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(maxFrameBytes)
	return conn, nil
}

func (w *WSBridge) setConn(conn *websocket.Conn) {
	w.mu.Lock()
	w.conn = conn
	w.connected = true
	w.mu.Unlock()
}

// clearConn melepas koneksi yang putus dan menggagalkan semua permintaan
// yang masih menunggu jawaban.
func (w *WSBridge) clearConn(conn *websocket.Conn) {
	w.mu.Lock()
	if w.conn == conn {
		w.conn = nil
		w.connected = false
	}
	pending := w.pending
	w.pending = map[string]chan reply{}
	w.mu.Unlock()
	_ = conn.CloseNow()
	for _, ch := range pending {
		select {
		case ch <- reply{err: ErrDisconnected}:
		default:
		}
	}
}

func (w *WSBridge) readLoop(ctx context.Context, conn *websocket.Conn) error {
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		w.handleFrame(data)
	}
}

func (w *WSBridge) handleFrame(data []byte) {
	var f wireFrame
	if err := json.Unmarshal(data, &f); err != nil {
		logx.Warnf("bridge: frame bukan JSON valid diabaikan")
		return
	}
	switch f.Type {
	case "response":
		if f.ID == "" {
			return
		}
		resp := Response{OK: f.OK != nil && *f.OK, Error: strings.TrimSpace(f.Error), Data: f.Data}
		w.mu.Lock()
		ch := w.pending[f.ID]
		delete(w.pending, f.ID)
		w.mu.Unlock()
		if ch != nil {
			select {
			case ch <- reply{resp: resp}:
			default:
			}
		}
	case "event":
		ev := Event{Event: strings.ToLower(strings.TrimSpace(f.Event)), Player: strings.TrimSpace(f.Player)}
		if (ev.Event != "join" && ev.Event != "leave") || ev.Player == "" {
			logx.Warnf("bridge: event tidak dikenal diabaikan")
			return
		}
		select {
		case w.events <- ev:
		default:
			logx.Warnf("bridge: antrean event penuh, event %s dibuang", ev.Event)
		}
	case "hello":
		logx.Infof("bridge: sapaan server diterima")
	default:
		logx.Warnf("bridge: tipe frame tidak dikenal diabaikan")
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func nextBackoff(cur, max time.Duration) time.Duration {
	if cur <= 0 {
		cur = defaultBackoff
	}
	next := cur * 2
	if next > max {
		return max
	}
	return next
}
