package main

import (
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Pure stdlib Go example calling the local SEFAZ Drop-In Mock Server.
func main() {
	url := "http://127.0.0.1:8099/ws/NFeStatusServico4"
	envelope := `<?xml version="1.0" encoding="utf-8"?>
<soap12:Envelope xmlns:soap12="http://www.w3.org/2003/05/soap-envelope">
  <soap12:Body>
    <consStatServ versao="4.00" xmlns="http://www.portalfiscal.inf.br/nfe">
      <tpAmb>2</tpAmb>
      <cUF>31</cUF>
      <xServ>STATUS</xServ>
    </consStatServ>
  </soap12:Body>
</soap12:Envelope>`

	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(envelope))
	if err != nil {
		panic(err)
	}
	req.Header.Set("Content-Type", "application/soap+xml; charset=utf-8")
	// Uncomment to simulate chaos:
	// req.Header.Set("X-Mock-CStat", "656")
	// req.Header.Set("X-Mock-Profile", "svrs")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	fmt.Printf("HTTP %d\n%s\n", resp.StatusCode, string(body))
}
