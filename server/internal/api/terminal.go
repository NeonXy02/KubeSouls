package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"k8s.io/client-go/tools/remotecommand"

	"kubesouls/internal/shop"
)

// Protocol of /ws/terminal: binary messages are terminal bytes both ways,
// text messages from the browser are {"cols":80,"rows":24}.

// Close codes that the frontend explains to the player.
const (
	closeTooMany = websocket.StatusCode(4001)
	closeFailed  = websocket.StatusCode(4002)
)

func (s *Server) terminalSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := s.accept(w, r)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	select {
	case s.terminals <- struct{}{}:
		defer func() { <-s.terminals }()
	default:
		conn.Close(closeTooMany, "too many terminals")
		return
	}
	conn.SetReadLimit(1 << 20) // room for a pasted manifest

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	sizes := &sizeQueue{ctx: ctx, ch: make(chan remotecommand.TerminalSize, 1)}
	stdin, stdinWriter := io.Pipe()
	defer stdin.Close()
	go func() {
		defer cancel()
		defer stdinWriter.Close()
		for {
			kind, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			s.Engine.Touch()
			if kind == websocket.MessageText {
				var z struct{ Cols, Rows uint16 }
				if json.Unmarshal(data, &z) == nil && z.Cols > 0 && z.Rows > 0 {
					sizes.push(remotecommand.TerminalSize{Width: z.Cols, Height: z.Rows})
				}
				continue
			}
			if _, err := stdinWriter.Write(data); err != nil {
				return
			}
		}
	}()
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				p, done := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Ping(p)
				done()
				if err != nil {
					cancel()
					return
				}
			}
		}
	}()

	var env []string
	if p, err := s.Store.Profile(ctx); err == nil && p.Owns(shop.AliasPack) {
		env = append(env, "KUBESOULS_ALIAS_PACK=1")
	}
	err = s.Shell(ctx, env, stdin, wsWriter{ctx, conn}, sizes)
	if err != nil && ctx.Err() == nil {
		slog.Warn("terminal closed", "error", err)
		conn.Close(closeFailed, "terminal unavailable")
		return
	}
	conn.Close(websocket.StatusNormalClosure, "")
}

type wsWriter struct {
	ctx  context.Context
	conn *websocket.Conn
}

func (w wsWriter) Write(p []byte) (int, error) {
	ctx, cancel := context.WithTimeout(w.ctx, 10*time.Second)
	defer cancel()
	if err := w.conn.Write(ctx, websocket.MessageBinary, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// sizeQueue keeps only the latest size.
type sizeQueue struct {
	ctx context.Context
	ch  chan remotecommand.TerminalSize
}

func (q *sizeQueue) push(z remotecommand.TerminalSize) {
	select {
	case <-q.ch:
	default:
	}
	q.ch <- z // only one goroutine pushes, so there is room now
}

func (q *sizeQueue) Next() *remotecommand.TerminalSize {
	select {
	case <-q.ctx.Done():
		return nil
	case z := <-q.ch:
		return &z
	}
}
