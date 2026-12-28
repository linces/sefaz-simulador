# Integração rápida — ACBr, NFePHP e clientes próprios

O **`sefaz-simulador`** recebe envelopes **SOAP 1.2** no mesmo formato dos webservices oficiais da NF-e/NFC-e 4.00, CT-e 4.00 e MDF-e 3.00.

## 1. Mapeamento de URLs (Homologação Local)

| Serviço oficial | URL no `sefaz-simulador` |
|---|---|
| `NFeStatusServico4` | `http://127.0.0.1:8099/ws/NFeStatusServico4` |
| `NFeAutorizacao4` | `http://127.0.0.1:8099/ws/NFeAutorizacao4` |
| `NFeRetAutorizacao4` | `http://127.0.0.1:8099/ws/NFeRetAutorizacao4` |
| `NFeConsultaProtocolo4` | `http://127.0.0.1:8099/ws/NFeConsultaProtocolo4` |
| `NFeRecepcaoEvento4` | `http://127.0.0.1:8099/ws/NFeRecepcaoEvento4` |
| `NFeInutilizacao4` | `http://127.0.0.1:8099/ws/NFeInutilizacao4` |
| `NFeDistribuicaoDFe` | `http://127.0.0.1:8099/ws/NFeDistribuicaoDFe` |
| `CTeStatusServicoV4` | `http://127.0.0.1:8099/ws/CTeStatusServicoV4` |
| `CTeRecepcaoSincV4` | `http://127.0.0.1:8099/ws/CTeRecepcaoSincV4` |
| `MDFeRecepcaoSinc` | `http://127.0.0.1:8099/ws/MDFeRecepcaoSinc` |
| `MDFeRecepcaoEvento` | `http://127.0.0.1:8099/ws/MDFeRecepcaoEvento` |

## 2. Subindo com certificado opcional (mTLS)

Se o seu cliente exigir HTTPS + certificado A1 de teste:

```bash
sefaz-simulador -addr :8443 -cert server.pem -key server.key -ca ca.pem -mtls -require-signature
```

Sem as flags TLS, funciona em HTTP puro para testes locais e CI/CD.

## 3. Como testar falhas e contingência

Envie headers na requisição HTTP para forçar o cenário desejado sem alterar o XML:

- `X-Mock-CStat: 656` + `X-Mock-Profile: svrs` — simula consumo indevido (rate limit) com texto SVRS.
- `X-Mock-HTTP-Status: 504` — simula indisponibilidade da SEFAZ para validar fallback SVC-AN / SVC-RS / offline.
- `X-Mock-Delay-Ms: 3000` — simula lentidão para validar timeout do client.

## 4. Seed instantâneo para testes rápidos

Para popular 3 documentos de exemplo (NF-e `55`, NFC-e `65` e CT-e `57`) em 1 comando:

```bash
curl -X POST http://127.0.0.1:8099/v1/scenarios/seed
```

Em seguida abra `http://127.0.0.1:8099/` para visualizar os links de XML e preview SVG gerados.
