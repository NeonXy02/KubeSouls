// Package term connects a WebSocket to a shell. Binary messages are terminal
// bytes both ways, text messages from the browser are {"cols":80,"rows":24}.
package term

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"time"

	"github.com/coder/websocket"
	"k8s.io/client-go/tools/remotecommand"
)

// Close codes that the frontend explains to the player.
const (
	CloseTooMany = websocket.StatusCode(4001)
	CloseFailed  = websocket.StatusCode(4002)
)

// ReadLimit leaves room for a pasted manifest.
const ReadLimit = 1 << 20

// Shell opens a terminal in a toolbox pod.
type Shell func(ctx context.Context, pod string, env []string, stdin io.Reader, stdout io.Writer, sizes remotecommand.TerminalSizeQueue) error

// Serve runs a shell until one of the two sides leaves. touch is called for
// everything that the player types.
func Serve(ctx context.Context, conn *websocket.Conn, touch func(), run func(ctx context.Context, stdin io.Reader, stdout io.Writer, sizes remotecommand.TerminalSizeQueue) error) {
	conn.SetReadLimit(ReadLimit)
	ctx, cancel := context.WithCancel(ctx)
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
			touch()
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
		defer cancel()
		KeepAlive(ctx, conn, 30*time.Second)
	}()
	err := run(ctx, stdin, writer{ctx, conn}, sizes)
	if err != nil && ctx.Err() == nil {
		slog.Warn("terminal closed", "error", err)
		conn.Close(CloseFailed, "terminal unavailable")
		return
	}
	conn.Close(websocket.StatusNormalClosure, "")
}

// KeepAlive returns when the other side stops answering, or when ctx ends.
func KeepAlive(ctx context.Context, conn *websocket.Conn, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			p, done := context.WithTimeout(ctx, min(every, 10*time.Second))
			err := conn.Ping(p)
			done()
			if err != nil {
				return
			}
		}
	}
}

// Relay copies messages between two sockets until one of them closes, and
// closes the other one for the same reason.
func Relay(ctx context.Context, a, b *websocket.Conn) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.SetReadLimit(ReadLimit)
	b.SetReadLimit(ReadLimit)
	pipe := func(from, to *websocket.Conn) {
		for {
			kind, data, err := from.Read(ctx)
			if err == nil {
				err = to.Write(ctx, kind, data)
			}
			if err != nil {
				code := websocket.CloseStatus(err)
				if code < 1000 || code == websocket.StatusNoStatusRcvd || code == websocket.StatusAbnormalClosure {
					code = CloseFailed
				}
				to.Close(code, "")
				cancel()
				return
			}
		}
	}
	go pipe(a, b)
	pipe(b, a)
}

type writer struct {
	ctx  context.Context
	conn *websocket.Conn
}

func (w writer) Write(p []byte) (int, error) {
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
