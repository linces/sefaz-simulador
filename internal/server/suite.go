package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
)

// SuiteResult summarizes one built-in fiscal compliance scenario.
type SuiteResult struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

func (s *Server) handleRunSuite(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		http.Error(w, "GET or POST required", http.StatusMethodNotAllowed)
		return
	}
	// Run all scenarios inside an isolated ephemeral Server so caller state is untouched.
	iso := New(Config{DefaultUF: "31", MaxDistHits: 1})
	results := make([]SuiteResult, 0, 12)

	add := func(id, name string, ok bool, detail string) {
		results = append(results, SuiteResult{ID: id, Name: name, Passed: ok, Detail: detail})
	}
	call := func(method, path, body string, hdr map[string]string) (int, string) {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		iso.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	ch := buildKeyMod11("3126121234567800019555001000002001100002001")
	xmlOK := `<enviNFe><indSinc>1</indSinc><NFe><infNFe Id="NFe` + ch + `"><ide><cUF>31</cUF><mod>55</mod><idDest>1</idDest><tpAmb>2</tpAmb></ide><det><prod><CFOP>5102</CFOP><vProd>100.00</vProd></prod><imposto><ICMS><ICMS00><vBC>100.00</vBC><pICMS>18.00</pICMS><vICMS>18.00</vICMS></ICMS00></ICMS></imposto></det><total><ICMSTot><vNF>100.00</vNF></ICMSTot><IBSCBSTot><vIBS>1.20</vIBS><vCBS>8.80</vCBS></IBSCBSTot></total></infNFe></NFe></enviNFe>`

	st, b := call("POST", "/ws/NFeStatusServico4", "", nil)
	add("S01", "Status do servico (107)", st == 200 && strings.Contains(b, "<cStat>107</cStat>"), fmt.Sprintf("HTTP %d", st))

	st, b = call("POST", "/ws/NFeAutorizacao4", xmlOK, nil)
	add("S02", "Autorizacao NF-e 4.00 + IBS/CBS (100)", st == 200 && strings.Contains(b, "<cStat>100</cStat>"), fmt.Sprintf("HTTP %d", st))

	_, b = call("POST", "/ws/NFeAutorizacao4", xmlOK, nil)
	add("S03", "Duplicidade identica (204)", strings.Contains(b, "<cStat>204</cStat>"), "rejeicao esperada 204")

	diffXML := strings.Replace(strings.Replace(xmlOK, "100.00", "150.00", -1), "<vICMS>18.00</vICMS>", "<vICMS>27.00</vICMS>", 1)
	_, b = call("POST", "/ws/NFeAutorizacao4", diffXML, nil)
	add("S04", "Duplicidade digest diferente (539)", strings.Contains(b, "<cStat>539</cStat>"), "rejeicao esperada 539")

	chICMS := buildKeyMod11("3126121234567800019555001000002002100002002")
	badICMS := strings.Replace(strings.Replace(xmlOK, ch, chICMS, 1), "<vICMS>18.00</vICMS>", "<vICMS>3.00</vICMS>", 1)
	_, b = call("POST", "/ws/NFeAutorizacao4", badICMS, nil)
	add("S05", "Divergencia ICMS real (528)", strings.Contains(b, "<cStat>528</cStat>"), "rejeicao esperada 528")

	chCFOP := buildKeyMod11("3126121234567800019555001000002003100002003")
	badCFOP := strings.Replace(strings.Replace(xmlOK, ch, chCFOP, 1), "<CFOP>5102</CFOP>", "<CFOP>6102</CFOP>", 1)
	_, b = call("POST", "/ws/NFeAutorizacao4", badCFOP, nil)
	add("S06", "Incoerencia CFOP x idDest (215)", strings.Contains(b, "<cStat>215</cStat>"), "rejeicao esperada 215")

	chAsync := buildKeyMod11("3126121234567800019555001000002004100002004")
	_, b = call("POST", "/ws/NFeAutorizacao4", strings.Replace(strings.Replace(xmlOK, ch, chAsync, 1), "<indSinc>1</indSinc>", "<indSinc>0</indSinc>", 1), nil)
	m := reNRec.FindStringSubmatch(b)
	okAsync := strings.Contains(b, "<cStat>103</cStat>") && len(m) == 2
	if okAsync {
		_, b2 := call("POST", "/ws/NFeRetAutorizacao4", "<consReciNFe><nRec>"+m[1]+"</nRec></consReciNFe>", nil)
		okAsync = strings.Contains(b2, "<cStat>104</cStat>") && strings.Contains(b2, "<cStat>100</cStat>")
	}
	add("S07", "Lote assincrono 103 -> 104/100", okAsync, "poll NFeRetAutorizacao4")

	_, bInut := call("POST", "/ws/NFeInutilizacao4", "<inutNFe><infInut><cUF>31</cUF><CNPJ>12345678000195</CNPJ><mod>55</mod><serie>1</serie><nNFIni>500</nNFIni><nNFFin>505</nNFFin></infInut></inutNFe>", nil)
	chVoid := buildKeyMod11("3126121234567800019555001000000502100000502")
	_, bVoid := call("POST", "/ws/NFeAutorizacao4", strings.Replace(xmlOK, ch, chVoid, 1), nil)
	add("S08", "Inutilizacao 102 -> bloqueio 206", strings.Contains(bInut, "<cStat>102</cStat>") && strings.Contains(bVoid, "<cStat>206</cStat>"), "faixa 500-505")

	_, bEpec := call("POST", "/ws/NFeRecepcaoEvento4", "<envEvento><infEvento><chNFe>"+ch+"</chNFe><tpEvento>110140</tpEvento></infEvento></envEvento>", nil)
	add("S09", "Contingencia EPEC (110140 -> 135)", strings.Contains(bEpec, "<cStat>135</cStat>"), "evento registrado")

	chCTe := buildKeyMod11("3126121234567800019557001000003001100003001")
	_, bExt := call("POST", "/ws/CTeRecepcaoSincV4", `<CTe><infCte Id="CTe`+chCTe+`"><ide><tpCTe>2</tpCTe></ide></infCte></CTe>`, nil)
	add("S10", "CT-e 4.00 bloqueia tpCTe=2 extinto (215)", strings.Contains(bExt, "<cStat>215</cStat>"), "MOC 4.00")

	chMDFe := buildKeyMod11("3126121234567800019558001000004001100004001")
	call("POST", "/ws/CTeRecepcaoSincV4", `<CTe><infCte Id="CTe`+chCTe+`"><ide><tpCTe>0</tpCTe></ide></infCte></CTe>`, nil)
	call("POST", "/ws/MDFeRecepcaoSinc", `<MDFe><infMDFe Id="MDFe`+chMDFe+`"><infDoc><infCTe><chCTe>`+chCTe+`</chCTe></infCTe></infDoc></infMDFe></MDFe>`, nil)
	_, bBlk := call("POST", "/ws/NFeRecepcaoEvento4", `<envEvento><infEvento><chCTe>`+chCTe+`</chCTe><tpEvento>110111</tpEvento></infEvento></envEvento>`, nil)
	call("POST", "/ws/MDFeRecepcaoEvento", `<evEncMDFe><chMDFe>`+chMDFe+`</chMDFe><tpEvento>110112</tpEvento></evEncMDFe>`, nil)
	_, bRel := call("POST", "/ws/NFeRecepcaoEvento4", `<envEvento><infEvento><chCTe>`+chCTe+`</chCTe><tpEvento>110111</tpEvento></infEvento></envEvento>`, nil)
	add("S11", "MDF-e bloqueia CT-e (528) e libera apos 110112", strings.Contains(bBlk, "<cStat>528</cStat>") && strings.Contains(bRel, "<cStat>135</cStat>"), "ciclo completo")

	stC, _ := call("POST", "/antt/v1/ciot", `{"rntrc":"12345678","valorFrete":500,"pisoMinimo":900}`, nil)
	stV, _ := call("POST", "/antt/v1/vale-pedagio", `{"valor":100,"formaPagamento":"especie"}`, nil)
	add("S12", "ANTT bloqueia piso CIOT e especie VP (422)", stC == 422 && stV == 422, "CIOT="+strconv.Itoa(stC)+" VP="+strconv.Itoa(stV))

	passed := 0
	for _, r := range results {
		if r.Passed {
			passed++
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":       passed == len(results),
		"version":  "2.1.0",
		"passed":   passed,
		"total":    len(results),
		"results":  results,
		"isolated": true,
	})
}
