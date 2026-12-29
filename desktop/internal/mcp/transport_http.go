package mcp

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxHTTPBodyBytes = 64 * 1024 * 1024 // 64 MiB

// HTTPServer wraps a running loopback MCP Streamable HTTP server.
type HTTPServer struct {
	Addr   string
	server *http.Server
	done   chan error
}

// Wait blocks until the HTTP server exits.
func (h *HTTPServer) Wait() error {
	return <-h.done
}

// Close gracefully shuts down the HTTP server.
func (h *HTTPServer) Close(ctx context.Context) error {
	return h.server.Shutdown(ctx)
}

// StartHTTPServer binds and serves MCP over local loopback HTTP (127.0.0.1 / localhost / ::1 only).
// bearerToken must be non-empty.
func (s *Server) StartHTTPServer(ctx context.Context, addr string, bearerToken string) (*HTTPServer, error) {
	if bearerToken == "" {
		return nil, errors.New("bearer token is required for HTTP transport")
	}
	if err := validateLoopbackAddr(addr); err != nil {
		return nil, err
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen %s: %w", addr, err)
	}

	httpSrv := &http.Server{
		Handler:           s.NewHTTPHandler(bearerToken),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	h := &HTTPServer{
		Addr:   ln.Addr().String(),
		server: httpSrv,
		done:   make(chan error, 1),
	}

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutCtx)
	}()

	go func() {
		err := httpSrv.Serve(ln)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		h.done <- err
		close(h.done)
	}()

	return h, nil
}

// ServeHTTP listens on a loopback address and serves MCP JSON-RPC requests on POST /mcp
// until ctx is canceled or the server encounters an error.
func (s *Server) ServeHTTP(ctx context.Context, addr string, bearerToken string) error {
	h, err := s.StartHTTPServer(ctx, addr, bearerToken)
	if err != nil {
		return err
	}
	return h.Wait()
}

// NewHTTPHandler builds an http.Handler implementing local loopback MCP Streamable HTTP.
// Validates Origin (empty or loopback) and Authorization: Bearer <bearerToken>.
func (s *Server) NewHTTPHandler(bearerToken string) http.Handler {
	expectedAuth := "Bearer " + bearerToken
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mcp" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if !isAllowedOrigin(r.Header.Get("Origin")) {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		if bearerToken != "" {
			got := r.Header.Get("Authorization")
			if subtle.ConstantTimeCompare([]byte(got), []byte(expectedAuth)) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="scnujw-mcp"`)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		body, err := io.ReadAll(io.LimitReader(r.Body, maxHTTPBodyBytes+1))
		if err != nil {
			http.Error(w, "failed to read body", http.StatusBadRequest)
			return
		}
		if len(body) > maxHTTPBodyBytes {
			http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
			return
		}

		resp, isNotif := s.HandleMessage(r.Context(), body)
		if isNotif || len(resp) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(resp)
	})
}

func validateLoopbackAddr(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid listen address %q: %w", addr, err)
	}
	if !isLoopbackHost(host) {
		return fmt.Errorf("HTTP MCP transport only allows loopback addresses (got %q)", host)
	}
	return nil
}

func isAllowedOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	return isLoopbackHost(u.Hostname())
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
