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
