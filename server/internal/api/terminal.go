package api

import (
	"context"
	"io"
	"net/http"

	"k8s.io/client-go/tools/remotecommand"

	"kubesouls/internal/shop"
	"kubesouls/internal/term"
)

// terminalSocket connects the browser to a shell: in the toolbox here, or on
// the cluster of the host for the guest of a co-op game.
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
		conn.Close(term.CloseTooMany, "too many terminals")
		return
	}
	p, err := s.Store.Profile(r.Context())
	aliases := err == nil && p.Owns(shop.AliasPack)
	if s.Guest.Active() {
		s.Guest.Terminal(r.Context(), conn, aliases)
		return
	}
	env := s.Host.Env(coopHost)
	if aliases {
		env = append(env, "KUBESOULS_ALIAS_PACK=1")
	}
	term.Serve(r.Context(), conn, s.Engine.Touch, func(ctx context.Context, stdin io.Reader, stdout io.Writer, sizes remotecommand.TerminalSizeQueue) error {
		return s.Shell(ctx, s.Toolbox, env, stdin, stdout, sizes)
	})
}
