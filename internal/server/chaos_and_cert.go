package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"sync"
	"time"
)

// ChaosRule represents a global runtime chaos override controllable via UI/API
// without injecting HTTP headers into ACBr, NFePHP, or Delphi clients.
type ChaosRule struct {
	Active     bool   `json:"active"`
	HTTPStatus int    `json:"httpStatus,omitempty"`
	CStat      string `json:"cStat,omitempty"`
	Profile    string `json:"profile,omitempty"`
	DelayMs    int    `json:"delayMs,omitempty"`
	Remaining  int    `json:"remaining,omitempty"` // 0 = unlimited while active
}

type chaosState struct {
	mu   sync.Mutex
	rule ChaosRule
}

func (c *chaosState) Set(r ChaosRule) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r.HTTPStatus == 0 && r.CStat == "" && r.DelayMs == 0 && r.Profile == "" {
		r.Active = false
	} else {
		r.Active = true
	}
	c.rule = r
}

func (c *chaosState) Get() ChaosRule {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rule
}

// Consume returns the active rule for this request and decrements Remaining if > 0.
func (c *chaosState) Consume() ChaosRule {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.rule.Active {
		return ChaosRule{}
	}
	r := c.rule
	if c.rule.Remaining > 0 {
		c.rule.Remaining--
		if c.rule.Remaining == 0 {
			c.rule = ChaosRule{}
		}
	}
	return r
}

func (s *Server) handleChaos(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "chaos": s.chaos.Get()})
	case http.MethodPost:
		var rule ChaosRule
		if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "invalid JSON"})
			return
		}
		if rule.DelayMs > 30000 {
			rule.DelayMs = 30000
		}
		s.chaos.Set(rule)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "chaos": s.chaos.Get()})
	case http.MethodDelete:
		s.chaos.Set(ChaosRule{})
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "chaos": s.chaos.Get()})
	default:
		http.Error(w, "GET, POST or DELETE required", http.StatusMethodNotAllowed)
	}
}

// GenerateSelfSignedCert creates an in-memory ECDSA TLS certificate for local HTTPS/mTLS testing.
func GenerateSelfSignedCert() (tls.Certificate, []byte, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "sefaz-simulador-local", Organization: []string{"sefaz-simulador (sem valor fiscal)"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		DNSNames:     []string{"localhost", "127.0.0.1"},
		IsCA:         true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	return tlsCert, certPEM, err
}

func (s *Server) handleTestCert(w http.ResponseWriter, _ *http.Request) {
	if len(s.cfg.TestCertPEM) == 0 {
		http.Error(w, "inicie com -generate-test-cert para disponibilizar o certificado publico de teste", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/x-pem-file")
	w.Header().Set("Content-Disposition", `attachment; filename="sefaz-simulador-test-cert.pem"`)
	_, _ = w.Write(s.cfg.TestCertPEM)
}
