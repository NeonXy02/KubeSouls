package coop

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kubesouls/internal/cluster"
	"kubesouls/internal/engine"
	"kubesouls/internal/mission"
	"kubesouls/internal/store"
)

const incident = "coop-test"

// fakeEngine plays an incident as soon as someone starts it.
type fakeEngine struct {
	mu    sync.Mutex
	phase string
	held  bool
	hints []string
}

func (f *fakeEngine) set(phase string) { f.mu.Lock(); f.phase = phase; f.mu.Unlock() }
func (f *fakeEngine) isHeld() bool     { f.mu.Lock(); defer f.mu.Unlock(); return f.held }
func (f *fakeEngine) StartCoop(string) error {
	f.set(engine.PhaseActive)
	return nil
}
func (f *fakeEngine) Stop() error    { f.set(engine.PhaseIdle); return nil }
func (f *fakeEngine) Restart() error { return nil }
func (f *fakeEngine) Touch()         {}
func (f *fakeEngine) Hold(on bool)   { f.mu.Lock(); f.held = on; f.mu.Unlock() }
func (f *fakeEngine) TaskHint(task, role string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hints = append(f.hints, role+":"+task)
	return nil
}
func (f *fakeEngine) State() (engine.State, cluster.Preflight) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := engine.State{Phase: f.phase}
	if f.phase == engine.PhaseActive {
		s.Coop = &engine.CoopState{}
	}
	return s, cluster.Preflight{}
}

type fakeToolbox struct{}

func (fakeToolbox) OpenGuest(context.Context) error  { return nil }
func (fakeToolbox) CloseGuest(context.Context) error { return nil }

type hub struct {
	mu sync.Mutex
	c  map[chan struct{}]bool
}

func (h *hub) notify() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.c {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

func (h *hub) join() (<-chan struct{}, func()) {
	c := make(chan struct{}, 1)
	h.mu.Lock()
	h.c[c] = true
	h.mu.Unlock()
	return c, func() { h.mu.Lock(); delete(h.c, c); h.mu.Unlock() }
}

func db(t *testing.T, path string) *store.Store {
	t.Helper()
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func newHost(t *testing.T, version string, s *store.Store, e *fakeEngine) *Host {
	t.Helper()
	b := &hub{c: map[chan struct{}]bool{}}
	h := &Host{Version: version, Store: s, Engine: e, Toolbox: fakeToolbox{}, GuestPod: "g",
		Known: func(id string) bool { return strings.HasPrefix(id, mission.CoopPrefix) },
		Game:  func(context.Context) (any, error) { return map[string]int{"n": 1}, nil }, Diff: func(context.Context) (any, error) { return []string{"d"}, nil },
		Subscribe: b.join, Notify: b.notify}
	if err := h.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
	go h.Run(t.Context())
	return h
}

func serve(t *testing.T, h *Host) (*httptest.Server, string) {
	t.Helper()
	s := httptest.NewUnstartedServer(h.Handler())
	s.TLS = h.TLS()
	s.TLS.NextProtos = []string{"http/1.1"}
	s.StartTLS()
	t.Cleanup(func() { s.CloseClientConnections(); s.Close() })
	return s, strings.TrimPrefix(s.URL, "https://")
}

func newGuest(t *testing.T, version string, s *store.Store) *Guest {
	t.Helper()
	g := &Guest{Version: version, Store: s, Notify: func() {}, OnGame: func(json.RawMessage) {}}
	g.Run(t.Context())
	return g
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("never happened: %s", what)
}

func status(g *Guest) string {
	v, _, _ := g.View()
	if v == nil {
		return ""
	}
	if v.Status == LinkFailed {
		return v.Error
	}
	return v.Status
}

func is(g *Guest, want string) func() bool { return func() bool { return status(g) == want } }

func room(h *Host) *Room { _, r, _ := h.View(context.Background()); return r }

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

const secret = "a long password"

// friends opens a room and lets a first guest in, as two people would.
func friends(t *testing.T) (h *Host, e *fakeEngine, g *Guest, s *httptest.Server, address string) {
	t.Helper()
	e = &fakeEngine{phase: engine.PhaseIdle}
	h = newHost(t, "1.0.0", db(t, filepath.Join(t.TempDir(), "h.db")), e)
	s, address = serve(t, h)
	ok(t, h.Open("Ada", Look{}, incident))
	g = newGuest(t, "1.0.0", db(t, filepath.Join(t.TempDir(), "g.db")))
	ok(t, g.Join(address, "Linus", secret, Look{Hero: "hero-x"}))
	until(t, "the code to compare", is(g, LinkConfirm))
	v, _, _ := g.View()
	hv, _, _ := h.View(t.Context())
	if v.Code == "" || v.Code != hv.Code {
		t.Fatalf("the guest sees the code %q, the host %q", v.Code, hv.Code)
	}
	if hv.Knock != "" {
		t.Fatal("the guest knocked before the code was confirmed")
	}
	ok(t, g.Confirm())
	until(t, "the guest at the door", is(g, LinkWaiting))
	if hv, _, _ := h.View(t.Context()); hv.Knock != "Linus" {
		t.Fatalf("knock %q", hv.Knock)
	}
	ok(t, h.Answer(true))
	until(t, "the guest in the room", func() bool { _, r, _ := g.View(); return status(g) == LinkJoined && r != nil })
	return h, e, g, s, address
}

func TestTwoFriendsPlay(t *testing.T) {
	h, e, g, _, _ := friends(t)
	ctx := t.Context()
	host := func(do, arg string) error { _, err := h.Do(ctx, SideHost, do, arg); return err }
	guest := func(do, arg string) error { _, err := g.Do(ctx, do, arg); return err }

	if err := host("ready", "yes"); !errors.Is(err, ErrNow) {
		t.Errorf("ready without a role: %v", err)
	}
	ok(t, host("role", mission.RoleDev))
	ok(t, guest("role", mission.RolePlatform))
	ok(t, guest("role", mission.RoleDev)) // they swap
	if r := room(h); r.Host.Role != mission.RolePlatform || r.Guest.Role != mission.RoleDev {
		t.Errorf("roles %s and %s", r.Host.Role, r.Guest.Role)
	}
	for _, do := range []string{"incident", "stop", "restart", "wait", "alone"} {
		if err := guest(do, incident); err == nil || err.Error() != string(ErrRole) {
			t.Errorf("a guest may %s: %v", do, err)
		}
	}
	ok(t, guest("ready", "yes"))
	if room(h).Playing {
		t.Error("the game started with one player ready")
	}
	ok(t, host("ready", "yes"))
	until(t, "the game on the page of the guest", func() bool { _, r, game := g.View(); return r.Playing && len(game) > 0 })
	ok(t, guest("hint", "task"))
	if e.hints[0] != "dev:task" {
		t.Errorf("hints %v", e.hints)
	}
	ok(t, guest("say", "look:pod-1"))
	if err := guest("say", "look:<script>"); err == nil {
		t.Error("a bad pod name was accepted")
	}
	if d, err := g.Do(ctx, "diff", ""); err != nil || string(d) != `["d"]` {
		t.Errorf("diff %s, %v", d, err)
	}
	if env := strings.Join(h.Env(SideGuest), " "); !strings.Contains(env, "kube/dev") || !strings.Contains(env, "Linus") {
		t.Errorf("shell of the guest: %s", env)
	}
	ok(t, host("stop", ""))
	until(t, "the lobby", func() bool { r := room(h); return !r.Playing && r.Guest != nil })

	ok(t, h.Close())
	until(t, "the end of the room", is(g, reasonEnded))
}

func TestWhoGetsIn(t *testing.T) {
	h, _, g, _, address := friends(t)
	ok(t, g.Leave())
	until(t, "the empty room", func() bool { return room(h).Guest == nil })

	// Known host, known player: no code and no question. Upper case does not matter.
	ok(t, g.Join(address, "linus", secret, Look{}))
	until(t, "the guest back", is(g, LinkJoined))
	stranger := func(version, name, password string) *Guest {
		x := newGuest(t, version, db(t, filepath.Join(t.TempDir(), "x.db")))
		ok(t, x.Join(address, name, password, Look{}))
		until(t, "an answer", func() bool { return status(x) != LinkChecking })
		_ = x.Confirm()
		return x
	}
	until(t, "a full room", is(stranger("1.0.0", "Third", secret), reasonBusy))
	until(t, "the name of the host refused", is(stranger("1.0.0", "ada", secret), reasonBusy))
	ok(t, g.Leave())
	until(t, "the empty room", func() bool { return room(h).Guest == nil })

	old := stranger("0.9.0", "Old", secret)
	if v, _, _ := old.View(); v.Error != reasonVersion || v.Update != SideGuest || v.HostVersion != "1.0.0" {
		t.Errorf("older guest: %+v", v)
	}
	if v, _, _ := stranger("1.10.0", "New", secret).View(); v.Error != reasonVersion || v.Update != SideHost {
		t.Errorf("newer guest: %+v", v)
	}

	no := stranger("1.0.0", "Nosy", secret)
	until(t, "the stranger at the door", is(no, LinkWaiting))
	ok(t, h.Answer(false))
	until(t, "the refusal", is(no, reasonRefused))

	// Wrong passwords, until the host makes the thief wait.
	for range freeTries {
		until(t, "wrong password", is(stranger("1.0.0", "Linus", "not the password"), reasonPassword))
	}
	slow := stranger("1.0.0", "Linus", secret) // even the right one has to wait now
	until(t, "the wait", is(slow, reasonThrottle))
	if v, _, _ := slow.View(); v.Retry < 5 {
		t.Errorf("retry after %d seconds", v.Retry)
	}

	ok(t, h.Remove(t.Context(), "Linus"))
	if v, _, _ := h.View(t.Context()); len(v.Players) != 0 {
		t.Errorf("players %v", v.Players)
	}
	ok(t, h.Close())
	until(t, "the closed door", is(stranger("1.0.0", "Late", secret), reasonClosed))
}

func TestRemovedInTheMiddleOfAGame(t *testing.T) {
	h, e, g, _, address := friends(t)
	play(t, h, g)
	ok(t, h.Remove(t.Context(), "Linus"))
	until(t, "the guest out", is(g, reasonRemoved))
	r := room(h)
	if !r.Asking || !e.isHeld() || r.Guest.Online {
		t.Errorf("room %+v", r)
	}
	if _, err := h.Do(t.Context(), SideHost, "alone", ""); err != nil {
		t.Fatal(err)
	}
	if e.isHeld() || h.Env(SideHost) != nil {
		t.Error("alone, the host still waits, or has one role only")
	}
	if len(greetOpen(t, address)) == 0 {
		t.Error("the port is closed")
	}
}

func greetOpen(t *testing.T, address string) string {
	t.Helper()
	g, _, err := greet(t.Context(), address, "")
	ok(t, err)
	return g.Version
}

func play(t *testing.T, h *Host, g *Guest) {
	t.Helper()
	ctx := t.Context()
	for _, c := range [][3]string{{SideHost, "role", mission.RoleDev}, {SideGuest, "role", mission.RolePlatform}, {SideHost, "ready", "yes"}, {SideGuest, "ready", "yes"}} {
		var err error
		if c[0] == SideHost {
			_, err = h.Do(ctx, SideHost, c[1], c[2])
		} else {
			_, err = g.Do(ctx, c[1], c[2])
		}
		ok(t, err)
	}
	until(t, "the game", func() bool { _, r, _ := g.View(); return r != nil && r.Playing })
}

func TestDroppedConnection(t *testing.T) {
	h, e, g, s, _ := friends(t)
	play(t, h, g)
	s.Config.Handler = http.NotFoundHandler() // so that it cannot come back at once
	s.CloseClientConnections()
	h.mu.Lock()
	h.link.cancel() // httptest does not close hijacked connections
	h.mu.Unlock()
	until(t, "the clock stops", func() bool { return e.isHeld() && room(h).LostAt > 0 })
	until(t, "the guest notices", is(g, LinkLost))
	if r := room(h); !r.Playing || r.Asking {
		t.Errorf("room %+v", r)
	}
	h.mu.Lock()
	h.room.LostAt -= patience.Milliseconds()
	h.mu.Unlock()
	until(t, "the question", func() bool { return room(h).Asking })
	s.Config.Handler = h.Handler()
	until(t, "the guest back in the same game", func() bool { r := room(h); return status(g) == LinkJoined && r.Guest.Online && r.Playing && !r.Asking })
	if e.isHeld() {
		t.Error("the clock did not start again")
	}
}

func TestRestartOfTheHost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.db")
	first := db(t, path)
	e := &fakeEngine{phase: engine.PhaseIdle}
	h := newHost(t, "1", first, e)
	s, address := serve(t, h)
	ok(t, h.Open("Ada", Look{}, incident))
	gdb := db(t, filepath.Join(t.TempDir(), "g.db"))
	g := newGuest(t, "1", gdb)
	ok(t, g.Join(address, "Linus", secret, Look{}))
	until(t, "the code", is(g, LinkConfirm))
	ok(t, g.Confirm())
	until(t, "the door", is(g, LinkWaiting))
	ok(t, h.Answer(true))
	until(t, "the room", is(g, LinkJoined))
	play(t, h, g)

	again := newHost(t, "1", first, e) // the same save, a new process
	s.Config.Handler = again.Handler()
	h.mu.Lock()
	h.link.cancel()
	h.mu.Unlock()
	until(t, "the same room and game", func() bool { r := room(again); return r != nil && r.Playing && r.Guest.Online })
	if again.code != h.code {
		t.Error("the certificate changed with a restart")
	}

	// Another computer answers at the same address, or the host lost the save.
	ok(t, g.Leave())
	other := newHost(t, "1", db(t, filepath.Join(t.TempDir(), "o.db")), &fakeEngine{phase: engine.PhaseIdle})
	ok(t, other.Open("Eve", Look{}, incident))
	s.TLS.Certificates = other.TLS().Certificates
	s.Config.Handler = other.Handler()
	ok(t, g.Join(address, "Linus", secret, Look{}))
	until(t, "the warning", is(g, LinkChanged))
	if v, _, _ := g.View(); v.OldHost != "Ada" || v.Code != other.code {
		t.Errorf("view %+v", v)
	}
	ok(t, g.Leave())
	if status(g) != "" {
		t.Error("still joining after a refusal")
	}
}

func TestWrongAddresses(t *testing.T) {
	g := newGuest(t, "1", db(t, filepath.Join(t.TempDir(), "g.db")))
	for _, bad := range []string{"", "a b", "https://1.2.3.4", "1.2.3.4:99999", "x/y"} {
		if err := g.Join(bad, "Linus", secret, Look{}); !errors.Is(err, ErrAddress) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if err := g.Join("1.2.3.4", "no spaces", secret, Look{}); !errors.Is(err, ErrName) {
		t.Error(err)
	}
	if err := g.Join("1.2.3.4", "Linus", "short", Look{}); !errors.Is(err, ErrPassword) {
		t.Error(err)
	}
	s := httptest.NewTLSServer(http.NotFoundHandler())
	address := strings.TrimPrefix(s.URL, "https://")
	ok(t, g.Join(address, "Linus", secret, Look{}))
	until(t, "something else answers", is(g, failNotGame))
	s.Close()
	ok(t, g.Join(address, "Linus", secret, Look{}))
	until(t, "a closed port", is(g, failRefused))
}

func TestPasswords(t *testing.T) {
	a, err := hashPassword(secret)
	ok(t, err)
	b, err := hashPassword(secret)
	ok(t, err)
	if a == b || strings.Contains(a, secret) || !strings.HasPrefix(a, "$argon2id$") {
		t.Errorf("hashes %s and %s", a, b)
	}
	if !checkPassword(a, secret) || checkPassword(a, secret+" ") || checkPassword("", "") || checkPassword("$argon2id$v=19$x$y$z", secret) {
		t.Error("the check of the password is wrong")
	}
}

func TestThrottle(t *testing.T) {
	now := time.Unix(1000, 0)
	x := newThrottle()
	x.now = func() time.Time { return now }
	for range freeTries - 1 {
		x.fail("Linus")
	}
	if w := x.wait("linus"); w != 0 {
		t.Errorf("wait %s too early", w)
	}
	x.fail("Linus")
	first := x.wait("linus")
	x.fail("Linus")
	if first < 10*time.Second || x.wait("linus") <= first || x.wait("other") != 0 {
		t.Errorf("waits %s, %s and %s", first, x.wait("linus"), x.wait("other"))
	}
	for range 50 {
		x.fail("Linus")
	}
	if w := x.wait("linus"); w > maxWait {
		t.Errorf("wait %s", w)
	}
	if x.wait("other") == 0 {
		t.Error("many names together are not slowed down")
	}
	now = now.Add(maxWait + forget + time.Second)
	if x.wait("linus") != 0 || len(x.tries) != 0 {
		t.Error("nothing is ever forgotten")
	}
}

// shyToolbox refuses the first calls, as Kubernetes does when somebody else has
// just written the same object.
type shyToolbox struct {
	refusals atomic.Int32
	open     atomic.Bool
}

func (s *shyToolbox) set(open bool) error {
	if s.refusals.Add(-1) >= 0 {
		return errors.New("the object has been modified")
	}
	s.open.Store(open)
	return nil
}
func (s *shyToolbox) OpenGuest(context.Context) error  { return s.set(true) }
func (s *shyToolbox) CloseGuest(context.Context) error { return s.set(false) }

func TestShellOfTheGuestAfterAConflict(t *testing.T) {
	h := newHost(t, "1", db(t, t.TempDir()+"/h.db"), &fakeEngine{})
	shy := &shyToolbox{}
	h.scaling.Lock()
	h.Toolbox = shy
	h.scaling.Unlock()
	shy.refusals.Store(2)
	h.mu.Lock()
	h.room = &Room{}
	h.mu.Unlock()
	h.toolbox(t.Context())
	if !shy.open.Load() {
		t.Fatal("the room is open and the guest has no shell")
	}
}
