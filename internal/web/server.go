// Package web serves the local dashboard on the loopback interface.
//
// The server binds only to 127.0.0.1, accepts only its own Host and Origin,
// and serves embedded assets and a small JSON API. It reads reports through
// the loader that the command passes in, the same one the terminal UI uses,
// so both views share the GitHub client's in-memory snapshots. It keeps no
// report cache of its own and never sends credentials or raw API rows to the
// browser. It writes no logs.
package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/am3thyzt/gh-actions-cost/internal/usage"
)

// loopback is the only address the server listens on.
const loopback = "127.0.0.1"

// Data is one monthly report prepared for display.
type Data struct {
	Report *usage.Report
	// Target is the local budget target, or nil when none is set.
	Target *usage.Decimal
	// FetchedAt is when the report was last read from GitHub.
	FetchedAt time.Time
	// Stale is true when the latest read failed and Report is an earlier
	// read of the same month. StaleErr is that failure.
	Stale    bool
	StaleErr error
}

// Config holds what the server needs from the command.
type Config struct {
	// Lang is the startup language, "en" or "ja". The page can switch
	// languages without saving settings.
	Lang string
	// Period is the month the page shows first.
	Period usage.Period
	// Now returns the current time. Nil means time.Now.
	Now func() time.Time
	// Load reads the report for a month. refresh asks for a new read even
	// if a recent one is cached. Load must return an error rather than an
	// empty report when the month could not be read.
	Load func(ctx context.Context, p usage.Period, refresh bool) (Data, error)
	// BillingURL is the GitHub Billing page the dashboard links to.
	BillingURL string
}

// PortError reports that the requested port could not be opened. The server
// never falls back to another port.
type PortError struct {
	Port int
	Err  error
}

func (e *PortError) Error() string {
	return fmt.Sprintf("cannot listen on %s:%d: %v; choose another port with --port, or use --port 0 to let the OS choose", loopback, e.Port, e.Err)
}

func (e *PortError) Unwrap() error { return e.Err }

// Listen opens a TCP listener on 127.0.0.1. Port 0 lets the OS choose a free
// port. The listener is passed straight to the server, so no other process
// can take the port between checking and binding it.
func Listen(port int) (net.Listener, error) {
	if port < 0 || port > 65535 {
		return nil, fmt.Errorf("web: invalid port %d", port)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(loopback, strconv.Itoa(port)))
	if err != nil {
		if port == 0 {
			return nil, fmt.Errorf("web: cannot listen on %s: %w", loopback, err)
		}
		return nil, &PortError{Port: port, Err: err}
	}
	return ln, nil
}

// Server is a running dashboard server.
type Server struct {
	cfg  Config
	srv  *http.Server
	url  string
	port int
	// cancel ends the context of every request, so reads in progress stop.
	cancel context.CancelFunc
	done   chan struct{}
	err    error // the serve error other than http.ErrServerClosed
}

// Serve starts serving on ln, which must listen on 127.0.0.1. It returns at
// once; call Shutdown to stop.
func Serve(cfg Config, ln net.Listener) (*Server, error) {
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok || !addr.IP.Equal(net.ParseIP(loopback)) {
		return nil, errors.New("web: the listener must be on 127.0.0.1")
	}
	if cfg.Load == nil {
		return nil, errors.New("web: a report loader is required")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	h, err := newHandler(cfg, addr.Port)
	if err != nil {
		return nil, err
	}
	base, cancel := context.WithCancel(context.Background())
	s := &Server{
		cfg:    cfg,
		url:    fmt.Sprintf("http://%s:%d/", loopback, addr.Port),
		port:   addr.Port,
		cancel: cancel,
		done:   make(chan struct{}),
		srv: &http.Server{
			Handler:           h,
			BaseContext:       func(net.Listener) context.Context { return base },
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       30 * time.Second,
			IdleTimeout:       2 * time.Minute,
			MaxHeaderBytes:    16 << 10,
			// Keep server diagnostics off the terminal, which the TUI may
			// own.
			ErrorLog: log.New(io.Discard, "", 0),
		},
	}
	go func() {
		defer close(s.done)
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.err = err
		}
	}()
	return s, nil
}

// URL returns the dashboard address, such as "http://127.0.0.1:9876/".
func (s *Server) URL() string { return s.url }

// Port returns the port the server listens on.
func (s *Server) Port() int { return s.port }

// Done is closed when the server has stopped serving.
func (s *Server) Done() <-chan struct{} { return s.done }

// Err returns the error that stopped the server, or nil after Shutdown. It
// is meaningful once Done is closed.
func (s *Server) Err() error {
	select {
	case <-s.done:
		return s.err
	default:
		return nil
	}
}

// Shutdown stops accepting connections, cancels reads in progress, waits for
// requests to finish and releases the port. If ctx ends first, the remaining
// connections are closed.
func (s *Server) Shutdown(ctx context.Context) error {
	s.cancel()
	err := s.srv.Shutdown(ctx)
	if err != nil {
		_ = s.srv.Close()
	}
	<-s.done
	if err == nil {
		err = s.err
	}
	return err
}

// Dashboard starts a server on first use and reuses it afterwards. It is
// safe for concurrent use.
type Dashboard struct {
	cfg  Config
	port int

	mu     sync.Mutex
	srv    *Server
	closed bool
}

// NewDashboard returns a dashboard that listens on port when started. Port 0
// lets the OS choose. No port is opened until Start.
func NewDashboard(cfg Config, port int) *Dashboard {
	return &Dashboard{cfg: cfg, port: port}
}

// ErrClosed is returned by Start after Close.
var ErrClosed = errors.New("web: the dashboard has been shut down")

// Start starts the server if it is not running and returns its URL. A
// failed start opens nothing, so a later Start can try again.
func (d *Dashboard) Start() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return "", ErrClosed
	}
	if d.srv != nil {
		return d.srv.URL(), nil
	}
	ln, err := Listen(d.port)
	if err != nil {
		return "", err
	}
	srv, err := Serve(d.cfg, ln)
	if err != nil {
		_ = ln.Close()
		return "", err
	}
	d.srv = srv
	return srv.URL(), nil
}

// Done is closed when a started server stops serving on its own, for
// example because its listener failed. It is nil, and so never ready, until
// Start succeeds. Err then says why.
func (d *Dashboard) Done() <-chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.srv == nil {
		return nil
	}
	return d.srv.Done()
}

// Err returns the error that stopped a started server, or nil.
func (d *Dashboard) Err() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.srv == nil {
		return nil
	}
	return d.srv.Err()
}

// Running reports whether the server has been started and not shut down.
func (d *Dashboard) Running() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.srv != nil
}

// Close shuts the server down, if it was started, and releases the port.
// Later Start calls fail with ErrClosed.
func (d *Dashboard) Close(ctx context.Context) error {
	d.mu.Lock()
	srv := d.srv
	d.srv, d.closed = nil, true
	d.mu.Unlock()
	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}
