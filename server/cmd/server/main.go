// Command server is the whole KubeSouls backend.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"k8s.io/client-go/rest"

	"kubesouls/internal/api"
	"kubesouls/internal/cluster"
	"kubesouls/internal/engine"
	"kubesouls/internal/mission"
	"kubesouls/internal/oncall"
	"kubesouls/internal/store"
	"kubesouls/web"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func env(name string) (string, error) {
	v := os.Getenv(name)
	if v == "" {
		return "", fmt.Errorf("environment variable %s is required", name)
	}
	return v, nil
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	vals := map[string]string{}
	for _, name := range []string{
		"KUBESOULS_TOKEN", "KUBESOULS_ARENA", "KUBESOULS_SYSTEM", "KUBESOULS_DB", "KUBESOULS_MISSIONS", "KUBESOULS_ONCALL",
		"KUBESOULS_WORKLOAD_IMAGE", "KUBESOULS_WORKLOAD_REPO", "KUBESOULS_WORKLOAD_TAG", "KUBESOULS_POD_IP", "KUBESOULS_IDLE",
	} {
		v, err := env(name)
		if err != nil {
			return err
		}
		vals[name] = v
	}
	idle, err := time.ParseDuration(vals["KUBESOULS_IDLE"])
	if err != nil || idle < time.Minute {
		return fmt.Errorf("KUBESOULS_IDLE must be a duration of at least 1m, not %q", vals["KUBESOULS_IDLE"])
	}
	var origins []string
	for _, o := range strings.Split(os.Getenv("KUBESOULS_ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			origins = append(origins, o)
		}
	}

	db, err := store.Open(vals["KUBESOULS_DB"])
	if err != nil {
		return err
	}
	defer db.Close()

	rc, err := rest.InClusterConfig()
	if err != nil {
		return err
	}
	hub := api.NewHub()
	c, err := cluster.New(rc, cluster.Config{IgnorePolicies: os.Getenv("KUBESOULS_IGNORE_POLICIES") == "true",
		Arena: vals["KUBESOULS_ARENA"], System: vals["KUBESOULS_SYSTEM"],
		ToolboxPod: "toolbox-0", ToolboxContainer: "toolbox",
		WorkloadImage: vals["KUBESOULS_WORKLOAD_IMAGE"],
		ProbeTarget:   net.JoinHostPort(vals["KUBESOULS_POD_IP"], "8080"),
	}, hub.Notify)
	if err != nil {
		return err
	}
	quota, err := c.ArenaQuota(ctx)
	if err != nil {
		return err
	}
	vars := mission.Vars{
		WorkloadImage: vals["KUBESOULS_WORKLOAD_IMAGE"],
		WorkloadRepo:  vals["KUBESOULS_WORKLOAD_REPO"],
		WorkloadTag:   vals["KUBESOULS_WORKLOAD_TAG"],
	}
	missions, err := mission.LoadAll(vals["KUBESOULS_MISSIONS"], vars, quota)
	if len(missions) == 0 {
		return fmt.Errorf("no usable mission: %w", err)
	}
	if err != nil {
		slog.Warn("some missions were skipped", "error", err)
	}
	library, err := oncall.Load(vals["KUBESOULS_ONCALL"], vars)
	if err != nil {
		slog.Warn("the On-Call Mode is off", "error", err) // the campaign works without it
	}
	if err := c.Watch(ctx); err != nil {
		return err
	}

	eng := engine.New(c, db, missions, library, idle, hub.Notify)
	eng.Unlocked = os.Getenv("KUBESOULS_UNLOCKED") == "true"
	static, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}
	h := &api.Server{
		Token: vals["KUBESOULS_TOKEN"], AllowedOrigins: origins, Engine: eng, Store: db,
		World: c.World, Signals: c.Signals, Shell: c.Shell, Static: static, Hub: hub,
	}
	srv := &http.Server{Addr: ":8080", Handler: h.Handler(), ReadHeaderTimeout: 10 * time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx }}

	// Listen before the preflight, whose probe tries to reach this port.
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(c)
	}()
	engineDone := make(chan struct{})
	go func() {
		defer close(engineDone)
		eng.Run(ctx)
	}()
	slog.Info("ready", "missions", len(missions))
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-engineDone
	return nil
}
