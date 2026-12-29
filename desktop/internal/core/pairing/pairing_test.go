package pairing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image/png"
	"net"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

type parsedURI struct {
	URL         string
	Fingerprint []byte
	Nonce       string
	Secret      []byte
	Version     string
}

func parseSessionURI(t *testing.T, raw string) parsedURI {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse uri %q: %v", raw, err)
	}
	if u.Scheme != "scnujw" || u.Host != "pair" {
		t.Fatalf("unexpected scheme/host: %s://%s", u.Scheme, u.Host)
	}
	q := u.Query()
	fp, err := base64.RawURLEncoding.DecodeString(q.Get("fp"))
	if err != nil || len(fp) != 32 {
		t.Fatalf("invalid fp: len=%d err=%v", len(fp), err)
	}
	secret, err := base64.RawURLEncoding.DecodeString(q.Get("k"))
	if err != nil || len(secret) != 32 {
		t.Fatalf("invalid secret: len=%d err=%v", len(secret), err)
	}
	return parsedURI{
		URL:         q.Get("u"),
		Fingerprint: fp,
		Nonce:       q.Get("n"),
		Secret:      secret,
		Version:     q.Get("v"),
	}
}

func newPinnedTLSClient(expectedFP []byte) *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion:         tls.VersionTLS12,
				InsecureSkipVerify: true, // Verified manually via SHA-256 leaf cert pin below.
				VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
					if len(rawCerts) == 0 {
						return errors.New("no peer certificate")
					}
					sum := sha256.Sum256(rawCerts[0])
					if subtle.ConstantTimeCompare(sum[:], expectedFP) != 1 {
						return errors.New("certificate fingerprint mismatch")
					}
					return nil
				},
			},
		},
	}
}

func postPair(t *testing.T, client *http.Client, endpoint string, req pairRequest) *http.Response {
	t.Helper()
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal pairRequest: %v", err)
	}
	resp, err := client.Post(endpoint, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("POST %s: %v", endpoint, err)
	}
	return resp
}

func useLoopbackForTest(t *testing.T) {
	t.Helper()
	orig := lanIPResolver
	lanIPResolver = func() (string, error) { return "127.0.0.1", nil }
	t.Cleanup(func() { lanIPResolver = orig })
}

func TestPairingValidAndReplay(t *testing.T) {
	useLoopbackForTest(t)

	const validToken = "0123456789abcdef0123456789abcdef"
	var pairedToken atomic.Value
	var validatedCount atomic.Int32

	srv, info, err := Start(context.Background(), Config{
		ExpectedStudentID: "20240001",
		TTL:               30 * time.Second,
		ValidateToken: func(ctx context.Context, tok string) error {
			validatedCount.Add(1)
			if tok != validToken {
				return errors.New("invalid token")
			}
			return nil
		},
		OnPaired: func(tok string) {
			pairedToken.Store(tok)
		},
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	// Verify QR PNG decodes cleanly to 256x256.
	img, err := png.Decode(bytes.NewReader(info.QRPng))
	if err != nil {
		t.Fatalf("decode QRPng: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 256 || b.Dy() != 256 {
		t.Fatalf("QRPng bounds = %dx%d, want 256x256", b.Dx(), b.Dy())
	}

	p := parseSessionURI(t, info.URI)
	if p.Version != "1" {
		t.Fatalf("version = %q, want 1", p.Version)
	}
	if len(p.Nonce) != 32 {
		t.Fatalf("nonce len = %d, want 32 hex chars", len(p.Nonce))
	}

	client := newPinnedTLSClient(p.Fingerprint)
	macHex := hex.EncodeToString(ComputeMAC(p.Secret, p.Nonce, "20240001", validToken))
	req := pairRequest{
		Nonce:     p.Nonce,
		StudentID: "20240001",
		Token:     validToken,
		MAC:       macHex,
	}

	resp := postPair(t, client, p.URL, req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid pair status = %d, want 200", resp.StatusCode)
	}
	if got, _ := pairedToken.Load().(string); got != validToken {
		t.Fatalf("OnPaired token = %q, want %q", got, validToken)
	}
	if validatedCount.Load() != 1 {
		t.Fatalf("ValidateToken calls = %d, want 1", validatedCount.Load())
	}

	// Second call (replay) must return 409 Conflict.
	resp2 := postPair(t, client, p.URL, req)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusConflict {
		t.Fatalf("replay status = %d, want 409", resp2.StatusCode)
	}
}

func TestPairingRejectsBadMACAndWrongStudentIDAndInvalidToken(t *testing.T) {
	useLoopbackForTest(t)

	const validToken = "abcdef0123456789abcdef0123456789"
	var paired atomic.Bool

	srv, info, err := Start(context.Background(), Config{
		ExpectedStudentID: "20240001",
		TTL:               30 * time.Second,
		ValidateToken: func(ctx context.Context, tok string) error {
			if tok != validToken {
				return errors.New("token rejected by moodle")
			}
			return nil
		},
		OnPaired: func(tok string) { paired.Store(true) },
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	p := parseSessionURI(t, info.URI)
	client := newPinnedTLSClient(p.Fingerprint)

	// 1. Wrong HMAC -> 401
	resp := postPair(t, client, p.URL, pairRequest{
		Nonce:     p.Nonce,
		StudentID: "20240001",
		Token:     validToken,
		MAC:       "deadbeef",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong MAC status = %d, want 401", resp.StatusCode)
	}

	// 2. Wrong nonce -> 401
	badNonce := "00000000000000000000000000000000"
	resp = postPair(t, client, p.URL, pairRequest{
		Nonce:     badNonce,
		StudentID: "20240001",
		Token:     validToken,
		MAC:       hex.EncodeToString(ComputeMAC(p.Secret, badNonce, "20240001", validToken)),
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong nonce status = %d, want 401", resp.StatusCode)
	}

	// 3. Wrong student_id -> 403 (does not consume session)
	resp = postPair(t, client, p.URL, pairRequest{
		Nonce:     p.Nonce,
		StudentID: "20249999",
		Token:     validToken,
		MAC:       hex.EncodeToString(ComputeMAC(p.Secret, p.Nonce, "20249999", validToken)),
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong student_id status = %d, want 403", resp.StatusCode)
	}

	// 4. Non-32-hex token -> 400
	resp = postPair(t, client, p.URL, pairRequest{
		Nonce:     p.Nonce,
		StudentID: "20240001",
		Token:     "not-a-32-hex-token",
		MAC:       hex.EncodeToString(ComputeMAC(p.Secret, p.Nonce, "20240001", "not-a-32-hex-token")),
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed token status = %d, want 400", resp.StatusCode)
	}

	// 5. 32-hex token failing ValidateToken -> 400
	otherHex := "11111111111111111111111111111111"
	resp = postPair(t, client, p.URL, pairRequest{
		Nonce:     p.Nonce,
		StudentID: "20240001",
		Token:     otherHex,
		MAC:       hex.EncodeToString(ComputeMAC(p.Secret, p.Nonce, "20240001", otherHex)),
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("ValidateToken fail status = %d, want 400", resp.StatusCode)
	}
	if paired.Load() {
		t.Fatal("OnPaired must not fire on failed attempts")
	}

	// 6. Session still usable for valid attempt afterwards -> 200
	resp = postPair(t, client, p.URL, pairRequest{
		Nonce:     p.Nonce,
		StudentID: "20240001",
		Token:     validToken,
		MAC:       hex.EncodeToString(ComputeMAC(p.Secret, p.Nonce, "20240001", validToken)),
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !paired.Load() {
		t.Fatalf("expected subsequent valid pair to succeed, status=%d paired=%v", resp.StatusCode, paired.Load())
	}
}

func TestPairingExpiry(t *testing.T) {
	useLoopbackForTest(t)

	expiredCh := make(chan struct{}, 1)
	srv, info, err := Start(context.Background(), Config{
		ExpectedStudentID: "20240001",
		TTL:               80 * time.Millisecond,
		OnExpired: func() {
			expiredCh <- struct{}{}
		},
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	select {
	case <-expiredCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected OnExpired callback to fire after TTL")
	}

	// Subsequent connection should fail because listener is closed.
	p := parseSessionURI(t, info.URI)
	client := newPinnedTLSClient(p.Fingerprint)
	_, err = client.Post(p.URL, "application/json", bytes.NewReader([]byte(`{}`)))
	if err == nil {
		t.Fatal("expected request after expiry to fail")
	}
}

func TestPickBestLANIP(t *testing.T) {
	up := net.FlagUp
	cases := []struct {
		name       string
		candidates []ifaceCandidate
		wantIP     string
		wantOK     bool
	}{
		{
			name: "skips virtual and prefers wifi 192.168 over 10.x",
			candidates: []ifaceCandidate{
				{name: "Loopback", flags: up | net.FlagLoopback, ips: []net.IP{net.ParseIP("127.0.0.1")}},
				{name: "vEthernet (WSL)", flags: up, ips: []net.IP{net.ParseIP("172.24.16.1")}},
				{name: "Clash Meta TUN", flags: up, ips: []net.IP{net.ParseIP("198.18.0.1")}},
				{name: "Tailscale", flags: up, ips: []net.IP{net.ParseIP("100.64.0.1")}},
				{name: "VMware Network Adapter VMnet8", flags: up, ips: []net.IP{net.ParseIP("192.168.80.1")}},
				{name: "ZeroTier One", flags: up, ips: []net.IP{net.ParseIP("10.147.20.5")}},
				{name: "Ethernet", flags: up, ips: []net.IP{net.ParseIP("10.20.30.40")}},
				{name: "Wi-Fi", flags: up, ips: []net.IP{net.ParseIP("192.168.1.42")}},
			},
			wantIP: "192.168.1.42",
			wantOK: true,
		},
		{
			name: "campus 10.x wifi selected when no 192.168",
			candidates: []ifaceCandidate{
				{name: "LinkLocal", flags: up, ips: []net.IP{net.ParseIP("169.254.10.20")}},
				{name: "PublicNIC", flags: up, ips: []net.IP{net.ParseIP("8.8.8.8")}},
				{name: "WLAN", flags: up, ips: []net.IP{net.ParseIP("10.12.34.56")}},
			},
			wantIP: "10.12.34.56",
			wantOK: true,
		},
		{
			name: "172.16-31 private accepted and 172.32 rejected",
			candidates: []ifaceCandidate{
				{name: "NIC1", flags: up, ips: []net.IP{net.ParseIP("172.32.0.5")}},
				{name: "NIC2", flags: up, ips: []net.IP{net.ParseIP("172.16.5.9")}},
			},
			wantIP: "172.16.5.9",
			wantOK: true,
		},
		{
			name: "down and virtual adapters only returns false",
			candidates: []ifaceCandidate{
				{name: "Wi-Fi", flags: 0, ips: []net.IP{net.ParseIP("192.168.1.5")}},
				{name: "docker0", flags: up, ips: []net.IP{net.ParseIP("172.17.0.1")}},
				{name: "Hyper-V Virtual Switch", flags: up, ips: []net.IP{net.ParseIP("192.168.100.1")}},
			},
			wantIP: "",
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := pickBestLANIP(tc.candidates)
			if ok != tc.wantOK || got != tc.wantIP {
				t.Fatalf("pickBestLANIP = (%q, %v), want (%q, %v)", got, ok, tc.wantIP, tc.wantOK)
			}
		})
	}
}
