"""Pure stdlib Python example calling the local SEFAZ Drop-In Mock Server."""
import urllib.request

URL = "http://127.0.0.1:8099/ws/NFeStatusServico4"
ENVELOPE = """<?xml version="1.0" encoding="utf-8"?>
<soap12:Envelope xmlns:soap12="http://www.w3.org/2003/05/soap-envelope">
  <soap12:Body>
    <consStatServ versao="4.00" xmlns="http://www.portalfiscal.inf.br/nfe">
      <tpAmb>2</tpAmb>
      <cUF>31</cUF>
      <xServ>STATUS</xServ>
    </consStatServ>
  </soap12:Body>
</soap12:Envelope>"""

req = urllib.request.Request(
    URL,
    data=ENVELOPE.encode("utf-8"),
    method="POST",
    headers={
        "Content-Type": "application/soap+xml; charset=utf-8",
        # Uncomment to simulate chaos:
        # "X-Mock-CStat": "656",
        # "X-Mock-Profile": "svrs",
    },
)

with urllib.request.urlopen(req, timeout=10) as resp:
    print(f"HTTP {resp.status}")
    print(resp.read().decode("utf-8"))
