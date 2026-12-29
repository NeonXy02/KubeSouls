// Package api serves the game over HTTP and WebSocket.
package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"kubesouls/internal/cluster"
	"kubesouls/internal/coop"
	"kubesouls/internal/engine"
	"kubesouls/internal/loot"
	"kubesouls/internal/mission"
	"kubesouls/internal/oncall"
	"kubesouls/internal/shop"
	"kubesouls/internal/store"
	"kubesouls/internal/term"
	"kubesouls/internal/trophy"
)

const (
	cookieName   = "kubesouls_session"
	maxTerminals = 3
)

type Server struct {
	Token          string
	AllowedOrigins []string // extra origins, for an ingress that rewrites the host
	Engine         *engine.Engine
	Store          *store.Store
	World          func() cluster.World
	Signals        func(context.Context) cluster.Signals
	Shell          term.Shell
	Toolbox        string // pod with the shell of the player
	Host           *coop.Host
	Guest          *coop.Guest
	Static         fs.FS
	Hub            *Hub

	terminals     chan struct{}
	terminalsOnce sync.Once
}

func (s *Server) Handler() http.Handler {
	s.terminalsOnce.Do(func() { s.terminals = make(chan struct{}, maxTerminals) })
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok\n") })
	mux.HandleFunc("GET /schema/mission.schema.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/schema+json")
		w.Write(mission.SchemaJSON)
	})
	mux.HandleFunc("GET /schema/fault.schema.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/schema+json")
		w.Write(oncall.SchemaJSON)
	})
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("GET /api/oncall", s.auth(s.onCall))
	mux.HandleFunc("POST /api/oncall/offers", s.auth(s.offers))
	mux.HandleFunc("POST /api/oncall/{code}/open", s.auth(s.openCode))
	mux.HandleFunc("POST /api/oncall/{code}/remove", s.auth(s.removeShift))
	s.coopRoutes(mux)
	mux.HandleFunc("GET /api/missions", s.auth(s.missions))
	mux.HandleFunc("GET /api/achievements", s.auth(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, trophy.List()) }))
	mux.HandleFunc("POST /api/missions/{id}/start", s.auth(func(w http.ResponseWriter, r *http.Request) {
		if tz, err := strconv.Atoi(r.URL.Query().Get("tz")); err == nil {
			s.Engine.SetClock(tz)
		}
		if s.Host.Active() || s.Guest.Active() {
			reply(w, engine.ErrBusy)
			return
		}
		reply(w, s.Engine.Start(r.PathValue("id")))
	}))
	mux.HandleFunc("POST /api/mission/hint", s.auth(func(w http.ResponseWriter, _ *http.Request) { reply(w, s.Engine.Hint()) }))
	mux.HandleFunc("POST /api/mission/stop", s.auth(func(w http.ResponseWriter, _ *http.Request) { reply(w, s.Engine.Stop()) }))
	mux.HandleFunc("POST /api/mission/restart", s.auth(func(w http.ResponseWriter, _ *http.Request) { reply(w, s.Engine.Restart()) }))
	mux.HandleFunc("POST /api/mission/use/{id}", s.auth(func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Engine.Use(r.PathValue("id")))
	}))
	mux.HandleFunc("GET /api/diff", s.auth(func(w http.ResponseWriter, r *http.Request) {
		d, err := s.Engine.Diff(r.Context())
		if err != nil {
			reply(w, err)
			return
		}
		writeJSON(w, d)
	}))
	mux.HandleFunc("GET /api/shop", s.auth(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, shop.Catalog) }))
	mux.HandleFunc("POST /api/shop/{id}/buy", s.auth(func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Engine.Buy(r.Context(), r.PathValue("id")))
	}))
	mux.HandleFunc("GET /api/collectibles", s.auth(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, loot.Catalog) }))
	mux.HandleFunc("POST /api/packs/open", s.auth(func(w http.ResponseWriter, r *http.Request) {
		cards, err := s.Engine.OpenPack(r.Context())
		if err != nil {
			reply(w, err)
			return
		}
		writeJSON(w, cards)
	}))
	mux.HandleFunc("GET /api/state", s.auth(func(w http.ResponseWriter, r *http.Request) {
		m, err := s.message(r.Context())
		if err != nil {
			reply(w, err)
			return
		}
		writeJSON(w, m)
	}))
	mux.HandleFunc("GET /ws/state", s.auth(s.stateSocket))
	mux.HandleFunc("GET /ws/terminal", s.auth(s.terminalSocket))
	mux.Handle("GET /", http.FileServerFS(s.Static))
	return s.guard(mux)
}

// guard sets the security headers and refuses writes and sockets that come
// from another site.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		// xterm.js writes its own style elements, hence unsafe-inline for styles.
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if (r.Method != http.MethodGet && r.Method != http.MethodHead) || strings.HasPrefix(r.URL.Path, "/ws/") {
			if !s.sameOrigin(r) {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin requires the Origin header, which every browser sends here.
func (s *Server) sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if slices.Contains(s.AllowedOrigins, origin) {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host)
}

// session is derived from the token, so the cookie never contains the token
// and sessions survive a restart of the server.
func (s *Server) session() string {
	m := hmac.New(sha256.New, []byte(s.Token))
	m.Write([]byte("kubesouls session v1"))
	return hex.EncodeToString(m.Sum(nil))
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if subtle.ConstantTimeCompare([]byte(body.Token), []byte(s.Token)) != 1 {
		time.Sleep(500 * time.Millisecond)
		http.Error(w, "wrong token", http.StatusUnauthorized)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: s.session(), Path: "/", MaxAge: 30 * 24 * 3600,
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: strings.HasPrefix(r.Header.Get("Origin"), "https://"),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	want := []byte(s.session())
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil || subtle.ConstantTimeCompare([]byte(c.Value), want) != 1 {
			http.Error(w, "login required", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func reply(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
		w.WriteHeader(http.StatusAccepted)
	case errors.Is(err, engine.ErrUnknown), errors.Is(err, oncall.ErrCode):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.As(err, new(coop.Error)), errors.Is(err, engine.ErrBusy), errors.Is(err, engine.ErrNoHint), errors.Is(err, engine.ErrPower),
		errors.Is(err, engine.ErrLocked), errors.Is(err, store.ErrOwned), errors.Is(err, store.ErrPoor),
		errors.Is(err, store.ErrNoPack), errors.Is(err, errUnsolved):
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		slog.Error("request failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

// missionView leaves out hints, solution and the waves of a boss. The debrief
// is there only after completion.
type missionView struct {
	ID               string           `json:"id"`
	World            int              `json:"world"`
	Difficulty       int              `json:"difficulty"`
	Skills           []string         `json:"skills"`
	EstimatedMinutes int              `json:"estimatedMinutes"`
	Reward           int              `json:"reward"`
	Requires         []string         `json:"requires"`
	Title            mission.Text     `json:"title"`
	Briefing         mission.Text     `json:"briefing"`
	Boss             bool             `json:"boss"`
	HintCount        int              `json:"hintCount"`
	Locked           bool             `json:"locked"`
	Debrief          *mission.Debrief `json:"debrief,omitempty"`
	Docs             string           `json:"docs,omitempty"`
	Shift            *shiftView       `json:"shift,omitempty"`
	Coop             *coopView        `json:"coop,omitempty"`
}

// shiftView is what a player may know about a shift before the start.
type shiftView struct {
	Code     string           `json:"code"`
	Services []string         `json:"services"`
	Areas    []string         `json:"areas"`
	Faults   int              `json:"faults"`
	Liars    int              `json:"liars"`
	Minutes  int              `json:"minutes"`           // the error budget
	Result   *store.Result    `json:"result,omitempty"`  // of this code
	Lessons  []mission.Lesson `json:"lessons,omitempty"` // after the end
}

// coopView is what two players may know about a mission before the start.
type coopView struct {
	Phases  int           `json:"phases"`
	Minutes int           `json:"minutes"` // the error budget of the last phase
	Goal    mission.Text  `json:"goal"`
	Result  *store.Result `json:"result,omitempty"`
}

func view(m *mission.Mission) missionView {
	v := missionView{
		ID: m.Metadata.ID, World: m.Metadata.World, Difficulty: m.Spec.Difficulty, Skills: m.Spec.Skills,
		EstimatedMinutes: m.Spec.EstimatedMinutes, Reward: store.BaseReward * m.Metadata.World,
		Requires: append([]string{}, m.Spec.Requires...), Title: m.Spec.Title, Briefing: m.Spec.Briefing,
		Boss: m.Spec.Boss != nil && m.Shift == nil, HintCount: len(m.Spec.Hints),
	}
	if x := m.Shift; x != nil {
		v.Shift = &shiftView{Code: x.Code, Services: x.Services, Areas: x.Areas, Faults: len(x.Lessons), Liars: x.Liars, Minutes: int(m.ErrorBudget().Minutes())}
	}
	if x := m.Spec.Coop; x != nil {
		v.Coop = &coopView{Phases: len(x.Phases), Minutes: x.ErrorBudgetSeconds / 60, Goal: x.Goal.Title}
	}
	return v
}

// shift describes a shift that has not started.
func (s *Server) shift(ctx context.Context, code string) (missionView, error) {
	m, err := s.Engine.Library().Generate(code)
	if err != nil {
		return missionView{}, err
	}
	v := view(m)
	v.Shift.Result, err = s.Store.Result(ctx, m.Metadata.ID)
	return v, err
}

// openShifts returns the profile, or an error if the On-Call Mode is closed.
func (s *Server) openShifts(ctx context.Context) (store.Profile, error) {
	p, err := s.Store.Profile(ctx)
	if err == nil && !s.Engine.OnCallOpen(p) {
		err = engine.ErrLocked
	}
	return p, err
}

// errUnsolved protects a shift that the player has not completed.
var errUnsolved = errors.New("only a completed shift can be removed")

// onCall describes the page of the On-Call Mode. Every change to the page
// answers with it too.
func (s *Server) onCall(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_, err := s.openShifts(ctx)
	if errors.Is(err, engine.ErrLocked) {
		writeJSON(w, map[string]any{"open": false, "levels": oncall.Levels(), "offers": []missionView{}})
		return
	}
	now := time.Now().UTC()
	page := map[string]any{"open": true, "levels": oncall.Levels(), "date": now.Format(time.DateOnly)}
	if err == nil {
		err = s.fillPage(ctx, page, now)
	}
	if err != nil {
		reply(w, err)
		return
	}
	writeJSON(w, page)
}

func (s *Server) fillPage(ctx context.Context, page map[string]any, now time.Time) error {
	today := s.Engine.Library().Daily(now)
	hidden, err := s.Store.Hidden(ctx, today)
	if err != nil {
		return err
	}
	if !hidden { // without it the page says that the next one comes tomorrow
		if page["daily"], err = s.shift(ctx, today); err != nil {
			return err
		}
	}
	codes, err := s.Store.Board(ctx)
	if err != nil {
		return err
	}
	offers := []missionView{}
	for _, code := range codes {
		v, err := s.shift(ctx, code)
		if errors.Is(err, oncall.ErrCode) {
			continue // from a version of the game with other faults
		}
		if err != nil {
			return err
		}
		offers = append(offers, v)
	}
	page["offers"] = offers
	return nil
}

// offers puts a new shift on the page, or three with PriorityClass VIP.
func (s *Server) offers(w http.ResponseWriter, r *http.Request) {
	p, err := s.openShifts(r.Context())
	if err != nil {
		reply(w, err)
		return
	}
	n := 1
	if p.Owns(shop.PriorityVIP) {
		n = 3
	}
	difficulty, _ := strconv.Atoi(r.URL.Query().Get("difficulty")) // 0 is refused below
	codes := make([]string, n)
	for i := range codes {
		if codes[i], err = s.Engine.Library().Random(difficulty); err != nil {
			reply(w, err)
			return
		}
	}
	s.setBoard(w, r, codes)
}

// openCode puts a shared shift on the page.
func (s *Server) openCode(w http.ResponseWriter, r *http.Request) {
	_, err := s.openShifts(r.Context())
	var v missionView
	if err == nil {
		v, err = s.shift(r.Context(), r.PathValue("code"))
	}
	if err != nil {
		reply(w, err)
		return
	}
	s.setBoard(w, r, []string{v.Shift.Code})
}

func (s *Server) setBoard(w http.ResponseWriter, r *http.Request, codes []string) {
	if err := s.Store.SetBoard(r.Context(), codes); err != nil {
		reply(w, err)
		return
	}
	s.onCall(w, r)
}

// removeShift takes a completed shift off the page. A new one of the same
// difficulty takes its place, or tomorrow's if it was the challenge of the
// day. The result stays: a shift never pays twice.
func (s *Server) removeShift(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if _, err := s.openShifts(ctx); err != nil {
		reply(w, err)
		return
	}
	v, err := s.shift(ctx, r.PathValue("code"))
	if err == nil && v.Shift.Result == nil {
		err = errUnsolved
	}
	if err != nil {
		reply(w, err)
		return
	}
	next, err := s.Engine.Library().Random(v.Difficulty)
	if err == nil {
		err = s.Store.SwapShift(ctx, v.Shift.Code, next)
	}
	if err == nil && v.Shift.Code == s.Engine.Library().Daily(time.Now()) {
		err = s.Store.HideShift(ctx, v.Shift.Code)
	}
	if err != nil {
		reply(w, err)
		return
	}
	s.onCall(w, r)
}

func (s *Server) missions(w http.ResponseWriter, r *http.Request) {
	p, err := s.Store.Profile(r.Context())
	if err != nil {
		reply(w, err)
		return
	}
	out := []missionView{}
	for _, m := range s.Engine.Missions() {
		v := view(m)
		v.Locked = s.Engine.Locked(m.Metadata.ID, p)
		if _, done := p.Results[m.Metadata.ID]; done {
			v.Debrief, v.Docs = &m.Spec.Debrief, m.Spec.Docs
		}
		out = append(out, v)
	}
	writeJSON(w, out)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v) // it fails only if the client is gone
}

type stateMessage struct {
	Now       int64             `json:"now"` // lets the browser correct its clock
	Mission   engine.State      `json:"mission"`
	Preflight cluster.Preflight `json:"preflight"`
	World     cluster.World     `json:"world"`
	Profile   store.Profile     `json:"profile"`
	Signals   *cluster.Signals  `json:"signals,omitempty"` // for the Golden Signals HUD
	Shift     *missionView      `json:"shift,omitempty"`   // the shift or the co-op mission in play, which is not in the list of the missions
	Coop      coopState         `json:"coop"`
}

func (s *Server) accept(w http.ResponseWriter, r *http.Request) (*websocket.Conn, error) {
	// guard has already verified the origin.
	return websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
}

// stateSocket sends the whole state after each change. It is small, and a
// client that reconnects needs nothing else.
func (s *Server) stateSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := s.accept(w, r)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	ctx := conn.CloseRead(r.Context())
	changed, leave := s.Hub.Join()
	defer leave()
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	hud := time.NewTicker(2 * time.Second) // the signals change without events
	defer hud.Stop()
	for {
		if err := s.sendState(ctx, conn); err != nil {
			return
		}
	wait:
		select {
		case <-ctx.Done():
			return
		case <-hud.C:
			if st, _ := s.Engine.State(); s.Guest.Active() || st.Phase != engine.PhaseActive || !s.Engine.Owns(shop.GoldenSignals) {
				goto wait
			}
		case <-ping.C:
		case <-changed:
			// Collect a burst of changes in one message.
			select {
			case <-ctx.Done():
				return
			case <-time.After(150 * time.Millisecond):
			}
		}
	}
}

func (s *Server) message(ctx context.Context) (stateMessage, error) {
	p, err := s.Store.Profile(ctx)
	m := stateMessage{Now: time.Now().UnixMilli(), World: s.World(), Profile: p}
	m.Mission, m.Preflight = s.Engine.State()
	if err != nil {
		return m, err
	}
	away, err := s.coopMessage(ctx, &m) // away: the arena is the one of the host
	m.Shift = s.playing(m.Mission, p)
	if !p.Owns(shop.EventRadar) {
		m.World = m.World.Quiet()
	}
	switch {
	case !p.Owns(shop.GoldenSignals) || m.Mission.Phase != engine.PhaseActive:
		m.Signals = nil
	case !away:
		sig := s.Signals(ctx)
		m.Signals = &sig
	}
	return m, err
}

// playing describes the mission in play if it is not one of the campaign.
func (s *Server) playing(st engine.State, p store.Profile) *missionView {
	x := s.Engine.Find(st.MissionID)
	if x == nil || (x.Shift == nil && x.Spec.Coop == nil) {
		return nil
	}
	v := s.coopMission(x, p)
	if st.Phase == engine.PhaseCompleted {
		if x.Shift != nil {
			v.Shift.Lessons = x.Shift.Lessons
		} else {
			v.Debrief, v.Docs = &x.Spec.Debrief, x.Spec.Docs
		}
	}
	return &v
}

func (s *Server) sendState(ctx context.Context, conn *websocket.Conn) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	m, err := s.message(ctx)
	if err != nil {
		return err
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, b)
}

// Hub wakes the state sockets.
type Hub struct {
	mu      sync.Mutex
	clients map[chan struct{}]bool
}

func NewHub() *Hub { return &Hub{clients: map[chan struct{}]bool{}} }

func (h *Hub) Notify() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c <- struct{}{}:
		default: // already awake
		}
	}
}

// Join returns a channel that wakes up at every change, and how to stop.
func (h *Hub) Join() (<-chan struct{}, func()) {
	c := make(chan struct{}, 1)
	h.mu.Lock()
	h.clients[c] = true
	h.mu.Unlock()
	return c, func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
	}
}
