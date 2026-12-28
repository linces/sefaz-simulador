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
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="680" height="290" viewBox="0 0 680 290">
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
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(svg))
}
