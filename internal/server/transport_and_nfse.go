package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

var (
	reChCTe     = regexp.MustCompile(`<chCTe>\s*(\d{44})\s*</chCTe>`)
	reChMDFe    = regexp.MustCompile(`<chMDFe>\s*(\d{44})\s*</chMDFe>`)
	reTpCTe     = regexp.MustCompile(`<tpCTe>\s*(\d)\s*</tpCTe>`)
	reInfCTeId  = regexp.MustCompile(`infCte[^>]+Id="CTe(\d{44})"`)
	reInfMDFeId = regexp.MustCompile(`infMDFe[^>]+Id="MDFe(\d{44})"`)
)

func (s *Server) handleCTeStatus(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	uf, profile := s.ufAndProfile(r, raw)
	cStat := strings.TrimSpace(r.Header.Get("X-Mock-CStat"))
	if cStat == "" {
		cStat = "107"
	}
	inner := fmt.Sprintf(`<retConsStatServCTe versao="4.00" xmlns="http://www.portalfiscal.inf.br/cte">
        <tpAmb>2</tpAmb><verAplic>SEFAZ-SIMULADOR-1.2</verAplic>
        <cStat>%s</cStat><xMotivo>%s</xMotivo><cUF>%s</cUF><dhRecbto>%s</dhRecbto>
      </retConsStatServCTe>`, cStat, xmlEscape(xMotivoFor(cStat, profile)), uf, nowSEFAZ())
	writeSOAP(w, soapEnvelope("cteStatusServicoCTResult", inner))
}

func (s *Server) handleCTeAutorizacao(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	uf, profile := s.ufAndProfile(r, raw)

	if forced := strings.TrimSpace(r.Header.Get("X-Mock-CStat")); forced != "" {
		writeSOAP(w, cteRetSOAP(uf, "", "", forced, xMotivoFor(forced, profile)))
		return
	}
	// MOC 4.00: tpCTe=2 (Anulacao) was abolished -> rejection 215.
	if m := reTpCTe.FindSubmatch(raw); len(m) == 2 && string(m[1]) == "2" {
		writeSOAP(w, cteRetSOAP(uf, "", "", "215", "Rejeicao: Falha no schema XML (tpCTe=2 Anulacao extinto no CT-e 4.00)"))
		return
	}
	ch := ""
	if m := reInfCTeId.FindSubmatch(raw); len(m) == 2 {
		ch = string(m[1])
	}
	if !IsValidAccessKey(ch) {
		writeSOAP(w, cteRetSOAP(uf, ch, "", "215", "Rejeicao: Falha no schema XML (chCTe invalida ou ausente)"))
		return
	}
	cuf := ch[:2]
	rec, dup, same := s.store.Authorize(DocRecord{ChNFe: ch, Mod: "57", CUF: cuf, DigVal: fmt.Sprintf("cte-%d", len(raw))})
	if dup {
		code := "539"
		if same {
			code = "204"
		}
		writeSOAP(w, cteRetSOAP(cuf, ch, "", code, xMotivoFor(code, profile)))
		return
	}
	writeSOAP(w, cteRetSOAP(cuf, rec.ChNFe, rec.NProt, "100", "Autorizado o uso do CT-e"))
}

func cteRetSOAP(cUF, chCTe, nProt, cStat, xMotivo string) []byte {
	prot := ""
	if chCTe != "" && cStat == "100" {
		prot = fmt.Sprintf(`<protCTe versao="4.00"><infProt><tpAmb>2</tpAmb><verAplic>SEFAZ-SIMULADOR-1.2</verAplic><chCTe>%s</chCTe><dhRecbto>%s</dhRecbto><nProt>%s</nProt><cStat>100</cStat><xMotivo>%s</xMotivo></infProt></protCTe>`,
			chCTe, nowSEFAZ(), nProt, xmlEscape(xMotivo))
	}
	inner := fmt.Sprintf(`<retCTe versao="4.00" xmlns="http://www.portalfiscal.inf.br/cte">
        <tpAmb>2</tpAmb><cUF>%s</cUF><verAplic>SEFAZ-SIMULADOR-1.2</verAplic>
        <cStat>%s</cStat><xMotivo>%s</xMotivo><dhRecbto>%s</dhRecbto>%s
      </retCTe>`, cUF, cStat, xmlEscape(xMotivo), nowSEFAZ(), prot)
	return soapEnvelope("cteRecepcaoResult", inner)
}

func (s *Server) handleMDFeAutorizacao(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	uf, profile := s.ufAndProfile(r, raw)
	if forced := strings.TrimSpace(r.Header.Get("X-Mock-CStat")); forced != "" {
		writeSOAP(w, mdfeRetSOAP(uf, "", "", forced, xMotivoFor(forced, profile)))
		return
	}
	ch := ""
	if m := reInfMDFeId.FindSubmatch(raw); len(m) == 2 {
		ch = string(m[1])
	}
	if !IsValidAccessKey(ch) {
		writeSOAP(w, mdfeRetSOAP(uf, ch, "", "215", "Rejeicao: Falha no schema XML (chMDFe invalida ou ausente)"))
		return
	}
	cuf := ch[:2]
	var linkedCTes []string
	for _, m := range reChCTe.FindAllSubmatch(raw, -1) {
		if len(m) == 2 {
			linkedCTes = append(linkedCTes, string(m[1]))
		}
	}
	rec, dup, _ := s.store.AuthorizeMDFe(ch, cuf, linkedCTes)
	if dup {
		writeSOAP(w, mdfeRetSOAP(cuf, ch, "", "204", "Rejeicao: Duplicidade de MDF-e"))
		return
	}
	writeSOAP(w, mdfeRetSOAP(cuf, rec.ChNFe, rec.NProt, "100", "Autorizado o uso do MDF-e"))
}

func (s *Server) handleMDFeEvento(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	uf, profile := s.ufAndProfile(r, raw)
	ch, tp := "", "110112"
	if m := reChMDFe.FindSubmatch(raw); len(m) == 2 {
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
		writeSOAP(w, eventoSOAP(uf, ch, tp, "", "217", "Rejeicao: MDF-e nao consta na base de dados"))
		return
	}
	if tp == "110112" {
		s.store.CloseMDFe(ch)
	}
	writeSOAP(w, eventoSOAP(rec.CUF, rec.ChNFe, tp, s.store.NextProtocol(rec.CUF), "135", "Evento registrado e vinculado ao MDF-e"))
}

func mdfeRetSOAP(cUF, chMDFe, nProt, cStat, xMotivo string) []byte {
	prot := ""
	if chMDFe != "" && cStat == "100" {
		prot = fmt.Sprintf(`<protMDFe versao="3.00"><infProt><tpAmb>2</tpAmb><verAplic>SEFAZ-SIMULADOR-1.2</verAplic><chMDFe>%s</chMDFe><dhRecbto>%s</dhRecbto><nProt>%s</nProt><cStat>100</cStat><xMotivo>%s</xMotivo></infProt></protMDFe>`,
			chMDFe, nowSEFAZ(), nProt, xmlEscape(xMotivo))
	}
	inner := fmt.Sprintf(`<retMDFe versao="3.00" xmlns="http://www.portalfiscal.inf.br/mdfe">
        <tpAmb>2</tpAmb><cUF>%s</cUF><verAplic>SEFAZ-SIMULADOR-1.2</verAplic>
        <cStat>%s</cStat><xMotivo>%s</xMotivo><dhRecbto>%s</dhRecbto>%s
      </retMDFe>`, cUF, cStat, xmlEscape(xMotivo), nowSEFAZ(), prot)
	return soapEnvelope("mdfeRecepcaoResult", inner)
}

func (s *Server) handleNFSeNacional(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"POST required"}`, http.StatusMethodNotAllowed)
		return
	}
	var payload map[string]any
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&payload); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "codigo": "E001", "mensagem": "JSON DPS invalido"})
		return
	}
	if forced := strings.TrimSpace(r.Header.Get("X-Mock-CStat")); forced != "" {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "tpAmb": 2, "cStat": forced, "mensagem": xMotivoFor(forced, r.Header.Get("X-Mock-Profile"))})
		return
	}
	id := s.store.NextProtocol("00")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":           true,
		"tpAmb":        2,
		"tipoAmbiente": "HOMOLOGACAO_SIMULADOR",
		"chaveAcesso":  "NFSE" + id,
		"numeroNFSe":   id,
		"padrao":       "SEFIN_NACIONAL",
		"ibscbs":       payload["ibscbs"] != nil,
		"aviso":        "SIMULACAO SEM VALOR FISCAL",
	})
}
