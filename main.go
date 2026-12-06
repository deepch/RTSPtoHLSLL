// RTSPtoHLSLL serves RTSP cameras as HLS (fragmented MP4 segments), for
// browsers, smart TVs and players, without ffmpeg.
package main

import (
	"context"
	"crypto/tls"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/deepch/vdk/av/relay"
	"github.com/deepch/vdk/format/hls"
	"golang.org/x/crypto/acme/autocert"

	"github.com/deepch/RTSPtoHLSLL/internal/config"
	"github.com/deepch/RTSPtoHLSLL/internal/server"
)

//go:embed web
var webFS embed.FS

// version is set at build time: -ldflags "-X main.version=v1.2.3".
var version = "dev"

// errExit ends the program without an error (-version, -h).
var errExit = errors.New("exit")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stderr); err != nil && !errors.Is(err, errExit) {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string, stderr io.Writer) error {
	cfg, err := loadConfig(args, stderr)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	hub := relay.NewHub(ctx, relay.Options{})
	for name, s := range cfg.Streams {
		err := hub.Add(name, relay.Config{
			URL:          s.URL,
			OnDemand:     s.OnDemand,
			DisableAudio: s.DisableAudio,
			Debug:        s.Debug,
			UDP:          s.UDP,
			InsecureTLS:  s.InsecureTLS,
		})
		if err != nil {
			return err
		}
	}

	web, _ := fs.Sub(webFS, "web")
	sec := func(f float64) time.Duration { return time.Duration(f * float64(time.Second)) }
	srv, err := server.New(ctx, hub, server.Options{
		HLS: hls.Options{
			SegmentDuration: sec(cfg.Server.SegmentDuration),
			PartDuration:    sec(cfg.Server.PartDuration),
			Segments:        cfg.Server.Segments,
		},
		CORSOrigins: cfg.Server.CrossOriginDomains,
		Web:         web,
	})
	if err != nil {
		return err
	}
	servers := httpServers(cfg.Server, srv)
	errc := make(chan error, len(servers))
	for _, hs := range servers {
		go func() {
			var err error
			if hs.TLSConfig != nil {
				err = hs.ListenAndServeTLS(cfg.Server.CertFile, cfg.Server.KeyFile)
			} else {
				err = hs.ListenAndServe()
			}
			errc <- err
		}()
		log.Printf("listening on %s (%s)", hs.Addr, map[bool]string{true: "https", false: "http"}[hs.TLSConfig != nil])
	}
	log.Printf("%d stream(s)", len(cfg.Streams))

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Print("shutting down")
	cancel()
	shutdownCtx, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	for _, hs := range servers {
		if e := hs.Shutdown(shutdownCtx); e != nil && err == nil {
			err = e
		}
	}
	srv.Wait()
	hub.Wait()
	return err
}

// httpServers returns the HTTP server and, when https_port is set, the
// HTTPS one. With http_server_name the certificate comes from Let's
// Encrypt (TLS-ALPN on the HTTPS port, or HTTP-01 when the HTTP server
// is reachable on port 80).
func httpServers(cfg config.Server, h http.Handler) []*http.Server {
	plain := &http.Server{Addr: cfg.HTTPPort, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	if !cfg.TLS() {
		return []*http.Server{plain}
	}
	secure := &http.Server{Addr: cfg.HTTPSPort, Handler: h, ReadHeaderTimeout: 10 * time.Second, TLSConfig: &tls.Config{}}
	if cfg.CertFile == "" {
		m := &autocert.Manager{
			Prompt:     autocert.AcceptTOS,
			HostPolicy: autocert.HostWhitelist(cfg.ServerNames()...),
			Cache:      autocert.DirCache(cfg.CertCache),
		}
		secure.TLSConfig = m.TLSConfig()
		plain.Handler = m.HTTPHandler(h)
	}
	return []*http.Server{plain, secure}
}

// loadConfig reads -config, or starts with no streams (play by URL only)
// when the default config.json does not exist.
func loadConfig(args []string, stderr io.Writer) (*config.Config, error) {
	fl := flag.NewFlagSet("rtsptohlsll", flag.ContinueOnError)
	fl.SetOutput(stderr)
	path := fl.String("config", "config.json", "path to the config file")
	listen := fl.String("listen", config.DefaultAddr, "HTTP listen address, used without a config file")
	showVersion := fl.Bool("version", false, "print the version and exit")
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, errExit
		}
		return nil, err
	}
	if *showVersion {
		fmt.Println("rtsptohlsll", version)
		return nil, errExit
	}
	log.Printf("rtsptohlsll %s", version)
	explicit := false
	fl.Visit(func(f *flag.Flag) { explicit = explicit || f.Name == "config" })

	cfg, warnings, err := config.Load(*path)
	for _, w := range warnings {
		log.Print(w)
	}
	switch {
	case err == nil:
		return cfg, nil
	case explicit || !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	log.Printf("%s not found, using flags", *path)
	cfg = &config.Config{Server: config.Server{HTTPPort: *listen}}
	return cfg, cfg.Normalize()
}
