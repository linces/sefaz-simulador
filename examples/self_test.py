"""Zero-dependency self-test script for any running sefaz-simulador instance.

Usage:
    python examples/self_test.py [http://127.0.0.1:8099]
"""
import base64
import gzip
import json
import re
import sys
import urllib.error
import urllib.request

BASE = sys.argv[1].rstrip("/") if len(sys.argv) > 1 else "http://127.0.0.1:8099"


def req(method, path, data=None, headers=None):
    payload = data.encode("utf-8") if isinstance(data, str) else data
    r = urllib.request.Request(BASE + path, data=payload, method=method, headers=headers or {})
    try:
        with urllib.request.urlopen(r, timeout=5) as resp:
            return resp.status, resp.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8")


checks = []


def check(name, cond):
    checks.append((name, cond))
    print(f"[{'PASS' if cond else 'FAIL'}] {name}")


st, body = req("GET", "/health")
check("Healthcheck (tpAmb=2)", st == 200 and '"tpAmb":2' in body.replace(" ", ""))

st, body = req("POST", "/v1/scenarios/seed")
check("Seed 3 docs (NF-e/NFC-e/CT-e)", st == 200 and '"seeded"' in body)
keys = json.loads(body).get("seeded", []) if st == 200 else []

if keys:
    ch = keys[0]
    st, body = req("GET", f"/v1/xml/{ch}")
    check("Download XML nfeProc", st == 200 and "<nfeProc" in body)
    st, body = req("GET", f"/v1/preview/{ch}")
    check("Preview SVG offline", st == 200 and "<svg" in body)

st, body = req(
    "POST",
    "/ws/NFeDistribuicaoDFe",
    "<distDFeInt><CNPJ>12345678000195</CNPJ><ultNSU>000000000000000</ultNSU></distDFeInt>",
)
m = re.search(r"<docZip[^>]*>([^<]+)</docZip>", body)
decoded_ok = False
if m:
    decoded_ok = "resNFe" in gzip.decompress(base64.b64decode(m.group(1))).decode("utf-8")
check("DistDFe 138 docZip (gzip+base64)", st == 200 and "<cStat>138</cStat>" in body and decoded_ok)

st, body = req("POST", "/ws/NFeStatusServico4", headers={"X-Mock-CStat": "656", "X-Mock-Profile": "svrs"})
check("Chaos 656 + SVRS", st == 200 and "aguardar 1 hora" in body)

st, _ = req("POST", "/ws/NFeStatusServico4", headers={"X-Mock-HTTP-Status": "504"})
check("Chaos HTTP 504", st == 504)

st, body = req("GET", "/v1/requests")
check("Inspector /v1/requests", st == 200 and '"requests"' in body)

st, body = req("GET", "/openapi.json")
check("OpenAPI 3.0 /openapi.json", st == 200 and '"3.0.3"' in body)

passed = sum(1 for _, ok in checks if ok)
print(f"\nResultado: {passed}/{len(checks)} PASS ({BASE})")
raise SystemExit(0 if passed == len(checks) else 1)
