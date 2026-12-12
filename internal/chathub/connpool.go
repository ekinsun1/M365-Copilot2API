package chathub

import (
	"context"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type pooledConn struct {
	conn      *websocket.Conn
	created   time.Time
	handshook bool
}

const maxPoolPerKey = 2

// MaxPoolPerKey is the number of idle connections kept per account. Exported so
// the keep-alive loop refills only to the pool's real capacity.
const MaxPoolPerKey = maxPoolPerKey

type ConnPool struct {
	mu     sync.Mutex
	conns  map[string][]*pooledConn // key = oid|tid, up to maxPoolPerKey connections
	dialer *websocket.Dialer
	header http.Header
	stop   chan struct{}
}

func NewConnPool(dialer *websocket.Dialer, header http.Header) *ConnPool {
	p := &ConnPool{
		conns:  make(map[string][]*pooledConn),
		dialer: dialer,
		header: header,
		stop:   make(chan struct{}),
	}
	go p.gcLoop()
	return p
}

func (p *ConnPool) key(oid, tid string) string { return oid + "|" + tid }

func (p *ConnPool) keyForSandbox(oid, tid string, disableCodeInterpreter bool) string {
	if disableCodeInterpreter {
		return oid + "|" + tid + "|noci"
	}
	return p.key(oid, tid)
}

func (p *ConnPool) keyForWSURL(oid, tid, wsURL string) string {
	if wsURL != "" && !strings.Contains(wsURL, "EnableCodeInterpreterConversion") {
		return p.keyForSandbox(oid, tid, true)
	}
	return p.keyForSandbox(oid, tid, false)
}

func (p *ConnPool) Take(ctx context.Context, oid, tid string, wsURL string) (*websocket.Conn, bool, error) {
	p.mu.Lock()
	key := p.keyForWSURL(oid, tid, wsURL)
	conns := p.conns[key]
	for i := len(conns) - 1; i >= 0; i-- {
		pc := conns[i]
		if time.Since(pc.created) < 2*time.Minute && pc.handshook {
			p.conns[key] = append(conns[:i], conns[i+1:]...)
			p.mu.Unlock()
			return pc.conn, true, nil
		}
		pc.conn.Close()
		conns = append(conns[:i], conns[i+1:]...)
		p.conns[key] = conns
	}
	p.mu.Unlock()

	conn, resp, err := p.dialer.DialContext(ctx, wsURL, p.header.Clone())
	if err != nil {
		if resp != nil {
			log.Printf("[connpool] dial failed oid=%s status=%d", oid, resp.StatusCode)
		}
		return nil, false, err
	}
	return conn, false, nil
}

func (p *ConnPool) Warm(ctx context.Context, acc Account, wsURL string) bool {
	if wsURL == "" {
		return false
	}
	key := p.keyForWSURL(acc.OID, acc.TID, wsURL)

	p.mu.Lock()
	if len(p.conns[key]) >= maxPoolPerKey {
		p.mu.Unlock()
		return false
	}
	p.mu.Unlock()

	conn, resp, err := p.dialer.DialContext(ctx, wsURL, p.header.Clone())
	if err != nil {
		if resp != nil {
			log.Printf("[connpool] warm dial failed oid=%s status=%d err=%v", acc.OID, resp.StatusCode, err)
		} else {
			log.Printf("[connpool] warm dial failed oid=%s err=%v", acc.OID, err)
		}
		return false
	}

	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"protocol":"json","version":1}`+"\x1e")); err != nil {
		log.Printf("[connpool] warm handshake send failed: %v", err)
		conn.Close()
		return false
	}
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, _, err = conn.ReadMessage()
	if err != nil {
		log.Printf("[connpool] warm handshake recv failed: %v", err)
		conn.Close()
		return false
	}
	_ = conn.SetReadDeadline(time.Time{})

	p.mu.Lock()
	if len(p.conns[key]) >= maxPoolPerKey {
		conn.Close()
		p.mu.Unlock()
		return false
	}
	p.conns[key] = append(p.conns[key], &pooledConn{conn: conn, created: time.Now(), handshook: true})
	p.mu.Unlock()

	log.Printf("[connpool] warmed connection oid=%s tid=%s", acc.OID, acc.TID)
	return true
}

// Idle returns how many pooled, still-fresh connections this pool currently
// holds for the account across sandbox buckets.
func (p *ConnPool) Idle(oid, tid string) int {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	n := 0
	for _, key := range []string{p.keyForSandbox(oid, tid, false), p.keyForSandbox(oid, tid, true)} {
		for _, pc := range p.conns[key] {
			if now.Sub(pc.created) < 2*time.Minute && pc.handshook {
				n++
			}
		}
	}
	return n
}

// IdleForSandbox returns pooled fresh connections matching the account's Code
// Interpreter isolation mode so pool refills match actual request traffic.
func (p *ConnPool) IdleForSandbox(oid, tid string, disableCodeInterpreter bool) int {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	n := 0
	for _, pc := range p.conns[p.keyForSandbox(oid, tid, disableCodeInterpreter)] {
		if now.Sub(pc.created) < 2*time.Minute && pc.handshook {
			n++
		}
	}
	return n
}

func (p *ConnPool) Return(oid, tid string, conn *websocket.Conn) {
	if conn == nil {
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	_ = conn.SetWriteDeadline(time.Time{})
	key := p.key(oid, tid)
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.conns[key]) >= maxPoolPerKey {
		conn.Close()
		return
	}
	p.conns[key] = append(p.conns[key], &pooledConn{conn: conn, created: time.Now(), handshook: true})
}

func (p *ConnPool) Discard(oid, tid string, conn *websocket.Conn) {
	if conn != nil {
		conn.Close()
	}
}

func (p *ConnPool) GC() {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for k, conns := range p.conns {
		kept := conns[:0]
		for _, pc := range conns {
			if now.Sub(pc.created) > 2*time.Minute {
				pc.conn.Close()
			} else {
				kept = append(kept, pc)
			}
		}
		if len(kept) == 0 {
			delete(p.conns, k)
		} else {
			p.conns[k] = kept
		}
	}
}

func (p *ConnPool) Close() {
	close(p.stop)
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, conns := range p.conns {
		for _, pc := range conns {
			pc.conn.Close()
		}
		delete(p.conns, k)
	}
}

func (p *ConnPool) Stats() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	total := 0
	details := make([]map[string]any, 0)
	for k, conns := range p.conns {
		for _, pc := range conns {
			total++
			details = append(details, map[string]any{"key": k, "age_ms": time.Since(pc.created).Milliseconds(), "handshook": pc.handshook})
		}
	}
	return map[string]any{"mode": "connpool", "pooled_connections": total, "details": details}
}

func (p *ConnPool) gcLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-p.stop:
			return
		case <-ticker.C:
			p.GC()
		}
	}
}
