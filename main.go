// NetWatch: self-hosted network and printer monitoring in one binary.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/soimthe1/netwatch/internal/engine"
	"github.com/soimthe1/netwatch/internal/store"
	"github.com/soimthe1/netwatch/internal/web"
)

var version = "dev"

type options struct{ addr, dataDir, cert, key string }

func main() {
	var o options
	flag.StringVar(&o.addr, "addr", "127.0.0.1:8080", "HTTP listen address (there is no login: use :8080 only on a trusted network)")
	flag.StringVar(&o.dataDir, "data", "data", "Directory for the database")
	flag.StringVar(&o.cert, "tls-cert", "", "TLS certificate file (enables HTTPS)")
	flag.StringVar(&o.key, "tls-key", "", "TLS key file")
	install := flag.Bool("install", false, "Install NetWatch as a service that starts at boot (Windows service or systemd) with the other flags given, then exit")
	uninstall := flag.Bool("uninstall", false, "Stop and remove the NetWatch service, then exit (the data folder is kept)")
	showVersion := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	switch {
	case *showVersion:
		fmt.Println("netwatch", version)
	case *install:
		if err := installService(serviceArgs(o)); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("NetWatch service installed and started. It starts at boot and keeps its data in %s.\nOpen http://%s\n", absPath(o.dataDir), browseAddr(o.addr))
	case *uninstall:
		if err := uninstallService(); err != nil {
			log.Fatal(err)
		}
		fmt.Println("NetWatch service removed. The data folder was kept.")
	default:
		if runAsService(o.dataDir, func(ctx context.Context) error { return run(ctx, o) }) {
			return
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := run(ctx, o); err != nil {
			log.Fatal(err)
		}
	}
}

// serviceArgs are the flags the installed service starts with. Paths are made
// absolute because a service does not start in the current folder.
func serviceArgs(o options) []string {
	args := []string{"-addr", o.addr, "-data", absPath(o.dataDir)}
	if o.cert != "" {
		args = append(args, "-tls-cert", absPath(o.cert), "-tls-key", absPath(o.key))
	}
	return args
}

func absPath(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

// browseAddr turns a listen address such as ":8080" into one a browser can open.
func browseAddr(addr string) string {
	if len(addr) > 0 && addr[0] == ':' {
		return "localhost" + addr
	}
	return addr
}

func run(ctx context.Context, o options) error {
	if err := os.MkdirAll(o.dataDir, 0o700); err != nil {
		return fmt.Errorf("data dir: %w", err)
	}
	dbPath := filepath.Join(o.dataDir, "netwatch.db")
	st, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer st.Close()
	_ = os.Chmod(dbPath, 0o600) // holds SNMP and SMTP secrets

	eng := engine.New(st)
	eng.Run(ctx)

	srv := &http.Server{
		Addr:              o.addr,
		Handler:           web.New(eng, filepath.Join(o.dataDir, "brand")).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()

	scheme := "http"
	if o.cert != "" {
		scheme = "https"
	}
	log.Printf("NetWatch %s listening on %s://%s (data: %s)", version, scheme, o.addr, o.dataDir)
	if o.cert != "" {
		err = srv.ListenAndServeTLS(o.cert, o.key)
	} else {
		err = srv.ListenAndServe()
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
