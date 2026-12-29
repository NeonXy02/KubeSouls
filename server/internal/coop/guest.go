package coop

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/coder/websocket"

	"kubesouls/internal/store"
	"kubesouls/internal/term"
)

// DefaultPort is where a host listens.
const DefaultPort = "8443"

// States of the connection to a host.
const (
	LinkChecking = "checking" // looking for the host
	LinkConfirm  = "confirm"  // first time: compare the code
	LinkChanged  = "changed"  // the host shows another certificate
	LinkWaiting  = "waiting"  // the host has to accept
	LinkJoined   = "joined"
	LinkLost     = "lost"   // trying again
	LinkFailed   = "failed" // Error says why
)

// Failures that the guest finds by itself. The others are the reasons of the host.
const (
	failUnreachable = "unreachable" // nobody answers at that address
	failRefused     = "noport"      // the computer answers, the port is closed
	failNotGame     = "notgame"     // something else answers
)

// GuestView is the connection as the page shows it.
type GuestView struct {
	Status      string `json:"status"`
	Error       string `json:"error,omitempty"`
	Address     string `json:"address"`
	Name        string `json:"name"`
	Code        string `json:"code,omitempty"`        // to compare by voice
	OldHost     string `json:"oldHost,omitempty"`     // who had another certificate at this address
	HostVersion string `json:"hostVersion,omitempty"` // with the error "version"
	MyVersion   string `json:"myVersion,omitempty"`
	Update      string `json:"update,omitempty"` // who has to update: host or guest
	Retry       int    `json:"retry,omitempty"`  // seconds, with the error "throttled"
	Skew        int64  `json:"-"`                // milliseconds from the clock here to the one of the host
}

// Guest is the side of the co-op mode that joins a room.
type Guest struct {
	Version string
	Store   *store.Store
	Notify  func()
	OnGame  func(json.RawMessage) // hears every update of a game, one at a time

	mu      sync.Mutex
	ctx     context.Context
	cancel  context.CancelFunc // of the current attempt
	run     int                // tells the attempts apart
	view    *GuestView
	conn    *websocket.Conn
	saved   savedJoin
	room    *Room
	game    json.RawMessage
	next    int
	replies map[int]chan update
	confirm chan struct{}
}

type savedJoin struct {
	Address, Name, Fingerprint, Session string
	Look                                Look
}

// Run carries on with the room of before a restart. Call it once.
func (g *Guest) Run(ctx context.Context) {
	g.mu.Lock()
	g.ctx = ctx
	g.replies = map[int]chan update{}
	g.mu.Unlock()
	var old savedJoin
	ok, err := g.Store.Value(ctx, "join", &old)
	if err != nil {
		slog.Error("cannot read the co-op connection", "error", err)
	}
	if ok && old.Session != "" {
		g.start(old, "", LinkLost)
	}
}

// View returns nil when the player is not joining any room.
func (g *Guest) View() (*GuestView, *Room, json.RawMessage) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.view == nil {
		return nil, nil, nil
	}
	v := *g.view
	return &v, g.room, g.game
}

// Active tells if the player is in a room, or on the way.
func (g *Guest) Active() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.view != nil && g.view.Status != LinkFailed
}

var hostRule = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

// cleanAddress accepts an IP address or a name, with or without the port.
func cleanAddress(s string) (string, error) {
	s = strings.TrimSpace(s)
	host, port, err := net.SplitHostPort(s)
	if err != nil {
		host, port = strings.Trim(s, "[]"), DefaultPort
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return "", ErrAddress
	}
	if net.ParseIP(host) == nil && !hostRule.MatchString(host) {
		return "", ErrAddress
	}
	return net.JoinHostPort(host, port), nil
}

// Join looks for a host. The view tells how it goes.
func (g *Guest) Join(address, name, password string, look Look) error {
	address, err := cleanAddress(address)
	switch {
	case err != nil:
		return err
	case !ValidName(name):
		return ErrName
	case !ValidPassword(password):
		return ErrPassword
	case g.Active():
		return ErrNow
	}
	g.start(savedJoin{Address: address, Name: name, Look: look.clean()}, password, LinkChecking)
	return nil
}

func (g *Guest) start(s savedJoin, password, status string) {
	g.mu.Lock()
	if g.cancel != nil {
		g.cancel()
	}
	ctx, cancel := context.WithCancel(g.ctx)
	g.cancel = cancel
	g.run++
	g.saved, g.room, g.game = s, nil, nil
	g.view = &GuestView{Status: status, Address: s.Address, Name: s.Name}
	g.confirm = make(chan struct{}, 1)
	run := g.run
	g.mu.Unlock()
	g.Notify()
	go g.work(ctx, run, s, password)
}

// Confirm says that the code is the one that the host reads aloud.
func (g *Guest) Confirm() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.view == nil || (g.view.Status != LinkConfirm && g.view.Status != LinkChanged) {
		return ErrNow
	}
	select {
	case g.confirm <- struct{}{}:
	default:
	}
	return nil
}

// Leave goes out of the room, or gives up joining.
func (g *Guest) Leave() error {
	g.mu.Lock()
	if g.view == nil {
		g.mu.Unlock()
		return ErrNow
	}
	conn, cancel := g.conn, g.cancel
	g.run++ // whatever the old attempt still says does not count
	g.view, g.room, g.game, g.conn = nil, nil, nil, nil
	err := g.Store.DeleteValue(g.ctx, "join")
	g.mu.Unlock()
	if conn != nil {
		_ = write(g.ctx, conn, request{Do: "leave"})
	}
	time.AfterFunc(500*time.Millisecond, cancel) // let the goodbye out
	g.Notify()
	return err
}

// set changes the view, unless the attempt is no longer the current one.
func (g *Guest) set(run int, change func(*GuestView)) bool {
	g.mu.Lock()
	ok := g.run == run && g.view != nil
	if ok {
		change(g.view)
	}
	g.mu.Unlock()
	if ok {
		g.Notify()
	}
	return ok
}

func (g *Guest) fail(run int, why string, more func(*GuestView)) {
	g.set(run, func(v *GuestView) {
		*v = GuestView{Status: LinkFailed, Error: why, Address: v.Address, Name: v.Name}
		if more != nil {
			more(v)
		}
		g.room, g.game, g.conn = nil, nil, nil
		_ = g.Store.DeleteValue(g.ctx, "join")
	})
}

// client talks to one host. It accepts any certificate the first time, and
// then only the one with the right fingerprint.
func client(pin string, seen *string) *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy: nil, DisableKeepAlives: true, TLSHandshakeTimeout: 5 * time.Second,
			DialContext: (&net.Dialer{Timeout: 4 * time.Second}).DialContext,
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS13,
				// The certificate is self-signed: VerifyConnection checks it by its fingerprint.
				InsecureSkipVerify: true,
				VerifyConnection: func(cs tls.ConnectionState) error {
					print := fingerprint(cs.PeerCertificates[0].Raw)
					if seen != nil {
						*seen = print
					}
					if pin != "" && pin != print {
						return errCertificate
					}
					return nil
				},
			},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

var errCertificate = errors.New("the certificate has changed")

// greet asks who is there.
func greet(ctx context.Context, address, pin string) (greeting, string, error) {
	var out greeting
	var print string
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+address+"/coop/v1/hello", nil)
	if err != nil {
		return out, "", err
	}
	res, err := client(pin, &print).Do(req)
	if err != nil {
		return out, print, err
	}
	defer res.Body.Close()
	if json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&out) != nil || out.Game != "kubesouls" {
		return out, print, reason(failNotGame)
	}
	return out, print, nil
}

// explain turns an error of the network into something a player can act on.
func explain(err error) string {
	var why reason
	var op *net.OpError
	switch {
	case errors.As(err, &why):
		return string(why)
	case errors.Is(err, syscall.ECONNREFUSED):
		return failRefused
	case errors.As(err, &op) && op.Op == "dial", errors.Is(err, context.DeadlineExceeded):
		return failUnreachable
	case strings.Contains(err.Error(), "EOF"), errors.Is(err, syscall.ECONNRESET):
		return failRefused // the port-forward is up, but the server behind it is not
	}
	return failNotGame
}

// older says if version a comes before version b.
func older(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(x), len(y)) {
		m, err1 := strconv.Atoi(x[i])
		n, err2 := strconv.Atoi(y[i])
		if err1 != nil || err2 != nil {
			return x[i] < y[i]
		}
		if m != n {
			return m < n
		}
	}
	return len(x) < len(y)
}

func (g *Guest) work(ctx context.Context, run int, s savedJoin, password string) {
	if s.Session == "" {
		hello, print, err := greet(ctx, s.Address, "")
		if err != nil {
			slog.Info("cannot reach the host", "error", err)
			g.fail(run, explain(err), nil)
			return
		}
		if hello.Version != g.Version {
			g.failVersion(run, hello.Version)
			return
		}
		if !hello.Open {
			g.fail(run, reasonClosed, nil)
			return
		}
		if !g.trust(ctx, run, s.Address, print) {
			return
		}
		s.Fingerprint = print
	}
	delay := time.Second
	for {
		why, joined, retry, err := g.session(ctx, run, &s, password)
		if ctx.Err() != nil {
			return
		}
		switch {
		case why == reasonVersion:
			hello, _, _ := greet(ctx, s.Address, s.Fingerprint)
			g.failVersion(run, hello.Version)
			return
		case why != "":
			g.fail(run, why, func(v *GuestView) { v.Retry = retry })
			return
		case errors.Is(err, errCertificate):
			// Somebody else answers at the address of the host.
			g.fail(run, "certificate", nil)
			return
		case s.Session == "":
			g.fail(run, explain(err), nil)
			return
		}
		if joined {
			delay = time.Second
		}
		slog.Info("the connection to the host is down", "error", err)
		g.set(run, func(v *GuestView) { v.Status = LinkLost; g.conn = nil })
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, 5*time.Second)
	}
}

func (g *Guest) failVersion(run int, host string) {
	g.fail(run, reasonVersion, func(v *GuestView) {
		v.HostVersion, v.MyVersion, v.Update = host, g.Version, SideHost
		if older(g.Version, host) {
			v.Update = SideGuest
		}
	})
}

// trust compares the certificate with the one of the last time. Without one,
// or with another one, the player has to compare the code. The password does
// not leave before that.
func (g *Guest) trust(ctx context.Context, run int, address, print string) bool {
	old, err := g.Store.PinOf(ctx, address)
	if err != nil {
		slog.Error("cannot read the known hosts", "error", err)
	}
	if old != nil && old.Fingerprint == print {
		return true
	}
	if known, _ := g.Store.PinWith(ctx, print); known != nil && old == nil {
		return true // a known host with a new address
	}
	code := ShortCode(print)
	if !g.set(run, func(v *GuestView) {
		v.Status, v.Code = LinkConfirm, code
		if old != nil {
			v.Status, v.OldHost = LinkChanged, old.Host
		}
	}) {
		return false
	}
	select {
	case <-ctx.Done():
		return false
	case <-g.confirm:
		return g.set(run, func(v *GuestView) { v.Status, v.Code, v.OldHost = LinkChecking, "", "" })
	}
}

// session is one connection, from the entry to the end. why is set when the
// host turned the guest away, and there is no point in trying again.
func (g *Guest) session(ctx context.Context, run int, s *savedJoin, password string) (why string, joined bool, retry int, err error) {
	dialCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	conn, _, err := websocket.Dial(dialCtx, "wss://"+s.Address+"/coop/v1/link", &websocket.DialOptions{HTTPClient: client(s.Fingerprint, nil)})
	cancel()
	if err != nil {
		return "", false, 0, err
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4 << 20)
	g.mu.Lock()
	look := g.saved.Look // it may have changed in the meantime
	g.mu.Unlock()
	e := entry{Version: g.Version, Name: s.Name, Session: s.Session, Look: look}
	if s.Session == "" {
		e.Password = password
	}
	if err := write(ctx, conn, e); err != nil {
		return "", false, 0, err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	defer g.hangUp(run)
	for {
		var u update
		if err := read(ctx, conn, &u); err != nil {
			return "", joined, 0, err
		}
		switch {
		case u.Refused == reasonReplaced:
			return reasonSession, joined, 0, nil
		case u.Refused != "":
			return u.Refused, joined, u.Retry, nil
		case u.Waiting:
			code := ShortCode(s.Fingerprint) // for whoever asks aloud
			g.set(run, func(v *GuestView) { v.Status, v.Code = LinkWaiting, code })
		case u.Session != "":
			joined = true
			go func() { // not before: the host reads nothing while it decides
				defer stop()
				term.KeepAlive(ctx, conn, beat)
			}()
			s.Session, s.Look = u.Session, look
			ok := g.set(run, func(v *GuestView) {
				v.Status, v.Code, v.OldHost = LinkJoined, "", ""
				g.conn, g.saved = conn, *s
				if err := g.Store.SetValue(g.ctx, "join", s); err != nil {
					slog.Error("cannot save the co-op connection", "error", err)
				}
			})
			if !ok {
				return "", joined, 0, context.Canceled
			}
		case u.Reply > 0:
			g.mu.Lock()
			c := g.replies[u.Reply]
			delete(g.replies, u.Reply)
			g.mu.Unlock()
			if c != nil {
				c <- u
			}
		case u.Room != nil:
			g.mu.Lock()
			current := g.run == run && g.view != nil
			first := current && g.room == nil
			if current {
				g.room, g.game = u.Room, u.Game
				g.view.Skew = u.Now - time.Now().UnixMilli()
			}
			g.mu.Unlock()
			if !current {
				return "", joined, 0, context.Canceled
			}
			if first {
				if err := g.Store.SavePin(g.ctx, store.Pin{Address: s.Address, Fingerprint: s.Fingerprint, Host: u.Room.Host.Name}); err != nil {
					slog.Error("cannot save the certificate of the host", "error", err)
				}
			}
			if len(u.Game) > 0 {
				g.OnGame(u.Game)
			}
			g.Notify()
		}
	}
}

// hangUp frees who is waiting for an answer.
func (g *Guest) hangUp(run int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.run == run {
		g.conn = nil
	}
	for id, c := range g.replies {
		close(c)
		delete(g.replies, id)
	}
}

// Do sends a command to the host and waits for the outcome.
func (g *Guest) Do(ctx context.Context, do, arg string) (json.RawMessage, error) {
	g.mu.Lock()
	conn := g.conn
	if conn == nil {
		g.mu.Unlock()
		return nil, ErrLink
	}
	g.next++
	id, c := g.next, make(chan update, 1)
	g.replies[id] = c
	if do == "look" {
		_ = json.Unmarshal([]byte(arg), &g.saved.Look)
	}
	g.mu.Unlock()
	if err := write(ctx, conn, request{ID: id, Do: do, Arg: arg}); err != nil {
		return nil, ErrLink
	}
	select {
	case u, ok := <-c:
		if !ok {
			return nil, ErrLink
		}
		if u.Error != "" {
			return nil, Error(u.Error)
		}
		return u.Data, nil
	case <-time.After(10 * time.Second):
		return nil, ErrLink
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Terminal connects the browser to the shell on the cluster of the host.
func (g *Guest) Terminal(ctx context.Context, browser *websocket.Conn, aliases bool) {
	g.mu.Lock()
	s, up := g.saved, g.conn != nil
	g.mu.Unlock()
	if !up {
		browser.Close(term.CloseFailed, "no connection")
		return
	}
	url := fmt.Sprintf("wss://%s/coop/v1/terminal", s.Address)
	if aliases {
		url += "?alias=1"
	}
	dialCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(dialCtx, url, &websocket.DialOptions{
		HTTPClient: client(s.Fingerprint, nil), HTTPHeader: http.Header{"Authorization": {"Bearer " + s.Session}},
	})
	if err != nil {
		slog.Warn("cannot open the terminal of the guest", "error", err)
		browser.Close(term.CloseFailed, "terminal unavailable")
		return
	}
	defer conn.CloseNow()
	term.Relay(ctx, browser, conn)
}
