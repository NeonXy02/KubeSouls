package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"kubesouls/internal/cluster"
	"kubesouls/internal/coop"
	"kubesouls/internal/engine"
	"kubesouls/internal/mission"
	"kubesouls/internal/store"
)

func newServer(t *testing.T) http.Handler {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	m := &mission.Mission{Metadata: mission.Metadata{ID: "m", World: 1}}
	m.Spec.Debrief.Command = "the answer"
	m.Spec.Hints = []mission.Text{{IT: "secret hint", EN: "secret hint"}}
	e := engine.New(nil, s, []*mission.Mission{m}, nil, time.Hour, func() {})
	srv := &Server{Token: "right", AllowedOrigins: []string{"https://ok.test"}, Engine: e, Store: s,
		World: func() cluster.World { return cluster.World{} }, Static: fstest.MapFS{"index.html": {Data: []byte("hi")}}, Hub: NewHub()}
	alone(t, srv)
	return srv.Handler()
}

// alone gives a server the co-op mode, with nobody in it.
func alone(t *testing.T, s *Server) {
	t.Helper()
	s.Host = &coop.Host{Version: "1", Store: s.Store, Engine: s.Engine, Notify: s.Hub.Notify}
	s.Guest = &coop.Guest{Version: "1", Store: s.Store, Notify: s.Hub.Notify, OnGame: s.CoopReward}
	if err := s.Host.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.Guest.Run(t.Context())
}

func do(h http.Handler, method, path, origin, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://game.test"+path, strings.NewReader(body))
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestAccess(t *testing.T) {
	h := newServer(t)
	if w := do(h, "POST", "/api/login", "http://game.test", `{"token":"wrong"}`); w.Code != 401 {
		t.Errorf("wrong token: %d", w.Code)
	}
	w := do(h, "POST", "/api/login", "http://game.test", `{"token":"right"}`)
	if w.Code != 204 || len(w.Result().Cookies()) != 1 {
		t.Fatalf("login: %d", w.Code)
	}
	c := w.Result().Cookies()[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || strings.Contains(c.Value, "right") {
		t.Errorf("weak cookie: %+v", c)
	}
	for _, x := range []struct {
		name, method, path, origin string
		cookie                     bool
		want                       int
	}{
		{"page is public", "GET", "/", "", false, 200},
		{"health is public", "GET", "/healthz", "", false, 200},
		{"missions need a login", "GET", "/api/missions", "", false, 401},
		{"missions with a login", "GET", "/api/missions", "", true, 200},
		{"on-call needs a login", "GET", "/api/oncall", "", false, 401},
		{"on-call without a library", "GET", "/api/oncall", "", true, 200},
		{"offers while it is closed", "POST", "/api/oncall/offers?difficulty=1", "http://game.test", true, 409},
		{"a code while it is closed", "POST", "/api/oncall/XX1-000000/open", "http://game.test", true, 409},
		{"packs need a login", "POST", "/api/packs/open", "http://game.test", false, 401},
		{"a pack from another site", "POST", "/api/packs/open", "http://evil.test", true, 403},
		{"no pack to open", "POST", "/api/packs/open", "http://game.test", true, 409},
		{"start needs a login", "POST", "/api/missions/m/start", "http://game.test", false, 401},
		{"write from another site", "POST", "/api/missions/m/start", "http://evil.test", true, 403},
		{"write without origin", "POST", "/api/missions/m/start", "", true, 403},
		{"write from an extra origin", "POST", "/api/missions/none/start", "https://ok.test", true, 404},
		{"co-op needs a login", "POST", "/api/coop/open", "http://game.test", false, 401},
		{"co-op from another site", "POST", "/api/coop/open", "http://evil.test", true, 403},
		{"terminal needs a login", "GET", "/ws/terminal", "http://game.test", false, 401},
		{"terminal from another site", "GET", "/ws/terminal", "http://evil.test", true, 403},
		{"terminal without origin", "GET", "/ws/terminal", "", true, 403},
	} {
		var cookies []*http.Cookie
		if x.cookie {
			cookies = append(cookies, c)
		}
		if w := do(h, x.method, x.path, x.origin, "", cookies...); w.Code != x.want {
			t.Errorf("%s: %d, want %d", x.name, w.Code, x.want)
		}
	}
	body := do(h, "GET", "/api/missions", "", "", c).Body.String()
	if strings.Contains(body, "the answer") || strings.Contains(body, "secret hint") {
		t.Error("an unsolved mission leaks its debrief or hints: " + body)
	}
}
