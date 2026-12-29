package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func makeValidChNFe(base43 string) string {
	weight := 2
	total := 0
	for i := 42; i >= 0; i-- {
		total += int(base43[i]-'0') * weight
		weight++
		if weight > 9 {
			weight = 2
		}
	}
	mod := total % 11
	dv := 0
	if mod >= 2 {
		dv = 11 - mod
	}
	return base43 + fmt.Sprintf("%d", dv)
}

func sampleNFeXML(chNFe, vProd, vNF string, withSig bool, withIBSCBS bool) string {
	sig := ""
	if withSig {
		sig = `<Signature xmlns="http://www.w3.org/2000/09/xmldsig#"><SignedInfo/></Signature>`
	}
	ibscbs := ""
	if withIBSCBS {
		ibscbs = `<IBSCBSTot><vIBS>1.20</vIBS><vCBS>8.80</vCBS></IBSCBSTot>`
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<soap12:Envelope xmlns:soap12="http://www.w3.org/2003/05/soap-envelope">
  <soap12:Body>
    <enviNFe versao="4.00" xmlns="http://www.portalfiscal.inf.br/nfe">
      <idLote>1</idLote>
      <indSinc>1</indSinc>
      <NFe>
        <infNFe Id="NFe%s" versao="4.00">
          <ide><cUF>31</cUF><mod>55</mod><tpAmb>2</tpAmb></ide>
          <emit><CNPJ>12345678000195</CNPJ></emit>
          <det nItem="1"><prod><vProd>%s</vProd></prod></det>
          <total><ICMSTot><vNF>%s</vNF></ICMSTot>%s</total>
        </infNFe>
        %s
      </NFe>
    </enviNFe>
  </soap12:Body>
</soap12:Envelope>`, chNFe, vProd, vNF, ibscbs, sig)
}

func TestFullNFeLifecycleAndDuplicates(t *testing.T) {
	srv := New(Config{DefaultUF: "31", MaxDistHits: 2})
	ch := makeValidChNFe("3126121234567800019555001000000123100000123")
	xmlBody := sampleNFeXML(ch, "100.00", "100.00", false, true)

	// 1. Authorize -> 100
	req := httptest.NewRequest(http.MethodPost, "/ws/NFeAutorizacao4", strings.NewReader(xmlBody))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<cStat>100</cStat>") {
		t.Fatalf("expected 100, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Duplicate same payload -> 204
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeAutorizacao4", strings.NewReader(xmlBody))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>204</cStat>") {
		t.Fatalf("expected 204 duplicate, got: %s", rec.Body.String())
	}

	// 3. Duplicate different payload -> 539
	altXML := sampleNFeXML(ch, "150.00", "150.00", false, true)
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeAutorizacao4", strings.NewReader(altXML))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>539</cStat>") {
		t.Fatalf("expected 539 duplicate diff digest, got: %s", rec.Body.String())
	}

	// 4. ConsultaProtocolo -> 100
	q := fmt.Sprintf(`<consSitNFe><chNFe>%s</chNFe></consSitNFe>`, ch)
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeConsultaProtocolo4", strings.NewReader(q))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>100</cStat>") {
		t.Fatalf("expected 100 on consulta, got: %s", rec.Body.String())
	}

	// 5. Cancel event -> 135
	ev := fmt.Sprintf(`<envEvento><infEvento><chNFe>%s</chNFe><tpEvento>110111</tpEvento></infEvento></envEvento>`, ch)
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeRecepcaoEvento4", strings.NewReader(ev))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>135</cStat>") {
		t.Fatalf("expected 135 on event, got: %s", rec.Body.String())
	}
}

func TestValidationAndChaosHeaders(t *testing.T) {
	srv := New(Config{RequireSignature: true, DefaultUF: "31", MaxDistHits: 1})
	ch := makeValidChNFe("3126121234567800019555001000000999100000999")

	// Missing signature -> 297
	req := httptest.NewRequest(http.MethodPost, "/ws/NFeAutorizacao4", strings.NewReader(sampleNFeXML(ch, "10.00", "10.00", false, false)))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>297</cStat>") {
		t.Fatalf("expected 297 missing signature, got: %s", rec.Body.String())
	}

	// Divergent vNF -> 610
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeAutorizacao4", strings.NewReader(sampleNFeXML(ch, "10.00", "99.00", true, false)))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>610</cStat>") {
		t.Fatalf("expected 610 total mismatch, got: %s", rec.Body.String())
	}

	// Chaos HTTP 504
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeStatusServico4", nil)
	req.Header.Set("X-Mock-HTTP-Status", "504")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected 504, got %d", rec.Code)
	}

	// DistDFe rate limit -> 137 then 656 (svrs profile)
	distBody := `<distDFeInt><CNPJ>12345678000195</CNPJ></distDFeInt>`
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeDistribuicaoDFe", strings.NewReader(distBody))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>137</cStat>") {
		t.Fatalf("expected 137 first hit, got: %s", rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeDistribuicaoDFe", strings.NewReader(distBody))
	req.Header.Set("X-Mock-Profile", "svrs")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>656</cStat>") || !strings.Contains(rec.Body.String(), "aguardar 1 hora") {
		t.Fatalf("expected 656 svrs text, got: %s", rec.Body.String())
	}
}

func TestMCPEndpoint(t *testing.T) {
	srv := New(Config{DefaultUF: "31"})
	ch := makeValidChNFe("3126121234567800019555001000000555100000555")
	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "sefaz_validate_xml",
			"arguments": map[string]any{"xml": sampleNFeXML(ch, "50.00", "50.00", false, true), "profile": "svrs"},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `\"hasIBSCBS\": true`) {
		t.Fatalf("unexpected MCP response: %s", rec.Body.String())
	}
}

func TestAsyncBatchAndInutilizacaoAndStatusPage(t *testing.T) {
	srv := New(Config{DefaultUF: "31"})

	// 1. Async batch (indSinc=0) -> 103 + nRec -> poll NFeRetAutorizacao4 -> 104/100
	chAsync := makeValidChNFe("3126121234567800019555001000000777100000777")
	asyncXML := strings.Replace(sampleNFeXML(chAsync, "25.00", "25.00", false, false), "<indSinc>1</indSinc>", "<indSinc>0</indSinc>", 1)
	req := httptest.NewRequest(http.MethodPost, "/ws/NFeAutorizacao4", strings.NewReader(asyncXML))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>103</cStat>") {
		t.Fatalf("expected 103 async receipt, got: %s", rec.Body.String())
	}
	m := reNRec.FindStringSubmatch(rec.Body.String())
	if len(m) != 2 {
		t.Fatalf("missing nRec in response: %s", rec.Body.String())
	}
	pollXML := fmt.Sprintf(`<consReciNFe><nRec>%s</nRec></consReciNFe>`, m[1])
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeRetAutorizacao4", strings.NewReader(pollXML))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>104</cStat>") || !strings.Contains(rec.Body.String(), "<cStat>100</cStat>") {
		t.Fatalf("expected 104/100 on poll, got: %s", rec.Body.String())
	}

	// 2. Inutilizacao range 800-805 -> 102, then authoring 802 -> 206
	inutXML := `<inutNFe><infInut><cUF>31</cUF><CNPJ>12345678000195</CNPJ><mod>55</mod><serie>1</serie><nNFIni>800</nNFIni><nNFFin>805</nNFFin></infInut></inutNFe>`
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeInutilizacao4", strings.NewReader(inutXML))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>102</cStat>") {
		t.Fatalf("expected 102 inutilizacao, got: %s", rec.Body.String())
	}
	chVoid := makeValidChNFe("3126121234567800019555001000000802100000802")
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeAutorizacao4", strings.NewReader(sampleNFeXML(chVoid, "10.00", "10.00", false, false)))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>206</cStat>") {
		t.Fatalf("expected 206 voided numbering, got: %s", rec.Body.String())
	}

	// 3. Status page GET / -> 200 HTML
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "sefaz-simulador") {
		t.Fatalf("expected status page 200, got %d", rec.Code)
	}
}

func TestCTeMDFeLinkBlockAndNFSeNacional(t *testing.T) {
	srv := New(Config{DefaultUF: "31"})
	chCTe := makeValidChNFe("3126121234567800019557001000000100100000100")
	chMDFe := makeValidChNFe("3126121234567800019558001000000200100000200")

	// 1. Abolished tpCTe=2 -> 215
	req := httptest.NewRequest(http.MethodPost, "/ws/CTeRecepcaoSincV4", strings.NewReader(`<CTe><infCte Id="CTe`+chCTe+`"><ide><tpCTe>2</tpCTe></ide></infCte></CTe>`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>215</cStat>") {
		t.Fatalf("expected 215 for tpCTe=2, got: %s", rec.Body.String())
	}

	// 2. Authorize valid CT-e -> 100
	req = httptest.NewRequest(http.MethodPost, "/ws/CTeRecepcaoSincV4", strings.NewReader(`<CTe><infCte Id="CTe`+chCTe+`"><ide><tpCTe>0</tpCTe></ide></infCte></CTe>`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>100</cStat>") {
		t.Fatalf("expected 100 for valid CT-e, got: %s", rec.Body.String())
	}

	// 3. Authorize MDF-e linking that CT-e -> 100
	req = httptest.NewRequest(http.MethodPost, "/ws/MDFeRecepcaoSinc", strings.NewReader(`<MDFe><infMDFe Id="MDFe`+chMDFe+`"><infDoc><infCTe><chCTe>`+chCTe+`</chCTe></infCTe></infDoc></infMDFe></MDFe>`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>100</cStat>") {
		t.Fatalf("expected 100 for MDF-e, got: %s", rec.Body.String())
	}

	// 4. Try cancelling linked CT-e while MDF-e is open -> 528
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeRecepcaoEvento4", strings.NewReader(`<envEvento><infEvento><chCTe>`+chCTe+`</chCTe><tpEvento>110111</tpEvento></infEvento></envEvento>`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>528</cStat>") {
		t.Fatalf("expected 528 active MDF-e block, got: %s", rec.Body.String())
	}

	// 5. Close MDF-e (110112) -> 135, then CT-e cancel succeeds -> 135
	req = httptest.NewRequest(http.MethodPost, "/ws/MDFeRecepcaoEvento", strings.NewReader(`<evEncMDFe><chMDFe>`+chMDFe+`</chMDFe><tpEvento>110112</tpEvento></evEncMDFe>`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>135</cStat>") {
		t.Fatalf("expected 135 on MDF-e close, got: %s", rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeRecepcaoEvento4", strings.NewReader(`<envEvento><infEvento><chCTe>`+chCTe+`</chCTe><tpEvento>110111</tpEvento></infEvento></envEvento>`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>135</cStat>") {
		t.Fatalf("expected 135 on CT-e cancel after MDF-e close, got: %s", rec.Body.String())
	}

	// 6. NFS-e Nacional DPS JSON -> 201 Created
	req = httptest.NewRequest(http.MethodPost, "/nfse/v1/dps", strings.NewReader(`{"prestador":"12345678000195","ibscbs":{"vIBS":1.0,"vCBS":4.0}}`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"SEFIN_NACIONAL"`) {
		t.Fatalf("expected 201 NFSe Nacional, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestANTTAndSVGPreview(t *testing.T) {
	srv := New(Config{DefaultUF: "31"})

	// CIOT below floor -> 422
	req := httptest.NewRequest(http.MethodPost, "/antt/v1/ciot", strings.NewReader(`{"rntrc":"12345678","valorFrete":500,"pisoMinimo":900}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 CIOT floor block, got %d: %s", rec.Code, rec.Body.String())
	}

	// CIOT valid -> 201
	req = httptest.NewRequest(http.MethodPost, "/antt/v1/ciot", strings.NewReader(`{"rntrc":"12345678","valorFrete":1200,"pisoMinimo":900}`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 CIOT ok, got %d: %s", rec.Code, rec.Body.String())
	}

	// Vale-Pedagio cash forbidden -> 422
	req = httptest.NewRequest(http.MethodPost, "/antt/v1/vale-pedagio", strings.NewReader(`{"valor":150,"formaPagamento":"especie"}`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 cash forbidden, got %d: %s", rec.Code, rec.Body.String())
	}

	// SVG preview after authorizing NF-e
	ch := makeValidChNFe("3126121234567800019555001000000333100000333")
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeAutorizacao4", strings.NewReader(sampleNFeXML(ch, "75.00", "75.00", false, false)))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	req = httptest.NewRequest(http.MethodGet, "/v1/preview/"+ch, nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "SEM VALOR FISCAL") {
		t.Fatalf("expected SVG preview 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDistDFeDocZipPersistenceAndOpenAPI(t *testing.T) {
	statePath := t.TempDir() + "/sefaz_state.json"
	srv := New(Config{DefaultUF: "31", StateFile: statePath, MaxDistHits: 5})

	ch := makeValidChNFe("3126121234567800019555001000000444100000444")
	req := httptest.NewRequest(http.MethodPost, "/ws/NFeAutorizacao4", strings.NewReader(sampleNFeXML(ch, "200.00", "200.00", false, true)))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>100</cStat>") {
		t.Fatalf("expected 100, got: %s", rec.Body.String())
	}

	// DistDFe returns 138 with docZip gzip+base64
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeDistribuicaoDFe", strings.NewReader(`<distDFeInt><CNPJ>12345678000195</CNPJ><ultNSU>000000000000000</ultNSU></distDFeInt>`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>138</cStat>") || !strings.Contains(rec.Body.String(), "<docZip") {
		t.Fatalf("expected 138 + docZip, got: %s", rec.Body.String())
	}

	// Reload new server instance from JSON state file -> document is still there
	srv2 := New(Config{DefaultUF: "31", StateFile: statePath})
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeConsultaProtocolo4", strings.NewReader(`<consSitNFe><chNFe>`+ch+`</chNFe></consSitNFe>`))
	rec = httptest.NewRecorder()
	srv2.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>100</cStat>") {
		t.Fatalf("expected persisted doc 100 after reload, got: %s", rec.Body.String())
	}

	// OpenAPI 3.0 endpoint
	req = httptest.NewRequest(http.MethodGet, "/openapi.json", nil)
	rec = httptest.NewRecorder()
	srv2.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"openapi":"3.0.3"`) {
		t.Fatalf("expected OpenAPI 3.0 JSON, got %d: %s", rec.Code, rec.Body.String())
	}

	// Download simulated nfeProc XML
	req = httptest.NewRequest(http.MethodGet, "/v1/xml/"+ch, nil)
	rec = httptest.NewRecorder()
	srv2.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<nfeProc") || !strings.Contains(rec.Body.String(), "SEM VALOR FISCAL") {
		t.Fatalf("expected nfeProc XML download 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Manifestacao do Destinatario (210210) on external supplier NF-e not in store
	supplierCh := makeValidChNFe("3526129999999900019155001000000111100000111")
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeRecepcaoEvento4", strings.NewReader(`<envEvento><infEvento><chNFe>`+supplierCh+`</chNFe><tpEvento>210210</tpEvento></infEvento></envEvento>`))
	rec = httptest.NewRecorder()
	srv2.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>135</cStat>") {
		t.Fatalf("expected 135 for Manifestacao 210210, got: %s", rec.Body.String())
	}

	// Seed 3 realistic docs + verify they appear in GET /
	req = httptest.NewRequest(http.MethodPost, "/v1/scenarios/seed", nil)
	rec = httptest.NewRecorder()
	srv2.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"seeded"`) {
		t.Fatalf("expected seed 200, got %d: %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	rec = httptest.NewRecorder()
	srv2.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "/v1/xml/") || !strings.Contains(rec.Body.String(), "/v1/preview/") {
		t.Fatalf("expected seeded doc links in status UI, got %d", rec.Code)
	}

	// Request inspector ring buffer
	req = httptest.NewRequest(http.MethodGet, "/v1/requests", nil)
	rec = httptest.NewRecorder()
	srv2.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "/v1/scenarios/seed") {
		t.Fatalf("expected request inspector log, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestV2ChaosContingencyFiscalAndNFCe80mm(t *testing.T) {
	_, certPEM, err := GenerateSelfSignedCert()
	if err != nil || len(certPEM) == 0 {
		t.Fatalf("expected self-signed cert PEM, err=%v", err)
	}
	srv := New(Config{DefaultUF: "31", TestCertPEM: certPEM})

	// 1. Public test cert download
	req := httptest.NewRequest(http.MethodGet, "/v1/test-cert.pem", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "BEGIN CERTIFICATE") {
		t.Fatalf("expected PEM cert download, got %d", rec.Code)
	}

	// 2. Global chaos: next 1 call to /ws/NFe* returns 504, while /ws/svcan/* stays 200/107!
	req = httptest.NewRequest(http.MethodPost, "/v1/chaos", strings.NewReader(`{"httpStatus":504,"remaining":1}`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("expected chaos rule 200, got %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeStatusServico4", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 504 {
		t.Fatalf("expected primary 504 from global chaos, got %d", rec.Code)
	}
	// SVC-AN mirror stays healthy
	req = httptest.NewRequest(http.MethodPost, "/ws/svcan/NFeStatusServico4", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<cStat>107</cStat>") {
		t.Fatalf("expected SVC-AN healthy 107, got %d: %s", rec.Code, rec.Body.String())
	}
	// Primary recovered automatically after remaining=1
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeStatusServico4", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("expected primary recovered 200, got %d", rec.Code)
	}

	// 3. EPEC 110140 event -> 135
	chEpec := makeValidChNFe("3126121234567800019555001000000888100000888")
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeRecepcaoEvento4", strings.NewReader(`<envEvento><infEvento><chNFe>`+chEpec+`</chNFe><tpEvento>110140</tpEvento></infEvento></envEvento>`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>135</cStat>") || !strings.Contains(rec.Body.String(), "EPEC") {
		t.Fatalf("expected EPEC 135, got: %s", rec.Body.String())
	}

	// 4. Real ICMS 528 validation
	chICMS := makeValidChNFe("3126121234567800019555001000000666100000666")
	badICMS := `<enviNFe><NFe><infNFe Id="NFe` + chICMS + `"><ide><cUF>31</cUF><mod>55</mod><idDest>1</idDest></ide><det><prod><CFOP>5102</CFOP><vProd>100.00</vProd></prod><imposto><ICMS><ICMS00><vBC>100.00</vBC><pICMS>18.00</pICMS><vICMS>5.00</vICMS></ICMS00></ICMS></imposto></det><total><ICMSTot><vNF>100.00</vNF></ICMSTot></total></infNFe></NFe></enviNFe>`
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeAutorizacao4", strings.NewReader(badICMS))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>528</cStat>") {
		t.Fatalf("expected real ICMS 528, got: %s", rec.Body.String())
	}

	// 5. CFOP 6xxx with idDest=1 -> 215
	badCFOP := strings.Replace(badICMS, "<CFOP>5102</CFOP>", "<CFOP>6102</CFOP>", 1)
	badCFOP = strings.Replace(badCFOP, "<vICMS>5.00</vICMS>", "<vICMS>18.00</vICMS>", 1)
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeAutorizacao4", strings.NewReader(badCFOP))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "<cStat>215</cStat>") {
		t.Fatalf("expected CFOP mismatch 215, got: %s", rec.Body.String())
	}

	// 6. NFC-e (mod=65) thermal 80mm SVG preview
	chNFCe := makeValidChNFe("3126121234567800019565001000000222100000222")
	nfceXML := strings.Replace(sampleNFeXML(chNFCe, "15.00", "15.00", false, false), "<mod>55</mod>", "<mod>65</mod>", 1)
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeAutorizacao4", strings.NewReader(nfceXML))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	req = httptest.NewRequest(http.MethodGet, "/v1/preview/"+chNFCe, nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "BOBINA 80mm") {
		t.Fatalf("expected NFC-e 80mm SVG preview, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestV21SuiteAndReplay(t *testing.T) {
	srv := New(Config{DefaultUF: "31"})

	// 1. Built-in 12/12 compliance suite
	req := httptest.NewRequest(http.MethodPost, "/v1/suite/run", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"passed":12`) || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("expected 12/12 suite pass, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Capture & Replay request #1 via /v1/requests/{id}/replay
	req = httptest.NewRequest(http.MethodPost, "/ws/NFeStatusServico4", strings.NewReader(`<consStatServ versao="4.00"><cUF>31</cUF></consStatServ>`))
	req.Header.Set("X-Mock-CStat", "656")
	req.Header.Set("X-Mock-Profile", "svrs")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	req = httptest.NewRequest(http.MethodGet, "/v1/requests", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var listResp struct {
		Requests []RequestLog `json:"requests"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil || len(listResp.Requests) == 0 {
		t.Fatalf("expected logged requests, err=%v body=%s", err, rec.Body.String())
	}
	id := fmt.Sprintf("%d", listResp.Requests[0].ID)

	req = httptest.NewRequest(http.MethodPost, "/v1/requests/"+id+"/replay", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "aguardar 1 hora") {
		t.Fatalf("expected replayed 656 svrs response, got %d: %s", rec.Code, rec.Body.String())
	}
}
