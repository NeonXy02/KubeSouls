package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"kubesouls/internal/cluster"
	"kubesouls/internal/coop"
	"kubesouls/internal/engine"
	"kubesouls/internal/mission"
	"kubesouls/internal/oncall"
	"kubesouls/internal/store"
)

const (
	coopHost  = coop.SideHost
	coopGuest = coop.SideGuest
)

// coopState is the co-op mode as the page of a player shows it.
type coopState struct {
	Name     string          `json:"name"`    // username, "" before the choice
	Address  string          `json:"address"` // of the last host, to fill the form
	Side     string          `json:"side"`    // host, guest or "" outside a room
	Host     coop.HostView   `json:"host"`
	Link     *coop.GuestView `json:"link,omitempty"` // to the room of a friend
	Room     *coop.Room      `json:"room,omitempty"`
	Incident *missionView    `json:"incident,omitempty"` // that the host has chosen
}

// coopGame is what the server of the host sends to the one of the guest.
type coopGame struct {
	Mission engine.State    `json:"mission"`
	World   cluster.World   `json:"world"`
	Signals cluster.Signals `json:"signals"`
}

// paid remembers the reward of the last game, which is paid once.
type paid struct {
	Game   string
	Earned store.Earned
}

func (s *Server) coopRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/coop", s.auth(s.coopPage))
	post := func(path string, do func(ctx context.Context, b coopBody) (any, error)) {
		mux.HandleFunc("POST /api/coop/"+path, s.auth(func(w http.ResponseWriter, r *http.Request) {
			var b coopBody
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&b); err != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			v, err := do(r.Context(), b)
			if err != nil || v == nil {
				reply(w, err)
				return
			}
			writeJSON(w, v)
		}))
	}
	post("open", func(ctx context.Context, b coopBody) (any, error) {
		if s.Guest.Active() {
			return nil, coop.ErrNow
		}
		if m := s.Engine.Find(b.Incident); m == nil || m.Spec.Coop == nil {
			return nil, engine.ErrUnknown
		}
		if err := s.Host.Open(b.Name, b.Look, b.Incident); err != nil {
			return nil, err
		}
		return nil, s.Store.SetValue(ctx, "name", b.Name)
	})
	post("close", func(context.Context, coopBody) (any, error) { return nil, s.Host.Close() })
	post("answer", func(_ context.Context, b coopBody) (any, error) { return nil, s.Host.Answer(b.Yes) })
	post("remove", func(ctx context.Context, b coopBody) (any, error) { return nil, s.Host.Remove(ctx, b.Name) })
	post("forward", func(_ context.Context, b coopBody) (any, error) { s.Host.Forwarded(b.Address); return nil, nil })
	post("join", func(ctx context.Context, b coopBody) (any, error) {
		// The mission in progress here would go on without anyone looking.
		if st, _ := s.Engine.State(); s.Host.Active() || st.Phase != engine.PhaseIdle {
			return nil, coop.ErrNow
		}
		if err := s.Guest.Join(b.Address, b.Name, b.Password, b.Look); err != nil {
			return nil, err
		}
		if err := s.Store.SetValue(ctx, "address", b.Address); err != nil {
			return nil, err
		}
		return nil, s.Store.SetValue(ctx, "name", b.Name)
	})
	post("confirm", func(context.Context, coopBody) (any, error) { return nil, s.Guest.Confirm() })
	post("leave", func(context.Context, coopBody) (any, error) { return nil, s.Guest.Leave() })
	post("do", func(ctx context.Context, b coopBody) (any, error) {
		if s.Guest.Active() {
			raw, err := s.Guest.Do(ctx, b.Do, b.Arg)
			if len(raw) == 0 {
				return nil, err
			}
			return raw, err
		}
		return s.Host.Do(ctx, coopHost, b.Do, b.Arg)
	})
	// A shift for two: a new one of a difficulty, or the one of a code.
	post("shift", func(ctx context.Context, b coopBody) (any, error) {
		l := s.Engine.Library()
		if l == nil {
			return nil, engine.ErrLocked
		}
		code, err := b.Code, error(nil)
		if code == "" {
			if code, err = l.RandomDuo(b.Difficulty); err != nil {
				return nil, err
			}
		}
		m, err := l.GenerateDuo(code)
		if err != nil {
			return nil, err
		}
		p, err := s.Store.Profile(ctx)
		return s.coopMission(m, p), err
	})
}

// coopBody holds the fields of all the requests of the co-op mode.
type coopBody struct {
	Name       string    `json:"name"`
	Look       coop.Look `json:"look"`
	Incident   string    `json:"incident"`
	Address    string    `json:"address"`
	Password   string    `json:"password"`
	Yes        bool      `json:"yes"`
	Do         string    `json:"do"`
	Arg        string    `json:"arg"`
	Code       string    `json:"code"`
	Difficulty int       `json:"difficulty"`
}

func (s *Server) coopMission(m *mission.Mission, p store.Profile) missionView {
	v := view(m)
	if v.Coop == nil {
		return v
	}
	if r, done := p.Coop[m.Metadata.ID]; done {
		v.Coop.Result = &r
		if m.Shift == nil {
			v.Debrief, v.Docs = &m.Spec.Debrief, m.Spec.Docs
		}
	}
	return v
}

func (s *Server) coopPage(w http.ResponseWriter, r *http.Request) {
	p, err := s.Store.Profile(r.Context())
	if err != nil {
		reply(w, err)
		return
	}
	incidents := []missionView{}
	for _, m := range s.Engine.Coop {
		incidents = append(incidents, s.coopMission(m, p))
	}
	levels := []oncall.Level{}
	if s.Engine.Library() != nil {
		levels = oncall.DuoLevels()
	}
	writeJSON(w, map[string]any{"incidents": incidents, "levels": levels})
}

// coopMessage adds the co-op mode to the state. For a guest in a game it puts
// the arena of the host in the place of the one here, and answers true.
func (s *Server) coopMessage(ctx context.Context, m *stateMessage) (away bool, err error) {
	c := &m.Coop
	if _, err := s.Store.Value(ctx, "name", &c.Name); err != nil {
		return false, err
	}
	if _, err := s.Store.Value(ctx, "address", &c.Address); err != nil {
		return false, err
	}
	if c.Host, c.Room, err = s.Host.View(ctx); err != nil {
		return false, err
	}
	if c.Room != nil {
		c.Side = coopHost
	}
	link, room, game := s.Guest.View()
	if link != nil {
		c.Link, c.Side = link, coopGuest
		c.Room = room
		if link.Status == coop.LinkFailed {
			c.Side = ""
		}
	}
	if c.Room != nil {
		if x := s.Engine.Find(c.Room.Incident); x != nil {
			v := s.coopMission(x, m.Profile)
			c.Incident = &v
		}
	}
	if c.Side != coopGuest || room == nil {
		return false, nil
	}
	m.Now += link.Skew
	if !room.Playing || len(game) == 0 {
		return false, nil
	}
	var g coopGame
	if err := json.Unmarshal(game, &g); err != nil {
		return false, err
	}
	m.Mission, m.World, m.Signals = g.Mission, g.World, &g.Signals
	if m.Mission.Earned != nil && m.Mission.Coop != nil {
		var last paid // the host earned something else
		m.Mission.Earned = nil
		if ok, err := s.Store.Value(ctx, "reward", &last); err != nil {
			return true, err
		} else if ok && last.Game == m.Mission.Coop.Game {
			m.Mission.Earned = &last.Earned
		}
	}
	return true, nil
}

// CoopGame is what the guest sees of the arena.
func (s *Server) CoopGame(ctx context.Context) (any, error) {
	st, _ := s.Engine.State()
	g := coopGame{Mission: st, World: s.World()}
	if st.Phase == engine.PhaseActive {
		g.Signals = s.Signals(ctx)
	}
	return g, nil
}

// CoopReward pays the guest when the game of the host ends well.
func (s *Server) CoopReward(raw json.RawMessage) {
	var g coopGame
	if json.Unmarshal(raw, &g) != nil || g.Mission.Phase != engine.PhaseCompleted || g.Mission.Coop == nil || g.Mission.Earned == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var last paid
	if _, err := s.Store.Value(ctx, "reward", &last); err != nil || last.Game == g.Mission.Coop.Game {
		return
	}
	m := s.Engine.Find(g.Mission.MissionID)
	if m == nil || m.Spec.Coop == nil {
		return
	}
	stars := store.StarCompleted
	if g.Mission.Earned.NoHints {
		stars |= store.StarNoHints
	}
	if g.Mission.Earned.InTime {
		stars |= store.StarInTime
	}
	earned, err := s.Engine.Reward(ctx, m, stars, g.Mission.Earned.Seconds)
	if err == nil {
		err = s.Store.SetValue(ctx, "reward", paid{g.Mission.Coop.Game, earned})
	}
	if err != nil {
		slog.Error("cannot save the reward of a co-op game", "error", err)
	}
}
