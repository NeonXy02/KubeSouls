// Command workload is the tiny program that mission pods run. It serves HTTP
// and reacts to a few environment variables, so missions need no other image.
//
//	workload [serve] serve on $PORT (default 8080): / answers 200, /healthz too
//	workload task    work for $TASK_SECONDS, then exit: for Jobs
//	workload stamp N open a gate that $GATE=stamp keeps closed; N is in the logs
//	workload probe   try to reach $PROBE_TARGET, to learn if egress is blocked
//
// serve also reads:
//
//	MESSAGE          what / answers
//	REQUIRE_FILE     a file that must exist at the start
//	STARTUP_SECONDS  how long /healthz answers 503 after the start
//	MEMORY_MIB       memory to hold
//	UPSTREAM         a URL that / calls; it answers 502 when the call fails
//	DATA_DIR         a directory where it must be able to write
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// Exit codes of the probe, read by the server's preflight.
const (
	exitBlocked   = 0
	exitReachable = 10
	exitUnknown   = 11
)

func main() {
	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	var err error
	switch command {
	case "serve":
		err = serve()
	case "task":
		err = task()
	case "stamp":
		err = stamp(os.Args[2:])
	case "probe":
		os.Exit(probe(os.Getenv("PROBE_TARGET")))
	default:
		err = fmt.Errorf("unknown command %q, did you mean \"serve\"?", command)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}

func port() string {
	if p := os.Getenv("PORT"); p != "" {
		return p
	}
	return "8080"
}

func intEnv(name string) (int, error) {
	v := os.Getenv(name)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s must be a number, not %q", name, v)
	}
	return n, nil
}

func task() error {
	n, err := intEnv("TASK_SECONDS")
	if err != nil {
		return err
	}
	for i := range n {
		fmt.Printf("working, %d%%\n", 100*i/n)
		time.Sleep(time.Second)
	}
	fmt.Println("done")
	return nil
}

// prepare does what a real application does before it listens: it looks for
// its files and takes its memory.
func prepare() error {
	if f := os.Getenv("REQUIRE_FILE"); f != "" {
		if _, err := os.Stat(f); err != nil {
			return err
		}
	}
	if d := os.Getenv("DATA_DIR"); d != "" {
		if err := os.WriteFile(filepath.Join(d, "journal"), []byte(time.Now().String()+"\n"), 0o644); err != nil {
			return err
		}
	}
	mib, err := intEnv("MEMORY_MIB")
	if err != nil || mib == 0 {
		return err
	}
	fmt.Printf("loading %d MiB in memory\n", mib)
	held = make([]byte, mib<<20)
	for i := 0; i < len(held); i += 4096 {
		held[i] = 1 // touch each page, or the kernel does not count it
	}
	return nil
}

// held keeps the memory in use.
var held []byte

// upstream answers with what the next service says.
func upstream(w http.ResponseWriter, url string) {
	client := http.Client{Timeout: 1500 * time.Millisecond, Transport: &http.Transport{DisableKeepAlives: true}}
	res, err := client.Get(url)
	if err == nil && res.StatusCode != http.StatusOK {
		res.Body.Close()
		err = fmt.Errorf("%s answers %s", url, res.Status)
	}
	if err != nil {
		complain(err.Error())
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	fmt.Fprintf(w, "from %s: %s\n", url, strings.TrimSpace(string(body)))
}

var lastComplaint atomic.Int64

// complain logs at most one line every 5 seconds: the game calls each second.
func complain(text string) {
	now := time.Now().Unix()
	if old := lastComplaint.Load(); now-old >= 5 && lastComplaint.CompareAndSwap(old, now) {
		fmt.Println("error:", text)
	}
}

// stamp asks the server in the same container to open its gate.
func stamp(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: /workload stamp CODE")
	}
	res, err := http.Post("http://127.0.0.1:"+port()+"/stamp?code="+url.QueryEscape(args[0]), "text/plain", nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("wrong code: read the logs again")
	}
	fmt.Println("stamped, the gate is open")
	return nil
}

func serve() error {
	port := port()
	if err := prepare(); err != nil {
		return err
	}
	startup, err := intEnv("STARTUP_SECONDS")
	if err != nil {
		return err
	}
	ready := time.Now().Add(time.Duration(startup) * time.Second)
	next := os.Getenv("UPSTREAM")
	message := os.Getenv("MESSAGE")
	if message == "" {
		message = "works on my cluster"
	}
	host, _ := os.Hostname()
	var closed atomic.Bool
	code := strconv.Itoa(1000 + rand.IntN(9000))
	closed.Store(os.Getenv("GATE") == "stamp")
	open := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if closed.Load() {
				http.Error(w, "the gate is closed", http.StatusServiceUnavailable)
				return
			}
			next(w, r)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", open(func(w http.ResponseWriter, _ *http.Request) {
		if time.Now().Before(ready) {
			http.Error(w, "still starting", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	}))
	mux.HandleFunc("POST /stamp", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("code") != code {
			http.Error(w, "wrong code", http.StatusForbidden)
			return
		}
		closed.Store(false)
		fmt.Println("code accepted, the gate is open")
	})
	mux.HandleFunc("GET /{$}", open(func(w http.ResponseWriter, _ *http.Request) {
		if next != "" {
			upstream(w, next)
			return
		}
		fmt.Fprintf(w, "%s: %s\n", host, message)
	}))
	srv := &http.Server{Addr: ":" + port, Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(c)
	}()
	fmt.Printf("%s: %s, listening on :%s\n", host, message, port)
	fmt.Println("health checks are answered on /healthz")
	if startup > 0 {
		fmt.Printf("warming up: /healthz answers in %d seconds\n", startup)
	}
	if closed.Load() {
		fmt.Println("the gate is closed: not ready until someone stamps the code of the day")
		fmt.Println("the code of the day is", code)
		fmt.Println("to stamp it, run this inside the container: /workload stamp", code)
	}
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// probe retries for a while because some CNIs apply policies to a new pod only
// after a short delay. Three refusals in a row mean that egress is blocked.
func probe(target string) int {
	if target == "" {
		return exitUnknown
	}
	blocked := 0
	for range 10 {
		conn, err := net.DialTimeout("tcp", target, 2*time.Second)
		if err == nil {
			conn.Close()
			blocked = 0
			fmt.Println("reachable")
		} else {
			blocked++
			fmt.Println("blocked:", err)
			if blocked == 3 {
				return exitBlocked
			}
		}
		time.Sleep(time.Second)
	}
	return exitReachable
}
