package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func (s *Server) handleCIOT(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"POST required"}`, http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		RNTRC       string  `json:"rntrc"`
		ValorFrete  float64 `json:"valorFrete"`
		PisoMinimo  float64 `json:"pisoMinimo"`
		CNPJ        string  `json:"cnpj"`
		Contratante string  `json:"contratante"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "codigo": "ANTT-001", "mensagem": "JSON CIOT invalido"})
		return
	}
	if body.PisoMinimo > 0 && body.ValorFrete < body.PisoMinimo {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":       false,
			"codigo":   "ANTT-PISO",
			"mensagem": fmt.Sprintf("Valor do frete (%.2f) abaixo do piso minimo ANTT (%.2f).", body.ValorFrete, body.PisoMinimo),
		})
		return
	}
	id := s.store.NextProtocol("00")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":       true,
		"ciot":     id[:12],
		"rntrc":    body.RNTRC,
		"situacao": "ATIVO",
		"aviso":    "SIMULACAO SEM VALOR FISCAL OU REGULATORIO",
	})
}

func (s *Server) handleValePedagio(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"POST required"}`, http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Valor          float64 `json:"valor"`
		FormaPagamento string  `json:"formaPagamento"`
		Fornecedor     string  `json:"fornecedor"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "codigo": "VP-001", "mensagem": "JSON Vale-Pedagio invalido"})
		return
	}
	fp := strings.ToLower(strings.TrimSpace(body.FormaPagamento))
	if fp == "especie" || fp == "dinheiro" || fp == "cash" {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":       false,
			"codigo":   "VP-ESPECIE",
			"mensagem": "ANTT proibe pagamento de Vale-Pedagio em especie.",
		})
		return
	}
	id := s.store.NextProtocol("00")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":          true,
		"comprovante": "VP" + id,
		"valor":       body.Valor,
		"situacao":    "DISPONIVEL",
		"aviso":       "SIMULACAO SEM VALOR FISCAL OU REGULATORIO",
	})
}

func (s *Server) handlePreviewSVG(w http.ResponseWriter, r *http.Request) {
	ch := strings.TrimPrefix(r.URL.Path, "/v1/preview/")
	ch = strings.TrimSpace(ch)
	if len(ch) != 44 {
		http.Error(w, "informe uma chave de 44 digitos em /v1/preview/{chave}", http.StatusBadRequest)
		return
	}
	rec, ok := s.store.Get(ch)
	if !ok {
		http.Error(w, "documento nao encontrado no simulador", http.StatusNotFound)
		return
	}
	status := "AUTORIZADO"
	if rec.Cancelled {
		status = "CANCELADO"
	}
	var svg string
	if rec.Mod == "65" {
		// NFC-e thermal receipt layout (80mm bobina style)
		svg = fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="320" height="390" viewBox="0 0 320 390">
  <rect width="320" height="390" fill="#fefce8" stroke="#0f172a" stroke-width="1.5" stroke-dasharray="4 2"/>
  <rect x="0" y="0" width="320" height="42" fill="#0f172a"/>
  <text x="160" y="26" text-anchor="middle" fill="#f8fafc" font-family="monospace" font-size="13" font-weight="bold">NFC-e BOBINA 80mm (MOD 65)</text>
  <text x="160" y="72" text-anchor="middle" fill="#b91c1c" font-family="monospace" font-size="12" font-weight="bold">SIMULACAO — SEM VALOR FISCAL</text>
  <line x1="16" y1="88" x2="304" y2="88" stroke="#94a3b8" stroke-dasharray="3 2"/>
  <text x="16" y="114" fill="#334155" font-family="monospace" font-size="11">AMBIENTE: 2 (HOMOLOGACAO)</text>
  <text x="16" y="136" fill="#334155" font-family="monospace" font-size="11">UF: %s   STATUS: %s</text>
  <text x="16" y="164" fill="#0f172a" font-family="monospace" font-size="14" font-weight="bold">TOTAL: R$ %.2f</text>
  <line x1="16" y1="184" x2="304" y2="184" stroke="#94a3b8" stroke-dasharray="3 2"/>
  <text x="160" y="210" text-anchor="middle" fill="#334155" font-family="monospace" font-size="10">CHAVE DE ACESSO:</text>
  <text x="160" y="230" text-anchor="middle" fill="#0f172a" font-family="monospace" font-size="9">%s</text>
  <text x="160" y="256" text-anchor="middle" fill="#334155" font-family="monospace" font-size="10">PROT: %s</text>
  <rect x="110" y="274" width="100" height="72" fill="#ffffff" stroke="#0f172a" stroke-width="1"/>
  <text x="160" y="314" text-anchor="middle" fill="#475569" font-family="monospace" font-size="10">QR-CODE v3</text>
  <text x="160" y="370" text-anchor="middle" fill="#64748b" font-family="monospace" font-size="9">github.com/linces/sefaz-simulador</text>
</svg>`, xmlEscape(rec.CUF), status, rec.VNF, xmlEscape(rec.ChNFe), xmlEscape(rec.NProt))
	} else {
		svg = fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="680" height="290" viewBox="0 0 680 290">
  <rect width="680" height="290" fill="#ffffff" stroke="#0f172a" stroke-width="2"/>
  <rect x="0" y="0" width="680" height="44" fill="#0f172a"/>
  <text x="20" y="28" fill="#f8fafc" font-family="monospace" font-size="16" font-weight="bold">SIMULADOR SEFAZ — PREVIEW DE DOCUMENTO (MOD %s)</text>
  <text x="20" y="78" fill="#334155" font-family="monospace" font-size="12">CHAVE DE ACESSO:</text>
  <text x="20" y="100" fill="#0f172a" font-family="monospace" font-size="15" font-weight="bold">%s</text>
  <text x="20" y="138" fill="#334155" font-family="monospace" font-size="12">PROTOCOLO: %s    UF: %s    AMBIENTE: 2 (HOMOLOGACAO)</text>
  <text x="20" y="166" fill="#334155" font-family="monospace" font-size="12">VALOR TOTAL (vNF): R$ %.2f    STATUS: %s</text>
  <line x1="20" y1="195" x2="660" y2="195" stroke="#cbd5e1" stroke-width="1"/>
  <text x="340" y="238" text-anchor="middle" fill="#b91c1c" font-family="monospace" font-size="18" font-weight="bold">SIMULACAO — SEM VALOR FISCAL</text>
  <text x="340" y="264" text-anchor="middle" fill="#64748b" font-family="monospace" font-size="11">Gerado offline por github.com/linces/sefaz-simulador</text>
</svg>`, xmlEscape(rec.Mod), xmlEscape(rec.ChNFe), xmlEscape(rec.NProt), xmlEscape(rec.CUF), rec.VNF, status)
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(svg))
}
