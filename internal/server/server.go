package server

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Config controls optional mock server behavior.
type Config struct {
	RequireSignature bool
	DefaultUF        string
	MaxDistHits      int
}

// Server exposes drop-in SOAP 1.2 SEFAZ webservices, REST diagnostics, and an MCP endpoint.
type Server struct {
	cfg   Config
	store *Store
	mux   *http.ServeMux
}

var (
	reChNFe    = regexp.MustCompile(`<chNFe>\s*(\d{44})\s*</chNFe>`)
	reTpEvento = regexp.MustCompile(`<tpEvento>\s*(\d{6})\s*</tpEvento>`)
	reCNPJ     = regexp.MustCompile(`<CNPJ>\s*(\d{14})\s*</CNPJ>`)
	reCUF      = regexp.MustCompile(`<cUF>\s*(\d{2})\s*</cUF>`)
)

// New builds a configured HTTP server ready to serve locally or inside CI.
func New(cfg Config) *Server {
	if cfg.DefaultUF == "" {
		cfg.DefaultUF = "31"
	}
	if cfg.MaxDistHits <= 0 {
		cfg.MaxDistHits = 20
	}
	s := &Server{cfg: cfg, store: NewStore(), mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Deterministic latency/chaos delay.
	if delayStr := r.Header.Get("X-Mock-Delay-Ms"); delayStr != "" {
		if ms, err := strconv.Atoi(delayStr); err == nil && ms > 0 && ms <= 30000 {
			time.Sleep(time.Duration(ms) * time.Millisecond)
		}
	}
	// Deterministic HTTP status override (e.g. 504 to test SVC/offline fallback).
	if codeStr := r.Header.Get("X-Mock-HTTP-Status"); codeStr != "" {
		if code, err := strconv.Atoi(codeStr); err == nil && code >= 400 && code <= 599 {
			http.Error(w, http.StatusText(code)+" (simulated by sefaz-dropin-mock)", code)
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	// REST diagnostics & helpers
	s.mux.HandleFunc("/health", s.handleHealth)
	s.mux.HandleFunc("/v1/cstats", s.handleCStats)
	s.mux.HandleFunc("/v1/validate", s.handleValidateREST)
	s.mux.HandleFunc("/v1/reset", s.handleReset)

	// MCP JSON-RPC endpoint
	s.mux.HandleFunc("/mcp", s.handleMCP)

	// Drop-in SOAP 1.2 SEFAZ NF-e/NFC-e 4.00 endpoints (case-friendly aliases)
	s.mux.HandleFunc("/ws/NFeStatusServico4", s.handleStatusServico)
	s.mux.HandleFunc("/ws/NFeAutorizacao4", s.handleAutorizacao)
	s.mux.HandleFunc("/ws/NFeConsultaProtocolo4", s.handleConsultaProtocolo)
	s.mux.HandleFunc("/ws/NFeRecepcaoEvento4", s.handleEvento)
	s.mux.HandleFunc("/ws/NFeDistribuicaoDFe", s.handleDistDFe)
}

func (s *Server) ufAndProfile(r *http.Request, body []byte) (string, string) {
	uf := strings.TrimSpace(r.Header.Get("X-Mock-UF"))
	if len(uf) != 2 {
		if m := reCUF.FindSubmatch(body); len(m) == 2 {
			uf = string(m[1])
		} else {
			uf = s.cfg.DefaultUF
		}
	}
	profile := strings.TrimSpace(r.Header.Get("X-Mock-Profile"))
	if profile == "" {
		profile = "sefaz"
	}
	return uf, profile
}

func writeSOAP(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/soap+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":               true,
		"service":          "sefaz-dropin-mock",
		"version":          "1.0.0",
		"tpAmb":            2,
		"documentsStored":  s.store.Count(),
		"requireSignature": s.cfg.RequireSignature,
	})
}

func (s *Server) handleCStats(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"cStats": ListCStats()})
}

func (s *Server) handleValidateREST(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	profile := r.Header.Get("X-Mock-Profile")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(ExtractInfNFeData(raw, s.cfg.RequireSignature, profile))
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	s.store.Reset()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "documentsStored": 0})
}

func (s *Server) handleStatusServico(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	uf, profile := s.ufAndProfile(r, raw)
	cStat := strings.TrimSpace(r.Header.Get("X-Mock-CStat"))
	if cStat == "" {
		cStat = "107"
	}
	writeSOAP(w, statusServicoSOAP(uf, cStat, xMotivoFor(cStat, profile)))
}

func (s *Server) handleAutorizacao(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	uf, profile := s.ufAndProfile(r, raw)

	if forced := strings.TrimSpace(r.Header.Get("X-Mock-CStat")); forced != "" {
		nProt := ""
		if forced == "100" {
			nProt = s.store.NextProtocol(uf)
		}
		writeSOAP(w, autorizacaoSOAP(uf, "", nProt, "", forced, xMotivoFor(forced, profile)))
		return
	}

	vr := ExtractInfNFeData(raw, s.cfg.RequireSignature, profile)
	if !vr.Valid {
		writeSOAP(w, autorizacaoSOAP(uf, vr.ChNFe, "", "", vr.CStat, vr.XMotivo))
		return
	}

	rec, dup, sameDigest := s.store.Authorize(DocRecord{
		ChNFe:  vr.ChNFe,
		DigVal: vr.DigVal,
		Mod:    vr.Mod,
		CUF:    vr.CUF,
		VNF:    vr.VNF,
	})
	if dup {
		code := "539"
		if sameDigest {
			code = "204"
		}
		writeSOAP(w, autorizacaoSOAP(vr.CUF, vr.ChNFe, "", "", code, xMotivoFor(code, profile)))
		return
	}
	writeSOAP(w, autorizacaoSOAP(rec.CUF, rec.ChNFe, rec.NProt, rec.DigVal, "100", xMotivoFor("100", profile)))
}

func (s *Server) handleConsultaProtocolo(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	uf, profile := s.ufAndProfile(r, raw)
	ch := ""
	if m := reChNFe.FindSubmatch(raw); len(m) == 2 {
		ch = string(m[1])
	}
	if forced := strings.TrimSpace(r.Header.Get("X-Mock-CStat")); forced != "" {
		writeSOAP(w, consultaProtocoloSOAP(uf, ch, "", forced, xMotivoFor(forced, profile)))
		return
	}
	rec, ok := s.store.Get(ch)
	if !ok {
		writeSOAP(w, consultaProtocoloSOAP(uf, ch, "", "217", xMotivoFor("217", profile)))
		return
	}
	writeSOAP(w, consultaProtocoloSOAP(rec.CUF, rec.ChNFe, rec.NProt, "100", xMotivoFor("100", profile)))
}

func (s *Server) handleEvento(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	uf, profile := s.ufAndProfile(r, raw)
	ch, tp := "", "110111"
	if m := reChNFe.FindSubmatch(raw); len(m) == 2 {
		ch = string(m[1])
	}
	if m := reTpEvento.FindSubmatch(raw); len(m) == 2 {
		tp = string(m[1])
	}
	if forced := strings.TrimSpace(r.Header.Get("X-Mock-CStat")); forced != "" {
		writeSOAP(w, eventoSOAP(uf, ch, tp, "", forced, xMotivoFor(forced, profile)))
		return
	}
	rec, ok := s.store.RecordEvent(ch, tp)
	if !ok {
		writeSOAP(w, eventoSOAP(uf, ch, tp, "", "217", xMotivoFor("217", profile)))
		return
	}
	writeSOAP(w, eventoSOAP(rec.CUF, rec.ChNFe, tp, s.store.NextProtocol(rec.CUF), "135", xMotivoFor("135", profile)))
}

func (s *Server) handleDistDFe(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	_, profile := s.ufAndProfile(r, raw)
	if forced := strings.TrimSpace(r.Header.Get("X-Mock-CStat")); forced != "" {
		writeSOAP(w, distDFeSOAP(forced, xMotivoFor(forced, profile), "000000000000000"))
		return
	}
	cnpj := "00000000000000"
	if m := reCNPJ.FindSubmatch(raw); len(m) == 2 {
		cnpj = string(m[1])
	}
	hits := s.store.RecordDistHit(cnpj)
	if hits > s.cfg.MaxDistHits {
		writeSOAP(w, distDFeSOAP("656", xMotivoFor("656", profile), "000000000000000"))
		return
	}
	writeSOAP(w, distDFeSOAP("137", xMotivoFor("137", profile), "000000000000000"))
}
