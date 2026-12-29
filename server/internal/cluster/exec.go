package cluster

import (
	"context"
	"io"
	"slices"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/httpstream"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/remotecommand"
)

// Shell opens an interactive shell in the toolbox, never in this pod: here
// the player would inherit the server's permissions. env holds NAME=value.
// RBAC allows two pods: the toolbox and, in the co-op mode, that of the guest.
func (c *Cluster) Shell(ctx context.Context, pod string, env []string, stdin io.Reader, stdout io.Writer, sizes remotecommand.TerminalSizeQueue) error {
	req := c.kube.CoreV1().RESTClient().Post().
		Resource("pods").Namespace(c.cfg.System).Name(pod).SubResource("exec").
		VersionedParams(&corev1.PodExecOptions{
			Container: c.cfg.ToolboxContainer,
			Command:   slices.Concat([]string{"env", "TERM=xterm-256color"}, env, []string{"bash", "--rcfile", "/etc/kubesouls/bashrc"}),
			Stdin:     true, Stdout: true, TTY: true,
		}, scheme.ParameterCodec)
	ws, err := remotecommand.NewWebSocketExecutor(c.rest, "GET", req.URL().String())
	if err != nil {
		return err
	}
	spdy, err := remotecommand.NewSPDYExecutor(c.rest, "POST", req.URL())
	if err != nil {
		return err
	}
	ex, err := remotecommand.NewFallbackExecutor(ws, spdy, func(err error) bool {
		return httpstream.IsUpgradeFailure(err) || httpstream.IsHTTPSProxyError(err)
	})
	if err != nil {
		return err
	}
	return ex.StreamWithContext(ctx, remotecommand.StreamOptions{Stdin: stdin, Stdout: stdout, Tty: true, TerminalSizeQueue: sizes})
}
