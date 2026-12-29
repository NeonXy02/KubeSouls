package coop

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"k8s.io/client-go/tools/remotecommand"

	"kubesouls/internal/mission"
	"kubesouls/internal/term"
)

// The protocol between the two servers, all on port 8443 with TLS:
//
//	GET /coop/v1/hello     who is there, version, and if a room is open
//	GET /coop/v1/link      WebSocket: the first message is an entry, then
//	                       requests go up and updates come down
//	GET /coop/v1/terminal  WebSocket: the shell of the guest

// Reasons why the host turns a guest away.
const (
	reasonClosed   = "closed"   // no room is open
	reasonVersion  = "version"  // the two games are not the same version
	reasonPassword = "password" // wrong password, or the name is taken
	reasonThrottle = "throttled"
	reasonRefused  = "refused" // the host said no
	reasonRemoved  = "removed"
	reasonBusy     = "busy"    // there is already a guest
	reasonInvalid  = "invalid" // bad name or password
	reasonSession  = "session" // this connection is no longer valid
	reasonEnded    = "ended"   // the host has closed the room
	reasonReplaced = "replaced"
)

type reason string

func (r reason) Error() string { return string(r) }

type greeting struct {
	Game    string `json:"game"`
	Version string `json:"version"`
	Open    bool   `json:"open"`
}

type entry struct {
	Version  string `json:"version"`
	Name     string `json:"name"`
	Password string `json:"password,omitempty"`
	Session  string `json:"session,omitempty"`
	Look     Look   `json:"look"`
}

type request struct {
	ID  int    `json:"id"`
	Do  string `json:"do"`
	Arg string `json:"arg,omitempty"`
}

// update is every message from the host. Only some fields are set.
type update struct {
	Waiting bool   `json:"waiting,omitempty"` // the host has to answer the door
	Refused string `json:"refused,omitempty"`
	Retry   int    `json:"retry,omitempty"` // seconds
	Session string `json:"session,omitempty"`

	Now  int64           `json:"now,omitempty"` // the clock of the host, unix milliseconds
	Room *Room           `json:"room,omitempty"`
	Game json.RawMessage `json:"game,omitempty"`

	Reply int             `json:"reply,omitempty"`
	Error string          `json:"error,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
}

const (
	maxEntry  = 64 << 10
	beat      = 5 * time.Second // both sides notice in this time that the other is gone
	doorOpens = 3 * time.Minute // how long a stranger waits for an answer
)

// TLS is the configuration of the listener.
func (h *Host) TLS() *tls.Config {
	return &tls.Config{Certificates: []tls.Certificate{h.cert}, MinVersion: tls.VersionTLS13}
}

// Handler serves the co-op API and nothing else of the game.
func (h *Host) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /coop/v1/hello", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(greeting{"kubesouls", h.Version, h.Active()})
	})
	mux.HandleFunc("GET /coop/v1/link", h.serveLink)
	mux.HandleFunc("GET /coop/v1/terminal", h.serveTerminal)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A browser has no business here: only servers call, and they send no Origin.
		if r.Header.Get("Origin") != "" {
			http.Error(w, "this port is for the co-op mode of KubeSouls", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func write(ctx context.Context, conn *websocket.Conn, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, b)
}

func read(ctx context.Context, conn *websocket.Conn, to any) error {
	_, b, err := conn.Read(ctx)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, to)
}

func (h *Host) serveLink(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(maxEntry)
	refuse := func(why string, retry time.Duration) {
		_ = write(r.Context(), conn, update{Refused: why, Retry: int((retry + time.Second - 1) / time.Second)})
		conn.Close(websocket.StatusNormalClosure, "")
	}
	first, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	var e entry
	err = read(first, conn, &e)
	cancel()
	if err != nil {
		return
	}
	secret, l, err := h.enter(r.Context(), conn, e)
	var why reason
	var wait throttled
	switch {
	case errors.As(err, &wait):
		refuse(reasonThrottle, time.Duration(wait))
		return
	case errors.As(err, &why):
		refuse(string(why), 0)
		return
	case err != nil:
		slog.Warn("a guest could not enter", "error", err)
		return
	}
	defer h.leave(l)
	slog.Info("the guest is connected", "name", e.Name)
	h.Notify()
	if write(l.ctx, conn, update{Session: secret}) != nil {
		return
	}
	go func() {
		defer l.cancel()
		term.KeepAlive(l.ctx, conn, beat)
	}()
	go h.send(l, conn)
	go h.receive(l, conn)
	select {
	case <-l.ctx.Done():
	case why := <-l.goodbye:
		refuse(why, 0) // before cancel, which cuts the connection
	}
}

type throttled time.Duration

func (t throttled) Error() string { return reasonThrottle }

// enter checks who is at the door. It returns the secret for the next time.
func (h *Host) enter(ctx context.Context, conn *websocket.Conn, e entry) (string, *link, error) {
	if e.Version != h.Version {
		return "", nil, reason(reasonVersion)
	}
	if !h.Active() {
		if e.Session != "" {
			return "", nil, reason(reasonEnded)
		}
		return "", nil, reason(reasonClosed)
	}
	if e.Session != "" {
		h.mu.Lock()
		ok := h.session != "" && subtle.ConstantTimeCompare([]byte(sessionHash(e.Session)), []byte(h.session)) == 1
		h.mu.Unlock()
		if !ok {
			return "", nil, reason(reasonSession)
		}
		return h.admit(ctx, "", e.Look)
	}
	if !ValidName(e.Name) || !ValidPassword(e.Password) {
		return "", nil, reason(reasonInvalid)
	}
	if wait := h.throttle.wait(e.Name); wait > 0 {
		return "", nil, throttled(wait)
	}
	name, hash, err := h.Store.CoopHash(ctx, e.Name)
	if err != nil {
		return "", nil, err
	}
	if hash != "" {
		if !checkPassword(hash, e.Password) {
			h.throttle.fail(e.Name)
			return "", nil, reason(reasonPassword)
		}
		h.throttle.ok(e.Name)
		return h.admit(ctx, name, e.Look)
	}
	if err := h.askHost(ctx, conn, e); err != nil {
		return "", nil, err
	}
	return h.admit(ctx, e.Name, e.Look)
}

// askHost waits until the host lets a new player in, and makes the account.
func (h *Host) askHost(ctx context.Context, conn *websocket.Conn, e entry) error {
	k := &knock{name: e.Name, answer: make(chan bool, 1)}
	h.mu.Lock()
	r := h.room
	if r == nil || h.knock != nil || strings.EqualFold(e.Name, r.Host.Name) || (r.Guest != nil && (r.Guest.Online || r.Playing)) {
		h.mu.Unlock()
		return reason(reasonBusy)
	}
	h.knock = k
	h.mu.Unlock()
	h.Notify()
	defer func() {
		h.mu.Lock()
		if h.knock == k {
			h.knock = nil
		}
		h.mu.Unlock()
		h.Notify()
	}()
	if err := write(ctx, conn, update{Waiting: true}); err != nil {
		return err
	}
	// The guest sends nothing while it waits: a read only ends when it leaves.
	// The loop of an accepted guest needs the connection, so ping instead.
	ctx, cancel := context.WithTimeout(ctx, doorOpens)
	defer cancel()
	t := time.NewTicker(beat)
	defer t.Stop()
	for {
		select {
		case yes := <-k.answer:
			if !yes {
				return reason(reasonRefused)
			}
			hash, err := hashPassword(e.Password)
			if err != nil {
				return err
			}
			return h.Store.AddCoopPlayer(ctx, e.Name, hash)
		case <-ctx.Done():
			return reason(reasonRefused)
		case <-t.C:
			if err := write(ctx, conn, update{Waiting: true}); err != nil {
				return err
			}
		}
	}
}

// admit gives the place of the guest to a player who has proved who they are.
// name is "" for the guest who comes back with the secret.
func (h *Host) admit(ctx context.Context, name string, look Look) (string, *link, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.room
	if r == nil {
		return "", nil, reason(reasonEnded)
	}
	if name == "" {
		if r.Guest == nil {
			return "", nil, reason(reasonSession)
		}
		name = r.Guest.Name
	}
	if strings.EqualFold(name, r.Host.Name) {
		return "", nil, reason(reasonBusy)
	}
	same := r.Guest != nil && strings.EqualFold(r.Guest.Name, name)
	if r.Guest != nil && !same && (r.Guest.Online || r.Playing) {
		return "", nil, reason(reasonBusy)
	}
	if h.link != nil { // the same player from another window, or a dead connection
		h.link.dismiss(reasonReplaced)
	}
	if !same {
		r.Guest = &Player{Name: name}
		if r.Host.Role != "" {
			r.Guest.Role = otherRole(r.Host.Role)
		}
	}
	r.Guest.Online, r.Guest.Look = true, look.clean()
	r.LostAt, r.Asking, r.Alone = 0, false, false
	h.Engine.Hold(false)
	h.Engine.Touch()
	c, cancel := context.WithCancel(ctx)
	l := &link{ctx: c, cancel: cancel, goodbye: make(chan string, 1)}
	h.link = l
	secret, hash := newSession()
	h.session = hash
	h.save()
	if err := h.Store.SeeCoopPlayer(ctx, name); err != nil {
		slog.Warn("cannot record the visit", "error", err)
	}
	return secret, l, nil
}

func otherRole(role string) string {
	if role == mission.RoleDev {
		return mission.RolePlatform
	}
	return mission.RoleDev
}

// leave runs when a connection ends, for whatever reason.
func (h *Host) leave(l *link) {
	l.cancel()
	h.mu.Lock()
	if h.link == l { // otherwise the guest is already back, or was sent away
		h.link = nil
		h.lost()
		h.save()
		slog.Info("the guest is gone")
	}
	h.mu.Unlock()
	h.Notify()
}

// send pushes room and game after each change, and now and then for the
// signals, which change without events.
func (h *Host) send(l *link, conn *websocket.Conn) {
	defer l.cancel()
	changed, stop := h.Subscribe()
	defer stop()
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		h.mu.Lock()
		var room *Room
		if h.room != nil && h.link == l {
			room = h.room.copy()
		}
		h.mu.Unlock()
		if room == nil {
			<-l.ctx.Done() // the goodbye is on its way
			return
		}
		u := update{Room: room, Now: time.Now().UnixMilli()}
		if room.Playing {
			game, err := h.Game(l.ctx)
			if err == nil {
				u.Game, err = json.Marshal(game)
			}
			if err != nil {
				slog.Error("cannot describe the game to the guest", "error", err)
			}
		}
		if write(l.ctx, conn, u) != nil {
			return
		}
		select {
		case <-l.ctx.Done():
			return
		case <-t.C:
		case <-changed:
			select {
			case <-l.ctx.Done():
				return
			case <-time.After(100 * time.Millisecond): // collect a burst
			}
		}
	}
}

func (h *Host) receive(l *link, conn *websocket.Conn) {
	defer l.cancel()
	for {
		var q request
		if err := read(l.ctx, conn, &q); err != nil {
			return
		}
		if q.Do == "leave" {
			h.mu.Lock()
			if h.link == l && h.room != nil {
				h.dismiss(reasonEnded)
			}
			h.mu.Unlock()
			h.Notify()
			return
		}
		out := update{Reply: q.ID}
		data, err := h.Do(l.ctx, SideGuest, q.Do, q.Arg)
		if err == nil && data != nil {
			out.Data, err = json.Marshal(data)
		}
		if err != nil {
			out.Error = err.Error()
		}
		if write(l.ctx, conn, out) != nil {
			return
		}
	}
}

// serveTerminal opens the shell of the guest, in a pod of its own.
func (h *Host) serveTerminal(w http.ResponseWriter, r *http.Request) {
	secret := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	h.mu.Lock()
	ok := h.link != nil && h.room != nil && h.room.Playing && h.session != "" &&
		subtle.ConstantTimeCompare([]byte(sessionHash(secret)), []byte(h.session)) == 1
	var l *link
	if ok {
		l = h.link
	}
	h.mu.Unlock()
	if !ok {
		http.Error(w, reasonSession, http.StatusUnauthorized)
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	select {
	case h.shells <- struct{}{}:
		defer func() { <-h.shells }()
	default:
		conn.Close(term.CloseTooMany, "too many terminals")
		return
	}
	env := h.Env(SideGuest)
	if r.URL.Query().Get("alias") == "1" {
		env = append(env, "KUBESOULS_ALIAS_PACK=1")
	}
	// The shell ends with the connection of the guest: a removed player has none.
	term.Serve(l.ctx, conn, h.Engine.Touch, func(ctx context.Context, stdin io.Reader, stdout io.Writer, sizes remotecommand.TerminalSizeQueue) error {
		return h.Shell(ctx, h.GuestPod, env, stdin, stdout, sizes)
	})
}
