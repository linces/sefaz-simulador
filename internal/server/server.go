package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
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
	StateFile        string
	TestCertPEM      []byte
}

// Server exposes drop-in SOAP 1.2 SEFAZ webservices, REST diagnostics, and an MCP endpoint.
type Server struct {
	cfg   Config
	store *Store
	logs  requestRing
	chaos chaosState
	mux   *http.ServeMux
}

var (
	reChNFe    = regexp.MustCompile(`<chNFe>\s*(\d{44})\s*</chNFe>`)
	reTpEvento = regexp.MustCompile(`<tpEvento>\s*(\d{6})\s*</tpEvento>`)
	reCNPJ     = regexp.MustCompile(`<CNPJ>\s*(\d{14})\s*</CNPJ>`)
	reCUF      = regexp.MustCompile(`<cUF>\s*(\d{2})\s*</cUF>`)
	reIndSinc  = regexp.MustCompile(`<indSinc>\s*([01])\s*</indSinc>`)
	reNRec     = regexp.MustCompile(`<nRec>\s*(\d+)\s*</nRec>`)
	reMod      = regexp.MustCompile(`<mod>\s*(\d{2})\s*</mod>`)
	reSerie    = regexp.MustCompile(`<serie>\s*(\d+)\s*</serie>`)
	reNNFIni   = regexp.MustCompile(`<nNFIni>\s*(\d+)\s*</nNFIni>`)
	reNNFFin   = regexp.MustCompile(`<nNFFin>\s*(\d+)\s*</nNFFin>`)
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
	if cfg.StateFile != "" {
		_ = s.store.LoadFromFile(cfg.StateFile)
	}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	sr := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	var capturedBody string
	if r.Body != nil && r.Method == http.MethodPost && !strings.HasPrefix(r.URL.Path, "/v1/requests") {
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 32<<10))
		capturedBody = string(raw)
		r.Body = io.NopCloser(bytes.NewReader(raw))
	}
	defer func() {
		if !strings.HasPrefix(r.URL.Path, "/v1/requests") && r.URL.Path != "/" {
			entry := newRequestLog(r, sr.status, started)
			entry.ReqBody = capturedBody
			s.logs.Add(entry)
		}
	}()
	// Global runtime chaos override applies ONLY to primary /ws/NFe* routes
	// so /ws/svcan/* and /ws/svcrs/* remain healthy for real failover tests!
	if strings.HasPrefix(r.URL.Path, "/ws/NFe") {
		if rule := s.chaos.Consume(); rule.Active {
			if rule.DelayMs > 0 {
				time.Sleep(time.Duration(rule.DelayMs) * time.Millisecond)
			}
			if rule.HTTPStatus >= 400 && rule.HTTPStatus <= 599 {
				http.Error(sr, http.StatusText(rule.HTTPStatus)+" (global chaos rule)", rule.HTTPStatus)
				return
			}
			if rule.CStat != "" {
				r.Header.Set("X-Mock-CStat", rule.CStat)
			}
			if rule.Profile != "" {
				r.Header.Set("X-Mock-Profile", rule.Profile)
			}
		}
	}
	// Deterministic latency/chaos delay.
	if delayStr := r.Header.Get("X-Mock-Delay-Ms"); delayStr != "" {
		if ms, err := strconv.Atoi(delayStr); err == nil && ms > 0 && ms <= 30000 {
			time.Sleep(time.Duration(ms) * time.Millisecond)
		}
	}
	// Deterministic HTTP status override (e.g. 504 to test SVC/offline fallback).
	if codeStr := r.Header.Get("X-Mock-HTTP-Status"); codeStr != "" {
		if code, err := strconv.Atoi(codeStr); err == nil && code >= 400 && code <= 599 {
			http.Error(sr, http.StatusText(code)+" (simulated by sefaz-simulador)", code)
			return
		}
	}
	s.mux.ServeHTTP(sr, r)
}

func (s *Server) routes() {
	// Minimal sober status page (no frameworks, no external assets)
	s.mux.HandleFunc("/", s.handleStatusPage)

	// REST diagnostics & helpers
	s.mux.HandleFunc("/health", s.handleHealth)
	s.mux.HandleFunc("/v1/cstats", s.handleCStats)
	s.mux.HandleFunc("/v1/validate", s.handleValidateREST)
	s.mux.HandleFunc("/v1/reset", s.handleReset)
	s.mux.HandleFunc("/v1/scenarios/seed", s.handleSeed)
	s.mux.HandleFunc("/v1/requests", s.handleRequests)
	s.mux.HandleFunc("/v1/requests/", s.handleRequestAction)
	s.mux.HandleFunc("/v1/suite/run", s.handleRunSuite)
	s.mux.HandleFunc("/v1/chaos", s.handleChaos)
	s.mux.HandleFunc("/v1/test-cert.pem", s.handleTestCert)

	// MCP JSON-RPC endpoint
	s.mux.HandleFunc("/mcp", s.handleMCP)

	// Drop-in SOAP 1.2 SEFAZ NF-e/NFC-e 4.00 endpoints
	s.mux.HandleFunc("/ws/NFeStatusServico4", s.handleStatusServico)
	s.mux.HandleFunc("/ws/NFeAutorizacao4", s.handleAutorizacao)
	s.mux.HandleFunc("/ws/NFeRetAutorizacao4", s.handleRetAutorizacao)
	s.mux.HandleFunc("/ws/NFeConsultaProtocolo4", s.handleConsultaProtocolo)
	s.mux.HandleFunc("/ws/NFeRecepcaoEvento4", s.handleEvento)
	s.mux.HandleFunc("/ws/NFeInutilizacao4", s.handleInutilizacao)
	s.mux.HandleFunc("/ws/NFeDistribuicaoDFe", s.handleDistDFe)

	// Contingency mirrors (SVC-AN & SVC-RS stay healthy when global chaos hits /ws/NFe*)
	s.mux.HandleFunc("/ws/svcan/NFeStatusServico4", s.handleStatusServico)
	s.mux.HandleFunc("/ws/svcan/NFeAutorizacao4", s.handleAutorizacao)
	s.mux.HandleFunc("/ws/svcrs/NFeStatusServico4", s.handleStatusServico)
	s.mux.HandleFunc("/ws/svcrs/NFeAutorizacao4", s.handleAutorizacao)

	// Drop-in SOAP 1.2 CT-e 4.00 & MDF-e 3.00 + REST NFS-e Nacional
	s.mux.HandleFunc("/ws/CTeStatusServicoV4", s.handleCTeStatus)
	s.mux.HandleFunc("/ws/CTeRecepcaoSincV4", s.handleCTeAutorizacao)
	s.mux.HandleFunc("/ws/MDFeRecepcaoSinc", s.handleMDFeAutorizacao)
	s.mux.HandleFunc("/ws/MDFeRecepcaoEvento", s.handleMDFeEvento)
	s.mux.HandleFunc("/nfse/v1/dps", s.handleNFSeNacional)

	// ANTT (CIOT / Vale-Pedagio), OpenAPI 3.0 & Offline Previews/Downloads
	s.mux.HandleFunc("/antt/v1/ciot", s.handleCIOT)
	s.mux.HandleFunc("/antt/v1/vale-pedagio", s.handleValePedagio)
	s.mux.HandleFunc("/v1/preview/", s.handlePreviewSVG)
	s.mux.HandleFunc("/v1/xml/", s.handleDownloadXML)
	s.mux.HandleFunc("/openapi.json", s.handleOpenAPI)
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
	docs, recs, inuts := s.store.Counts()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":               true,
		"service":          "sefaz-simulador",
		"version":          "2.1.0",
		"tpAmb":            2,
		"documentsStored":  docs,
		"receiptsStored":   recs,
		"inutilizacoes":    inuts,
		"requireSignature": s.cfg.RequireSignature,
	})
}

func (s *Server) handleStatusPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	docs, recs, inuts := s.store.Counts()
	list := s.store.ListDocsSorted()
	var docRows strings.Builder
	for _, d := range list {
		st := "Autorizado"
		if d.Cancelled {
			st = "Cancelado"
		}
		docRows.WriteString(`<tr><td><code>` + xmlEscape(d.Mod) + `</code></td><td><code>` + xmlEscape(d.ChNFe) + `</code></td><td>` + xmlEscape(st) + `</td><td><a href="/v1/xml/` + xmlEscape(d.ChNFe) + `">XML</a> | <a href="/v1/preview/` + xmlEscape(d.ChNFe) + `">SVG</a></td></tr>`)
	}
	docsCard := ""
	if len(list) > 0 {
		docsCard = `<div class="card"><h2>Documentos no simulador</h2><table><thead><tr><th>Mod</th><th>Chave</th><th>Status</th><th>Arquivos</th></tr></thead><tbody>` + docRows.String() + `</tbody></table></div>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, `<!doctype html><html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>sefaz-simulador</title><style>
body{margin:0;background:#0f172a;color:#e2e8f0;font-family:Inter,-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;padding:32px;line-height:1.5}
.wrap{max-width:900px;margin:0 auto}
.card{background:#111827;border:1px solid #1f2937;border-radius:10px;padding:20px;margin-bottom:16px}
h1{margin:0 0 6px;font-size:22px;color:#f8fafc}
h2{margin:0 0 10px;font-size:15px;color:#f8fafc}
p{margin:0 0 12px;color:#94a3b8;font-size:14px}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:12px;margin-top:12px}
.stat{background:#0b1220;border:1px solid #1f2937;border-radius:8px;padding:12px}
.num{font-size:24px;font-weight:700;color:#38bdf8}
.lbl{font-size:12px;color:#94a3b8}
.actions{display:flex;flex-wrap:wrap;gap:8px;margin-top:14px}
button,a.btn{background:#0284c7;color:#fff;border:0;border-radius:6px;padding:8px 14px;font-size:13px;font-weight:600;cursor:pointer;text-decoration:none}
button.sec,a.sec{background:#1e293b;color:#e2e8f0;border:1px solid #334155}
table{width:100%;border-collapse:collapse;font-size:13px}
th,td{text-align:left;padding:8px 6px;border-bottom:1px solid #1f2937}
th{color:#94a3b8;font-weight:600}
code{background:#1e293b;padding:2px 6px;border-radius:4px;color:#e2e8f0;font-size:12px}
a{color:#38bdf8;text-decoration:none}
</style></head><body><div class="wrap">
<div class="card"><h1>sefaz-simulador</h1><p>Simulador local SOAP 1.2 NF-e/NFC-e 4.00, CT-e 4.00, MDF-e 3.00, NFS-e Nacional e ANTT (tpAmb=2, sem valor fiscal, 100% offline).</p>
<div class="grid">
<div class="stat"><div class="num">`+strconv.Itoa(docs)+`</div><div class="lbl">Documentos autorizados</div></div>
<div class="stat"><div class="num">`+strconv.Itoa(recs)+`</div><div class="lbl">Recibos assincronos</div></div>
<div class="stat"><div class="num">`+strconv.Itoa(inuts)+`</div><div class="lbl">Faixas inutilizadas</div></div>
</div>
<div class="actions">
<button type="button" onclick="fetch('/v1/scenarios/seed',{method:'POST'}).then(()=>location.reload())">Gerar 3 exemplos</button>
<button type="button" class="sec" onclick="fetch('/v1/reset',{method:'POST'}).then(()=>location.reload())">Limpar estado</button>
<button type="button" class="sec" onclick="fetch('/v1/chaos',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({httpStatus:504,remaining:3})}).then(()=>location.reload())">Caos: 3x 504</button>
<button type="button" class="sec" onclick="fetch('/v1/chaos',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({cStat:'656',profile:'svrs',remaining:3})}).then(()=>location.reload())">Caos: 3x 656 SVRS</button>
<button type="button" class="sec" onclick="fetch('/v1/chaos',{method:'DELETE'}).then(()=>location.reload())">Restaurar</button>
<a class="btn sec" href="/v1/suite/run">Suíte 12/12</a>
<a class="btn sec" href="/openapi.json">OpenAPI 3.0</a>
<a class="btn sec" href="/v1/requests">Ultimas reqs</a>
<a class="btn sec" href="/v1/cstats">Catalogo cStat</a>
<a class="btn sec" href="/health">Health</a>
</div></div>`+docsCard+`
<div class="card"><h2>Rotas disponiveis</h2><table><thead><tr><th>Metodo</th><th>Rota</th><th>Funcao</th></tr></thead><tbody>
<tr><td>POST</td><td><code>/ws/NFeStatusServico4</code></td><td>Status do servico (107)</td></tr>
<tr><td>POST</td><td><code>/ws/NFeAutorizacao4</code></td><td>Autorizacao sincrona (100/104) ou assincrona indSinc=0 (103)</td></tr>
<tr><td>POST</td><td><code>/ws/NFeRetAutorizacao4</code></td><td>Consulta recibo assincrono (nRec -> 104/100 ou 106)</td></tr>
<tr><td>POST</td><td><code>/ws/NFeConsultaProtocolo4</code></td><td>Consulta por chNFe (100/217)</td></tr>
<tr><td>POST</td><td><code>/ws/NFeRecepcaoEvento4</code></td><td>Cancelamento, eventos e Manifestacao 2102xx (135/217/528)</td></tr>
<tr><td>POST</td><td><code>/ws/NFeInutilizacao4</code></td><td>Inutilizacao de numeracao (102 -> bloqueia com 206)</td></tr>
<tr><td>POST</td><td><code>/ws/NFeDistribuicaoDFe</code></td><td>Distribuicao DFe docZip gzip+base64 (138/137/656)</td></tr>
<tr><td>POST</td><td><code>/ws/CTeRecepcaoSincV4</code></td><td>CT-e 4.00 sincrono (rejeita tpCTe=2 extinto)</td></tr>
<tr><td>POST</td><td><code>/ws/MDFeRecepcaoSinc</code></td><td>MDF-e 3.00 (vincula CT-e e bloqueia cancelamento 528)</td></tr>
<tr><td>POST</td><td><code>/ws/MDFeRecepcaoEvento</code></td><td>Encerramento MDF-e (110112 libera CT-e)</td></tr>
<tr><td>POST</td><td><code>/nfse/v1/dps</code></td><td>NFS-e Nacional SEFIN (DPS JSON -> NFSe)</td></tr>
<tr><td>POST</td><td><code>/antt/v1/ciot</code></td><td>ANTT CIOT (bloqueia frete abaixo do piso minimo)</td></tr>
<tr><td>POST</td><td><code>/antt/v1/vale-pedagio</code></td><td>ANTT Vale-Pedagio (bloqueia pagamento em especie)</td></tr>
<tr><td>POST</td><td><code>/v1/scenarios/seed</code></td><td>Gera 3 documentos de exemplo (NF-e 55, NFC-e 65, CT-e 57)</td></tr>
<tr><td>GET</td><td><code>/v1/preview/{chave}</code></td><td>Preview SVG offline sem valor fiscal</td></tr>
<tr><td>GET</td><td><code>/v1/xml/{chave}</code></td><td>Download do XML nfeProc simulado (tpAmb=2)</td></tr>
<tr><td>GET</td><td><code>/openapi.json</code></td><td>Especificacao OpenAPI 3.0 (Postman/Insomnia/Bruno)</td></tr>
<tr><td>POST</td><td><code>/v1/validate</code></td><td>Validacao REST JSON (NT 2025.002)</td></tr>
<tr><td>GET</td><td><code>/v1/cstats</code></td><td>Catalogo de cStat (sefaz vs svrs)</td></tr>
<tr><td>POST</td><td><code>/mcp</code></td><td>JSON-RPC 2.0 MCP offline</td></tr>
</tbody></table></div></div></body></html>`)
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
	s.maybeSaveState()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "documentsStored": 0})
}

func (s *Server) handleRequestAction(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	rest := strings.TrimPrefix(r.URL.Path, "/v1/requests/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.Error(w, `{"error":"request id required"}`, http.StatusBadRequest)
		return
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}
	entry, ok := s.logs.GetByID(id)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "request not found"})
		return
	}
	if len(parts) == 2 && parts[1] == "replay" && r.Method == http.MethodPost {
		rr := httptest.NewRequest(entry.Method, entry.Path, bytes.NewBufferString(entry.ReqBody))
		if entry.CStatHdr != "" {
			rr.Header.Set("X-Mock-CStat", entry.CStatHdr)
		}
		if entry.Profile != "" {
			rr.Header.Set("X-Mock-Profile", entry.Profile)
		}
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, rr)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":           true,
			"replayedId":   entry.ID,
			"status":       rec.Code,
			"responseBody": rec.Body.String(),
		})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "request": entry})
}

func buildKeyMod11(base43 string) string {
	w, total := 2, 0
	for i := 42; i >= 0; i-- {
		total += int(base43[i]-'0') * w
		w++
		if w > 9 {
			w = 2
		}
	}
	mod := total % 11
	dv := 0
	if mod >= 2 {
		dv = 11 - mod
	}
	return base43 + strconv.Itoa(dv)
}

func (s *Server) handleSeed(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	seeds := []DocRecord{
		{ChNFe: buildKeyMod11("3126121234567800019555001000001001100001001"), Mod: "55", CUF: "31", VNF: 249.90, DigVal: "seed-nfe-55"},
		{ChNFe: buildKeyMod11("3126121234567800019565001000001002100001002"), Mod: "65", CUF: "31", VNF: 42.50, DigVal: "seed-nfce-65"},
		{ChNFe: buildKeyMod11("3126121234567800019557001000001003100001003"), Mod: "57", CUF: "31", VNF: 1850.00, DigVal: "seed-cte-57"},
	}
	var seeded []string
	for _, d := range seeds {
		rec, _, _ := s.store.Authorize(d)
		seeded = append(seeded, rec.ChNFe)
	}
	s.maybeSaveState()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "seeded": seeded, "documentsStored": s.store.Count()})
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

	// Reject numbering inside a previously voided range (cStat 206).
	if len(vr.ChNFe) == 44 {
		cnpj := vr.ChNFe[6:20]
		mod := vr.ChNFe[20:22]
		serie := strings.TrimLeft(vr.ChNFe[22:25], "0")
		if serie == "" {
			serie = "0"
		}
		if num, err := strconv.Atoi(vr.ChNFe[25:34]); err == nil && s.store.IsInutilizado(vr.CUF, cnpj, mod, serie, num) {
			writeSOAP(w, autorizacaoSOAP(vr.CUF, vr.ChNFe, "", "", "206", xMotivoFor("206", profile)))
			return
		}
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

	// Asynchronous mode (indSinc=0): issue nRec and wait for NFeRetAutorizacao4 polling.
	if m := reIndSinc.FindSubmatch(raw); len(m) == 2 && string(m[1]) == "0" {
		receipt := s.store.SaveReceipt(ReceiptRecord{
			CUF:     rec.CUF,
			ChNFe:   rec.ChNFe,
			NProt:   rec.NProt,
			DigVal:  rec.DigVal,
			CStat:   "100",
			XMotivo: xMotivoFor("100", profile),
		})
		writeSOAP(w, retAutorizacaoAsyncSOAP(rec.CUF, receipt.NRec))
		return
	}

	writeSOAP(w, autorizacaoSOAP(rec.CUF, rec.ChNFe, rec.NProt, rec.DigVal, "100", xMotivoFor("100", profile)))
	s.maybeSaveState()
}

func (s *Server) handleRetAutorizacao(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	uf, profile := s.ufAndProfile(r, raw)
	nRec := ""
	if m := reNRec.FindSubmatch(raw); len(m) == 2 {
		nRec = string(m[1])
	}
	if forced := strings.TrimSpace(r.Header.Get("X-Mock-CStat")); forced != "" {
		writeSOAP(w, retAutorizacaoPollSOAP(uf, nRec, "", "", "", forced, xMotivoFor(forced, profile)))
		return
	}
	rec, ok := s.store.GetReceipt(nRec)
	if !ok {
		writeSOAP(w, retAutorizacaoPollSOAP(uf, nRec, "", "", "", "106", xMotivoFor("106", profile)))
		return
	}
	writeSOAP(w, retAutorizacaoPollSOAP(rec.CUF, rec.NRec, rec.ChNFe, rec.NProt, rec.DigVal, rec.CStat, rec.XMotivo))
}

func (s *Server) handleInutilizacao(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	uf, profile := s.ufAndProfile(r, raw)
	cnpj, mod, serie, nIniStr, nFinStr := "", "55", "1", "1", "1"
	if m := reCNPJ.FindSubmatch(raw); len(m) == 2 {
		cnpj = string(m[1])
	}
	if m := reMod.FindSubmatch(raw); len(m) == 2 {
		mod = string(m[1])
	}
	if m := reSerie.FindSubmatch(raw); len(m) == 2 {
		serie = strings.TrimLeft(string(m[1]), "0")
		if serie == "" {
			serie = "0"
		}
	}
	if m := reNNFIni.FindSubmatch(raw); len(m) == 2 {
		nIniStr = string(m[1])
	}
	if m := reNNFFin.FindSubmatch(raw); len(m) == 2 {
		nFinStr = string(m[1])
	}
	if forced := strings.TrimSpace(r.Header.Get("X-Mock-CStat")); forced != "" {
		writeSOAP(w, inutilizacaoSOAP(uf, cnpj, mod, serie, nIniStr, nFinStr, "", forced, xMotivoFor(forced, profile)))
		return
	}
	nIni, _ := strconv.Atoi(nIniStr)
	nFin, _ := strconv.Atoi(nFinStr)
	if nIni <= 0 || nFin < nIni {
		writeSOAP(w, inutilizacaoSOAP(uf, cnpj, mod, serie, nIniStr, nFinStr, "", "215", xMotivoFor("215", profile)))
		return
	}
	rec := s.store.SaveInut(InutRecord{CUF: uf, CNPJ: cnpj, Mod: mod, Serie: serie, NIni: nIni, NFin: nFin})
	writeSOAP(w, inutilizacaoSOAP(uf, cnpj, mod, serie, nIniStr, nFinStr, rec.NProt, "102", xMotivoFor("102", profile)))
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
	} else if m := reChCTe.FindSubmatch(raw); len(m) == 2 {
		ch = string(m[1])
	}
	if m := reTpEvento.FindSubmatch(raw); len(m) == 2 {
		tp = string(m[1])
	}
	if forced := strings.TrimSpace(r.Header.Get("X-Mock-CStat")); forced != "" {
		writeSOAP(w, eventoSOAP(uf, ch, tp, "", forced, xMotivoFor(forced, profile)))
		return
	}
	if (tp == "110111" || tp == "110112") && s.store.HasActiveMDFeForCTe(ch) {
		writeSOAP(w, eventoSOAP(uf, ch, tp, "", "528", "Rejeicao: Cancelamento negado pois ha MDF-e ativo vinculado ao CT-e"))
		return
	}
	// Manifestacao do Destinatario (210200/210210/210220/210240) and EPEC (110140)
	// apply even when the document was not previously emitted in the local store.
	if tp == "210200" || tp == "210210" || tp == "210220" || tp == "210240" || tp == "110140" {
		_, _ = s.store.RecordEvent(ch, tp)
		label := "Manifestacao do Destinatario"
		if tp == "110140" {
			label = "EPEC Contingencia"
		}
		writeSOAP(w, eventoSOAP(uf, ch, tp, s.store.NextProtocol(uf), "135", "Evento registrado e vinculado a NF-e ("+label+")"))
		s.maybeSaveState()
		return
	}
	rec, ok := s.store.RecordEvent(ch, tp)
	if !ok {
		writeSOAP(w, eventoSOAP(uf, ch, tp, "", "217", xMotivoFor("217", profile)))
		return
	}
	writeSOAP(w, eventoSOAP(rec.CUF, rec.ChNFe, tp, s.store.NextProtocol(rec.CUF), "135", xMotivoFor("135", profile)))
	s.maybeSaveState()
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
	ultNSU := parseUltNSU(raw)
	writeSOAP(w, s.distDFeWithDocsSOAP(ultNSU, profile))
}
