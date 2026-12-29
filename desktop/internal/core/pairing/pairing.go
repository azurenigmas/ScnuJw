package pairing

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

const (
	defaultTTL           = 90 * time.Second
	defaultShutdownGrace = 1500 * time.Millisecond
	maxBodyBytes         = 8192
)

// SessionInfo describes an active ephemeral LAN pairing session.
type SessionInfo struct {
	URI       string // scnujw://pair?u=https://<ip>:<port>/pair&fp=<b64url>&n=<hex>&k=<b64url>&v=1
	QRPng     []byte // 256x256 PNG via github.com/skip2/go-qrcode
	LANIP     string
	ExpiresAt time.Time
}

// Config configures a single-use LAN HTTPS pairing server.
type Config struct {
	ExpectedStudentID string
	TTL               time.Duration // default 90s
	ValidateToken     func(ctx context.Context, token string) error
	OnPaired          func(token string)
	OnExpired         func()
}

// Server hosts a single-use ephemeral TLS endpoint that receives a signed Moodle token
// from the Android companion app over the local network.
type Server struct {
	cfg           Config
	nonce         string
	secret        []byte
	expiresAt     time.Time
	shutdownGrace time.Duration

	httpSrv  *http.Server
	listener net.Listener

	paired    atomic.Bool
	expired   atomic.Bool
	closeOnce sync.Once
	doneCh    chan struct{}
}

type pairRequest struct {
	Nonce     string `json:"nonce"`
	StudentID string `json:"student_id"`
	Token     string `json:"token"`
	MAC       string `json:"mac"`
}

// lanIPResolver is overridden in unit tests to avoid firewall prompts on non-loopback binds.
var lanIPResolver = selectLANIPv4

// Start launches an ephemeral ECDSA P-256 HTTPS pairing server on a detected LAN IPv4 address.
func Start(ctx context.Context, cfg Config) (*Server, SessionInfo, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ttl := cfg.TTL
	if ttl <= 0 {
		ttl = defaultTTL
	}

	lanIP, err := lanIPResolver()
	if err != nil {
		return nil, SessionInfo{}, err
	}
	parsedIP := net.ParseIP(lanIP).To4()
	if parsedIP == nil {
		return nil, SessionInfo{}, fmt.Errorf("pairing: invalid IPv4 address %q", lanIP)
	}

	tlsCert, fpB64, err := generateEphemeralCert(parsedIP)
	if err != nil {
		return nil, SessionInfo{}, fmt.Errorf("pairing: generate cert: %w", err)
	}

	nonceBytes := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, nonceBytes); err != nil {
		return nil, SessionInfo{}, fmt.Errorf("pairing: generate nonce: %w", err)
	}
	nonce := hex.EncodeToString(nonceBytes)

	secretBytes := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, secretBytes); err != nil {
		return nil, SessionInfo{}, fmt.Errorf("pairing: generate secret: %w", err)
	}
	secretB64 := base64.RawURLEncoding.EncodeToString(secretBytes)

	rawLn, err := net.Listen("tcp4", net.JoinHostPort(lanIP, "0"))
	if err != nil {
		return nil, SessionInfo{}, fmt.Errorf("pairing: listen: %w", err)
	}
	tcpAddr, ok := rawLn.Addr().(*net.TCPAddr)
	if !ok {
		_ = rawLn.Close()
		return nil, SessionInfo{}, errors.New("pairing: unexpected listener address type")
	}

	tlsCfg := &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{tlsCert},
	}
	tlsLn := tls.NewListener(rawLn, tlsCfg)

	pairURL := fmt.Sprintf("https://%s/pair", net.JoinHostPort(lanIP, strconv.Itoa(tcpAddr.Port)))
	uri := fmt.Sprintf(
		"scnujw://pair?u=%s&fp=%s&n=%s&k=%s&v=1",
		url.QueryEscape(pairURL),
		fpB64,
		nonce,
		secretB64,
	)

	qrPng, err := qrcode.Encode(uri, qrcode.Medium, 256)
	if err != nil {
		_ = tlsLn.Close()
		return nil, SessionInfo{}, fmt.Errorf("pairing: encode qr: %w", err)
	}

	expiresAt := time.Now().Add(ttl)
	srv := &Server{
		cfg:           cfg,
		nonce:         nonce,
		secret:        secretBytes,
		expiresAt:     expiresAt,
		shutdownGrace: defaultShutdownGrace,
		listener:      tlsLn,
		doneCh:        make(chan struct{}),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/pair", srv.handlePair)
	srv.httpSrv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}

	go func() {
		_ = srv.httpSrv.Serve(tlsLn)
	}()

	go srv.watchLifecycle(ctx, ttl)

	info := SessionInfo{
		URI:       uri,
		QRPng:     qrPng,
		LANIP:     lanIP,
		ExpiresAt: expiresAt,
	}
	return srv, info, nil
}

// Close stops the pairing server and releases its network listener.
func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	var closeErr error
	s.closeOnce.Do(func() {
		close(s.doneCh)
		if s.httpSrv != nil {
			closeErr = s.httpSrv.Close()
		} else if s.listener != nil {
			closeErr = s.listener.Close()
		}
	})
	return closeErr
}

func (s *Server) watchLifecycle(ctx context.Context, ttl time.Duration) {
	timer := time.NewTimer(ttl)
	defer timer.Stop()

	select {
	case <-s.doneCh:
		return
	case <-ctx.Done():
		_ = s.Close()
		return
	case <-timer.C:
		if s.paired.Load() {
			return
		}
		if s.expired.CompareAndSwap(false, true) {
			_ = s.Close()
			if s.cfg.OnExpired != nil {
				s.cfg.OnExpired()
			}
		}
	}
}

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "仅支持 POST 请求"})
		return
	}
	if s.paired.Load() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "该二维码已被使用"})
		return
	}
	if s.expired.Load() || time.Now().After(s.expiresAt) {
		writeJSON(w, http.StatusGone, map[string]string{"error": "二维码已过期"})
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求读取失败"})
		return
	}
	if len(body) > maxBodyBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "请求体过大"})
		return
	}

	var req pairRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON 格式无效"})
		return
	}

	// Verify nonce and HMAC-SHA256 in constant time before inspecting student ID.
	if subtle.ConstantTimeCompare([]byte(req.Nonce), []byte(s.nonce)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "校验失败"})
		return
	}
	expectedMAC := ComputeMAC(s.secret, req.Nonce, req.StudentID, req.Token)
	gotMAC, err := hex.DecodeString(strings.TrimSpace(req.MAC))
	if err != nil || !hmac.Equal(gotMAC, expectedMAC) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "签名校验失败"})
		return
	}

	expectedSID := strings.TrimSpace(s.cfg.ExpectedStudentID)
	reqSID := strings.TrimSpace(req.StudentID)
	if expectedSID != "" && subtle.ConstantTimeCompare([]byte(reqSID), []byte(expectedSID)) != 1 {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "学号不匹配"})
		return
	}

	tok := strings.TrimSpace(req.Token)
	if !isValidHexToken(tok) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "密钥格式无效"})
		return
	}

	if s.cfg.ValidateToken != nil {
		if err := s.cfg.ValidateToken(r.Context(), tok); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}

	if !s.paired.CompareAndSwap(false, true) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "该二维码已被使用"})
		return
	}

	if s.cfg.OnPaired != nil {
		s.cfg.OnPaired(tok)
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})

	// Allow HTTP response flush and catch rapid duplicate replays with 409 before closing listener.
	grace := s.shutdownGrace
	go func() {
		if grace > 0 {
			timer := time.NewTimer(grace)
			defer timer.Stop()
			select {
			case <-timer.C:
			case <-s.doneCh:
				return
			}
		}
		_ = s.Close()
	}()
}

// ComputeMAC returns the raw HMAC-SHA256 signature for "v1|<nonce>|<student_id>|<token>".
func ComputeMAC(secret []byte, nonce, studentID, token string) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("v1|"))
	mac.Write([]byte(nonce))
	mac.Write([]byte("|"))
	mac.Write([]byte(studentID))
	mac.Write([]byte("|"))
	mac.Write([]byte(token))
	return mac.Sum(nil)
}

func isValidHexToken(s string) bool {
	if len(s) != 32 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isLower := c >= 'a' && c <= 'f'
		isUpper := c >= 'A' && c <= 'F'
		if !isDigit && !isLower && !isUpper {
			return false
		}
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func generateEphemeralCert(ip net.IP) (tls.Certificate, string, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	now := time.Now()
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName: "ScnuJw LAN Pairing",
		},
		NotBefore:             now.Add(-time.Minute),
		NotAfter:              now.Add(10 * time.Minute),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IPAddresses:           []net.IP{ip},
	}
	certDER, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	sum := sha256.Sum256(certDER)
	fp := base64.RawURLEncoding.EncodeToString(sum[:])
	tlsCert := tls.Certificate{
		Certificate: [][]byte{certDER},
		PrivateKey:  priv,
	}
	return tlsCert, fp, nil
}

// ---------------------------------------------------------------- LAN IPv4 Selection

type ifaceCandidate struct {
	name  string
	flags net.Flags
	ips   []net.IP
}

var virtualAdapterKeywords = []string{
	"vethernet",
	"hyper-v",
	"wsl",
	"vmware",
	"virtualbox",
	"vbox",
	"tailscale",
	"zerotier",
	"clash",
	"meta",
	"mihomo",
	"tun",
	"tap",
	"docker",
	"wireguard",
	"wintun",
}

func selectLANIPv4() (string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", fmt.Errorf("pairing: list interfaces: %w", err)
	}
	candidates := make([]ifaceCandidate, 0, len(ifaces))
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		var ips []net.IP
		for _, a := range addrs {
			switch v := a.(type) {
			case *net.IPNet:
				ips = append(ips, v.IP)
			case *net.IPAddr:
				ips = append(ips, v.IP)
			}
		}
		candidates = append(candidates, ifaceCandidate{
			name:  iface.Name,
			flags: iface.Flags,
			ips:   ips,
		})
	}
	ip, ok := pickBestLANIP(candidates)
	if !ok {
		return "", errors.New("未检测到可用的局域网 IPv4 地址，请确认已连接 Wi-Fi 或校园网")
	}
	return ip, nil
}

func isVirtualAdapter(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	for _, kw := range virtualAdapterKeywords {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

// privateIPv4Priority returns 1 for 192.168.0.0/16, 2 for 10.0.0.0/8,
// 3 for 172.16.0.0/12, or 0 for non-RFC1918 / invalid addresses.
func privateIPv4Priority(ip net.IP) int {
	ip4 := ip.To4()
	if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsUnspecified() || ip4.IsMulticast() {
		return 0
	}
	switch {
	case ip4[0] == 192 && ip4[1] == 168:
		return 1
	case ip4[0] == 10:
		return 2
	case ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31:
		return 3
	default:
		return 0
	}
}

func pickBestLANIP(candidates []ifaceCandidate) (string, bool) {
	bestIP := ""
	bestScore := 100
	for _, c := range candidates {
		if c.flags&net.FlagUp == 0 || c.flags&net.FlagLoopback != 0 {
			continue
		}
		if isVirtualAdapter(c.name) {
			continue
		}
		for _, ip := range c.ips {
			prio := privateIPv4Priority(ip)
			if prio == 0 {
				continue
			}
			score := prio * 10
			low := strings.ToLower(c.name)
			if strings.Contains(low, "wi-fi") || strings.Contains(low, "wlan") || strings.Contains(low, "wireless") {
				score -= 2
			} else if strings.Contains(low, "ethernet") || strings.Contains(low, "以太网") {
				score -= 1
			}
			if score < bestScore {
				bestScore = score
				bestIP = ip.To4().String()
			}
		}
	}
	return bestIP, bestIP != ""
}
