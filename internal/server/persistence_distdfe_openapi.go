package server

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var reUltNSU = regexp.MustCompile(`<ultNSU>\s*(\d+)\s*</ultNSU>`)

type persistedState struct {
	Docs       map[string]*DocRecord     `json:"docs"`
	Receipts   map[string]*ReceiptRecord `json:"receipts"`
	Inuts      []InutRecord              `json:"inuts"`
	ActiveMDFe map[string][]string       `json:"activeMDFe"`
}

// SaveToFile writes the current in-memory mock state as a compact JSON snapshot.
func (s *Store) SaveToFile(path string) error {
	if path == "" {
		return nil
	}
	s.mu.RLock()
	snap := persistedState{
		Docs:       s.docs,
		Receipts:   s.receipts,
		Inuts:      s.inuts,
		ActiveMDFe: s.activeMDFe,
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

// LoadFromFile restores state from an optional JSON snapshot if it exists.
func (s *Store) LoadFromFile(path string) error {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var snap persistedState
	if err := json.Unmarshal(data, &snap); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if snap.Docs != nil {
		s.docs = snap.Docs
	}
	if snap.Receipts != nil {
		s.receipts = snap.Receipts
	}
	s.inuts = snap.Inuts
	if snap.ActiveMDFe != nil {
		s.activeMDFe = snap.ActiveMDFe
	}
	return nil
}

// ListDocsSorted returns stored documents deterministically ordered by ReceivedAt.
func (s *Store) ListDocsSorted() []DocRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]DocRecord, 0, len(s.docs))
	for _, r := range s.docs {
		out = append(out, *r)
	}
	// Simple insertion sort by timestamp/key (tiny in-memory sets in mock/CI)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && (out[j].ReceivedAt.Before(out[j-1].ReceivedAt) || (out[j].ReceivedAt.Equal(out[j-1].ReceivedAt) && out[j].ChNFe < out[j-1].ChNFe)); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func gzipBase64(raw []byte) (string, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		return "", err
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func (s *Server) distDFeWithDocsSOAP(ultNSU int, profile string) []byte {
	docs := s.store.ListDocsSorted()
	maxNSU := len(docs)
	if maxNSU == 0 || ultNSU >= maxNSU {
		nsuStr := fmt.Sprintf("%015d", maxNSU)
		return distDFeSOAP("137", xMotivoFor("137", profile), nsuStr)
	}
	var lote strings.Builder
	lastNSU := ultNSU
	limit := ultNSU + 50
	if limit > maxNSU {
		limit = maxNSU
	}
	for i := ultNSU; i < limit; i++ {
		d := docs[i]
		nsu := fmt.Sprintf("%015d", i+1)
		lastNSU = i + 1
		resXML := fmt.Sprintf(`<resNFe xmlns="http://www.portalfiscal.inf.br/nfe" versao="1.01"><chNFe>%s</chNFe><dhEmi>%s</dhEmi><tpNF>1</tpNF><vNF>%.2f</vNF><digVal>%s</digVal><dhRecbto>%s</dhRecbto><nProt>%s</nProt><cSitNFe>1</cSitNFe></resNFe>`,
			xmlEscape(d.ChNFe), nowSEFAZ(), d.VNF, xmlEscape(d.DigVal), nowSEFAZ(), xmlEscape(d.NProt))
		b64, err := gzipBase64([]byte(resXML))
		if err != nil {
			continue
		}
		fmt.Fprintf(&lote, `<docZip NSU="%s" schema="resNFe_v1.01.xsd">%s</docZip>`, nsu, b64)
	}
	inner := fmt.Sprintf(`<retDistDFeInt versao="1.01" xmlns="http://www.portalfiscal.inf.br/nfe">
        <tpAmb>2</tpAmb>
        <verAplic>SEFAZ-SIMULADOR-1.4</verAplic>
        <cStat>138</cStat>
        <xMotivo>Documento(s) localizado(s)</xMotivo>
        <dhResp>%s</dhResp>
        <ultNSU>%015d</ultNSU>
        <maxNSU>%015d</maxNSU>
        <loteDistDFeInt>%s</loteDistDFeInt>
      </retDistDFeInt>`, nowSEFAZ(), lastNSU, maxNSU, lote.String())
	return soapEnvelope("nfeDistDFeInteresseResult", inner)
}

func (s *Server) handleDownloadXML(w http.ResponseWriter, r *http.Request) {
	ch := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/v1/xml/"))
	if len(ch) != 44 {
		http.Error(w, "informe uma chave de 44 digitos em /v1/xml/{chave}", http.StatusBadRequest)
		return
	}
	rec, ok := s.store.Get(ch)
	if !ok {
		http.Error(w, "documento nao encontrado no simulador", http.StatusNotFound)
		return
	}
	cStat, xMot := "100", "Autorizado o uso da NF-e (SIMULACAO - SEM VALOR FISCAL)"
	if rec.Cancelled {
		cStat, xMot = "101", "Cancelamento de NF-e homologado (SIMULACAO - SEM VALOR FISCAL)"
	}
	nfeProc := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<nfeProc versao="4.00" xmlns="http://www.portalfiscal.inf.br/nfe">
  <NFe>
    <infNFe Id="NFe%s" versao="4.00">
      <ide><cUF>%s</cUF><mod>%s</mod><tpAmb>2</tpAmb></ide>
      <total><ICMSTot><vNF>%.2f</vNF></ICMSTot></total>
    </infNFe>
  </NFe>
  <protNFe versao="4.00">
    <infProt>
      <tpAmb>2</tpAmb>
      <verAplic>SEFAZ-SIMULADOR-1.5</verAplic>
      <chNFe>%s</chNFe>
      <dhRecbto>%s</dhRecbto>
      <nProt>%s</nProt>
      <digVal>%s</digVal>
      <cStat>%s</cStat>
      <xMotivo>%s</xMotivo>
    </infProt>
  </protNFe>
</nfeProc>`, xmlEscape(rec.ChNFe), xmlEscape(rec.CUF), xmlEscape(rec.Mod), rec.VNF,
		xmlEscape(rec.ChNFe), nowSEFAZ(), xmlEscape(rec.NProt), xmlEscape(rec.DigVal), cStat, xmlEscape(xMot))
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-nfeProc.xml"`, rec.ChNFe))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(nfeProc))
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	spec := map[string]any{
		"openapi": "3.0.3",
		"info": map[string]any{
			"title":       "sefaz-simulador API",
			"version":     "1.4.0",
			"description": "Simulador local offline SOAP 1.2 (NF-e 4.00, NFC-e, CT-e 4.00, MDF-e 3.00, DistDFe docZip) + REST (NFS-e Nacional, ANTT CIOT/Vale-Pedagio, SVG Preview, MCP). Sempre tpAmb=2, sem valor fiscal.",
		},
		"paths": map[string]any{
			"/health":                  map[string]any{"get": map[string]any{"summary": "Healthcheck e contadores"}},
			"/v1/cstats":               map[string]any{"get": map[string]any{"summary": "Catalogo cStat sefaz vs svrs"}},
			"/v1/validate":             map[string]any{"post": map[string]any{"summary": "Validacao estrutural NF-e/NT 2025.002"}},
			"/v1/reset":                map[string]any{"post": map[string]any{"summary": "Limpa estado em memoria"}},
			"/v1/preview/{chave}":      map[string]any{"get": map[string]any{"summary": "Preview SVG offline"}},
			"/ws/NFeStatusServico4":    map[string]any{"post": map[string]any{"summary": "SOAP 1.2 Status NF-e (107)"}},
			"/ws/NFeAutorizacao4":      map[string]any{"post": map[string]any{"summary": "SOAP 1.2 Autorizacao sincrona/assincrona"}},
			"/ws/NFeRetAutorizacao4":   map[string]any{"post": map[string]any{"summary": "SOAP 1.2 Retorno lote assincrono (nRec)"}},
			"/ws/NFeConsultaProtocolo4": map[string]any{"post": map[string]any{"summary": "SOAP 1.2 Consulta por chNFe"}},
			"/ws/NFeRecepcaoEvento4":   map[string]any{"post": map[string]any{"summary": "SOAP 1.2 Eventos / Cancelamento (bloqueio 528)"}},
			"/ws/NFeInutilizacao4":     map[string]any{"post": map[string]any{"summary": "SOAP 1.2 Inutilizacao (102 -> 206)"}},
			"/ws/NFeDistribuicaoDFe":   map[string]any{"post": map[string]any{"summary": "SOAP 1.2 DistDFe com docZip gzip+base64 (138/137/656)"}},
			"/ws/CTeStatusServicoV4":   map[string]any{"post": map[string]any{"summary": "SOAP 1.2 Status CT-e 4.00"}},
			"/ws/CTeRecepcaoSincV4":    map[string]any{"post": map[string]any{"summary": "SOAP 1.2 CT-e 4.00 sincrono"}},
			"/ws/MDFeRecepcaoSinc":     map[string]any{"post": map[string]any{"summary": "SOAP 1.2 MDF-e 3.00"}},
			"/ws/MDFeRecepcaoEvento":   map[string]any{"post": map[string]any{"summary": "SOAP 1.2 Encerramento MDF-e (110112)"}},
			"/nfse/v1/dps":             map[string]any{"post": map[string]any{"summary": "REST NFS-e Nacional (SEFIN/DPS)"}},
			"/antt/v1/ciot":            map[string]any{"post": map[string]any{"summary": "REST ANTT CIOT (valida piso minimo)"}},
			"/antt/v1/vale-pedagio":    map[string]any{"post": map[string]any{"summary": "REST ANTT Vale-Pedagio (bloqueia especie)"}},
			"/mcp":                     map[string]any{"post": map[string]any{"summary": "JSON-RPC 2.0 MCP offline"}},
		},
	}
	_ = json.NewEncoder(w).Encode(spec)
}

func (s *Server) maybeSaveState() {
	if s.cfg.StateFile != "" {
		_ = s.store.SaveToFile(s.cfg.StateFile)
	}
}

func parseUltNSU(raw []byte) int {
	if m := reUltNSU.FindSubmatch(raw); len(m) == 2 {
		n, err := strconv.Atoi(string(m[1]))
		if err == nil && n >= 0 {
			return n
		}
	}
	return 0
}

func init() { _ = io.EOF }
