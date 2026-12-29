// Package coop lets two players repair the same arena. One of them hosts: the
// room, the arena and both shells live on that cluster. The server of the
// guest connects to the server of the host and relays state, commands and
// terminal, so the browser of each player only talks to its own localhost.
package coop

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"kubesouls/internal/cluster"
	"kubesouls/internal/engine"
	"kubesouls/internal/mission"
	"kubesouls/internal/store"
	"kubesouls/internal/term"
)

// Error is a refusal that the page explains to the player.
type Error string

func (e Error) Error() string { return string(e) }

const (
	ErrNow      = Error("now")      // not at this moment
	ErrName     = Error("name")     // not a valid username
	ErrPassword = Error("password") // too short or too long
	ErrAddress  = Error("address")  // not an address
	ErrRole     = Error("role")     // only the other side may do it
	ErrFast     = Error("fast")     // too many messages
	ErrLink     = Error("link")     // the friend's server does not answer
)

// The two sides of a room.
const (
	SideHost  = "host"
	SideGuest = "guest"
)

const (
	// patience is how long the error budget waits for a guest who has gone,
	// before the host is asked what to do.
	patience = 60 * time.Second
	sayPause = 700 * time.Millisecond
	maxSaid  = 6
)

// Look is what a player wears. It changes nothing in the game.
type Look struct {
	Hero string `json:"hero"`
	Pet  string `json:"pet"`
	Bit  bool   `json:"bit"`
}

var lookRule = regexp.MustCompile(`^[a-z-]{0,32}$`)

func (l Look) clean() Look {
	if !lookRule.MatchString(l.Hero) || !lookRule.MatchString(l.Pet) {
		return Look{Bit: l.Bit}
	}
	return l
}

type Player struct {
	Name   string `json:"name"`
	Look   Look   `json:"look"`
	Role   string `json:"role"` // dev, platform or "" before the choice
	Ready  bool   `json:"ready"`
	Online bool   `json:"online"`
}

// Say is a quick message.
type Say struct {
	ID   int    `json:"id"`
	From string `json:"from"` // a side
	Kind string `json:"kind"`
	Pod  string `json:"pod,omitempty"`
	At   int64  `json:"at"` // unix milliseconds
}

// Room is what both players see.
type Room struct {
	Host     Player  `json:"host"`
	Guest    *Player `json:"guest,omitempty"`
	Incident string  `json:"incident"`
	Playing  bool    `json:"playing"`
	Alone    bool    `json:"alone"`            // the host plays both roles
	LostAt   int64   `json:"lostAt,omitempty"` // unix milliseconds, when the guest went missing
	Asking   bool    `json:"asking"`           // the host has to decide what to do without the guest
	Said     []Say   `json:"said"`
}

// player returns the player of a side.
func (r *Room) player(side string) *Player {
	if side == SideHost {
		return &r.Host
	}
	return r.Guest
}

// RoleOf is the role of a side now. Alone, the host has no limits.
func (r *Room) RoleOf(side string) string {
	if p := r.player(side); p != nil && !r.Alone {
		return p.Role
	}
	return ""
}

func (r *Room) copy() *Room {
	out := *r
	if r.Guest != nil {
		g := *r.Guest
		out.Guest = &g
	}
	out.Said = append([]Say{}, r.Said...)
	return &out
}

// Engine is the part of the game that a room drives.
type Engine interface {
	StartCoop(id string) error
	Stop() error
	Restart() error
	TaskHint(task, role string) error
	Hold(bool)
	Touch()
	State() (engine.State, cluster.Preflight)
}

// Toolbox switches on the shell of the guest.
type Toolbox interface {
	OpenGuest(context.Context) error
	CloseGuest(context.Context) error
}

// Host is the side of the co-op mode that serves a room.
type Host struct {
	Version   string
	Store     *store.Store
	Engine    Engine
	Toolbox   Toolbox
	Shell     term.Shell
	GuestPod  string
	Known     func(id string) bool               // tells if an incident exists
	Game      func(context.Context) (any, error) // what the guest sees of the arena
	Diff      func(context.Context) (any, error) // for a guest with the Diff Lens
	Subscribe func() (<-chan struct{}, func())   // wakes up at every change
	Notify    func()

	cert     tls.Certificate
	code     string
	throttle *throttle
	shells   chan struct{}
	scaling  sync.Mutex // held while the shell of the guest starts or stops

	mu      sync.Mutex
	ctx     context.Context
	room    *Room
	session string // hash of the secret that lets the guest come back
	link    *link
	knock   *knock
	said    int
	lastSay map[string]time.Time
	lan     string
	forward time.Time // when "make host" was last heard
}

// link is the connection of the guest.
type link struct {
	ctx     context.Context
	cancel  context.CancelFunc
	goodbye chan string // why the host ends it
}

// dismiss tells the guest why, then the connection ends.
func (l *link) dismiss(why string) {
	select {
	case l.goodbye <- why:
	default: // it is already ending
	}
}

// knock is a stranger at the door.
type knock struct {
	name   string
	answer chan bool
}

type savedRoom struct {
	Room    *Room
	Session string
}

// Init loads the certificate, and the room that was open when the server
// stopped. Call it before Run and Handler.
func (h *Host) Init(ctx context.Context) error {
	h.throttle = newThrottle()
	h.shells = make(chan struct{}, 2)
	h.lastSay = map[string]time.Time{}
	h.ctx = ctx
	var err error
	if h.cert, err = loadIdentity(ctx, h.Store); err != nil {
		return err
	}
	h.code = ShortCode(fingerprint(h.cert.Certificate[0]))
	var old savedRoom
	if _, err := h.Store.Value(ctx, "room", &old); err != nil {
		return err
	}
	if old.Room != nil {
		h.room, h.session = old.Room, old.Session
		h.room.Said = nil
		h.lost()
	}
	return nil
}

// Run keeps room and game in step until ctx ends.
func (h *Host) Run(ctx context.Context) {
	h.toolbox(ctx)
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			h.tick()
		}
	}
}

// toolbox starts or stops the shell of the guest, as the room asks. One call at
// a time, and each looks at the room as it is now: a room that closes and opens
// again keeps its shell. Another writer, such as the StatefulSet controller, may
// get in between, so it tries more than once.
func (h *Host) toolbox(ctx context.Context) {
	h.scaling.Lock()
	defer h.scaling.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for wait := 100 * time.Millisecond; ; wait *= 2 {
		h.mu.Lock()
		open := h.room != nil
		h.mu.Unlock()
		do := h.Toolbox.CloseGuest
		if open {
			do = h.Toolbox.OpenGuest
		}
		err := do(ctx)
		if err == nil {
			return
		}
		select {
		case <-ctx.Done():
			slog.Error("cannot scale the toolbox of the guest", "open", open, "error", err)
			return
		case <-time.After(wait):
		}
	}
}

// tick notices what happens without a command: a game that ended, a guest who
// does not come back, a game whose room was closed while it was starting.
func (h *Host) tick() {
	st, _ := h.Engine.State()
	h.mu.Lock()
	r := h.room
	if r == nil {
		h.mu.Unlock()
		if st.Coop != nil && st.Phase != engine.PhaseStarting && st.Phase != engine.PhaseStopping {
			_ = h.Engine.Stop() // ErrBusy means that it is already on its way
		}
		return
	}
	changed := false
	if r.Playing && st.Phase == engine.PhaseIdle {
		h.toLobby()
		changed = true
	}
	if r.Playing && !r.Alone && !r.Asking && r.LostAt > 0 && time.Since(time.UnixMilli(r.LostAt)) > patience {
		r.Asking = true
		changed = true
	}
	if changed {
		h.save()
	}
	h.mu.Unlock()
	if changed {
		h.Notify()
	}
}

// toLobby ends the game but not the room. It needs h.mu.
func (h *Host) toLobby() {
	r := h.room
	r.Playing, r.Alone, r.Asking = false, false, false
	r.Host.Ready = false
	if r.Guest != nil {
		r.Guest.Ready = false
	}
}

// lost records that the guest is not connected. It needs h.mu.
func (h *Host) lost() {
	r := h.room
	if r == nil || r.Guest == nil {
		return
	}
	r.Guest.Online, r.Guest.Ready, r.Host.Ready = false, false, false
	r.LostAt = time.Now().UnixMilli()
	if r.Playing && !r.Alone {
		h.Engine.Hold(true)
	}
}

// save needs h.mu.
func (h *Host) save() {
	var err error
	if h.room == nil {
		err = h.Store.DeleteValue(h.ctx, "room")
	} else {
		err = h.Store.SetValue(h.ctx, "room", savedRoom{h.room, h.session})
	}
	if err != nil {
		slog.Error("cannot save the co-op room", "error", err)
	}
}

// HostView is what the page of the host shows besides the room.
type HostView struct {
	Code    string             `json:"code"`
	Lan     string             `json:"lan,omitempty"` // the address for the friend, from "make host"
	Forward bool               `json:"forward"`       // the port is open to the network
	Knock   string             `json:"knock,omitempty"`
	Players []store.CoopPlayer `json:"players"`
}

// View returns a nil room when none is open.
func (h *Host) View(ctx context.Context) (HostView, *Room, error) {
	players, err := h.Store.CoopPlayers(ctx)
	h.mu.Lock()
	defer h.mu.Unlock()
	v := HostView{Code: h.code, Players: players, Forward: time.Since(h.forward) < 12*time.Second}
	if v.Forward {
		v.Lan = h.lan
	}
	if h.knock != nil {
		v.Knock = h.knock.name
	}
	if h.room == nil {
		return v, nil, err
	}
	return v, h.room.copy(), err
}

// Forwarded hears from "make host" that the port is open to the network.
func (h *Host) Forwarded(lan string) {
	h.mu.Lock()
	news := h.lan != lan || time.Since(h.forward) > 12*time.Second
	h.lan, h.forward = lan, time.Now()
	h.mu.Unlock()
	if news {
		h.Notify()
	}
}

// Active tells if a room is open.
func (h *Host) Active() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.room != nil
}

// Open opens a room.
func (h *Host) Open(name string, look Look, incident string) error {
	if !ValidName(name) {
		return ErrName
	}
	st, _ := h.Engine.State()
	h.mu.Lock()
	if h.room != nil || st.Phase != engine.PhaseIdle {
		h.mu.Unlock()
		return ErrNow
	}
	h.room = &Room{Host: Player{Name: name, Look: look.clean(), Online: true}, Incident: incident, Said: []Say{}}
	h.session = ""
	h.save()
	h.mu.Unlock()
	h.Engine.Touch()
	go func() { h.toolbox(h.ctx); h.Notify() }()
	h.Notify()
	return nil
}

// Close ends the room, and the game in it.
func (h *Host) Close() error {
	h.mu.Lock()
	if h.room == nil {
		h.mu.Unlock()
		return ErrNow
	}
	h.room, h.session = nil, ""
	h.save()
	if h.link != nil {
		h.link.dismiss(reasonEnded)
	}
	if h.knock != nil {
		h.knock.answer <- false
		h.knock = nil
	}
	h.mu.Unlock()
	h.tick() // stops the game
	go func() { h.toolbox(h.ctx); h.Notify() }()
	h.Notify()
	return nil
}

// Answer lets the stranger in, or not.
func (h *Host) Answer(yes bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.knock == nil {
		return ErrNow
	}
	h.knock.answer <- yes
	h.knock = nil
	return nil
}

// Remove deletes the account of a player, who leaves the room at once.
func (h *Host) Remove(ctx context.Context, name string) error {
	if err := h.Store.RemoveCoopPlayer(ctx, name); err != nil {
		return err
	}
	h.mu.Lock()
	if r := h.room; r != nil && r.Guest != nil && strings.EqualFold(r.Guest.Name, name) {
		h.session = "" // the secret of the old connection is worth nothing now
		h.dismiss(reasonRemoved)
	}
	h.mu.Unlock()
	h.Notify()
	return nil
}

// dismiss takes the guest out of the room. A game in progress asks the host
// how to go on. It needs h.mu.
func (h *Host) dismiss(why string) {
	r := h.room
	if h.link != nil {
		h.link.dismiss(why)
		h.link = nil
	}
	h.lost()
	if r.Playing && !r.Alone {
		r.Asking = true
	}
	if !r.Playing {
		r.Guest, r.LostAt = nil, 0
	}
	h.save()
}

var podRule = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)

// Do carries out a command of a player.
func (h *Host) Do(ctx context.Context, side, do, arg string) (any, error) {
	h.Engine.Touch()
	switch do {
	case "diff":
		return h.Diff(ctx)
	case "restart", "stop":
		if side != SideHost {
			return nil, ErrRole
		}
		if !h.playing() {
			return nil, ErrNow
		}
		if do == "stop" {
			return nil, h.Engine.Stop()
		}
		return nil, h.Engine.Restart()
	case "hint":
		h.mu.Lock()
		if h.room == nil || !h.room.Playing {
			h.mu.Unlock()
			return nil, ErrNow
		}
		role := h.room.RoleOf(side)
		h.mu.Unlock()
		return nil, h.Engine.TaskHint(arg, role)
	}
	h.mu.Lock()
	err := h.change(side, do, arg)
	if err == nil {
		h.save()
	}
	h.mu.Unlock()
	if err == nil {
		h.Notify()
	}
	return nil, err
}

func (h *Host) playing() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.room != nil && h.room.Playing
}

// change needs h.mu.
func (h *Host) change(side, do, arg string) error {
	r := h.room
	if r == nil {
		return ErrNow
	}
	me := r.player(side)
	if me == nil {
		return ErrNow
	}
	other := r.Guest
	if side == SideGuest {
		other = &r.Host
	}
	hostOnly := do == "incident" || do == "wait" || do == "alone"
	if hostOnly && side != SideHost {
		return ErrRole
	}
	unready := func() {
		r.Host.Ready = false
		if r.Guest != nil {
			r.Guest.Ready = false
		}
	}
	switch do {
	case "look":
		var l Look
		if json.Unmarshal([]byte(arg), &l) != nil {
			return ErrNow
		}
		me.Look = l.clean()
	case "role":
		if r.Playing || (arg != mission.RoleDev && arg != mission.RolePlatform) {
			return ErrNow
		}
		if me.Role == arg {
			return nil
		}
		if other != nil && other.Role == arg {
			other.Role = me.Role // the two swap
		}
		me.Role = arg
		unready()
	case "incident":
		if r.Playing || !h.Known(arg) {
			return ErrNow
		}
		if r.Incident != arg {
			r.Incident = arg
			unready()
		}
	case "ready":
		if r.Playing || other == nil || !other.Online || me.Role == "" || other.Role == "" || me.Role == other.Role {
			return ErrNow
		}
		me.Ready = arg == "yes"
		if !me.Ready || !other.Ready {
			return nil
		}
		if err := h.Engine.StartCoop(r.Incident); err != nil {
			me.Ready = false
			return ErrNow
		}
		unready()
		r.Playing, r.Alone, r.Asking, r.LostAt, r.Said = true, false, false, 0, nil
	case "say":
		return h.say(side, arg)
	case "wait", "alone":
		if !r.Playing || r.Alone || r.LostAt == 0 {
			return ErrNow
		}
		r.Asking = false
		r.LostAt = time.Now().UnixMilli()
		if do == "alone" {
			r.Alone = true
			h.Engine.Hold(false)
		}
	default:
		return ErrNow
	}
	return nil
}

// say needs h.mu.
func (h *Host) say(side, arg string) error {
	kind, pod, _ := strings.Cut(arg, ":")
	switch {
	case kind == "look" && podRule.MatchString(pod):
	case (kind == "turn" || kind == "done") && pod == "":
	default:
		return ErrNow
	}
	now := time.Now()
	if now.Sub(h.lastSay[side]) < sayPause {
		return ErrFast
	}
	h.lastSay[side] = now
	h.said++
	r := h.room
	r.Said = append(r.Said, Say{ID: h.said, From: side, Kind: kind, Pod: pod, At: now.UnixMilli()})
	r.Said = r.Said[max(0, len(r.Said)-maxSaid):]
	return nil
}

// Env is what the shell of a side needs: the kubeconfig of the role.
func (h *Host) Env(side string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.room == nil || !h.room.Playing || h.room.player(side) == nil {
		return nil
	}
	role := h.room.RoleOf(side)
	if role == "" {
		return nil
	}
	return []string{"KUBECONFIG=/etc/kubesouls/kube/" + role, "KUBESOULS_ROLE=" + role, "KUBESOULS_NAME=" + h.room.player(side).Name}
}

func newSession() (secret, hash string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // it never fails
	secret = hex.EncodeToString(b)
	return secret, sessionHash(secret)
}

func sessionHash(secret string) string {
	sum := sha256.Sum256([]byte("kubesouls co-op session " + secret))
	return hex.EncodeToString(sum[:])
}
