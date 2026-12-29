# Changelog — sefaz-simulador

## v2.1.0 (2026-12-29)
- **Suíte integrada de conformidade (`GET/POST /v1/suite/run`):** roda **12 cenários fiscais reais** de forma isolada e retorna relatório JSON (`passed: 12/12`), com botão **`Suíte 12/12`** no painel `GET /`.
- **Replay de 1 clique (`GET /v1/requests/{id}` + `POST /v1/requests/{id}/replay`):** captura ID sequencial e payload (`ReqBody`, até `32 KB`) para reexecução instantânea após correção no ERP.

## v2.0.0 (2026-12-28)
- Painel global de caos em runtime (`GET/POST/DELETE /v1/chaos` + botões na UI `GET /`) para testar ACBr/NFePHP/Delphi sem injetar headers.
- Espelhos de contingência `/ws/svcan/*` e `/ws/svcrs/*` (permanecem saudáveis durante caos no primário `/ws/NFe*`).
- Evento **`110140` (EPEC)** em `NFeRecepcaoEvento4` (`cStat 135`).
- Validação fiscal real: **ICMS `528`** (`vICMS != vBC * pICMS`) e coerência **`CFOP 5xxx/6xxx` vs `idDest`**.
- Layout **bobina térmica `80mm`** em SVG para `NFC-e (mod=65)` em `GET /v1/preview/{chave}`.
- Flag **`-generate-test-cert`** (certificado TLS autoassinado em memória + download em `GET /v1/test-cert.pem`).

## v1.8.0 (2026-12-28)
- `CHANGELOG.md` e `CONTRIBUTING.md` completos.
- `examples/self_test.py`: script zero-dependência para validar qualquer binário baixado localmente em 1 comando.

## v1.7.0 (2026-12-28)
- Inspetor ao vivo `GET /v1/requests` (ring buffer thread-safe das últimas 50 requisições).
- Coleção pronta Postman/Insomnia/Bruno em `examples/postman_collection.json`.

## v1.6.0 (2026-12-28)
- Endpoint `POST /v1/scenarios/seed` (gera NF-e `55`, NFC-e `65` e CT-e `57` com chaves mod 11 válidas).
- Painel local interativo `GET /` com botões `Gerar 3 exemplos`, `Limpar estado` e links diretos `XML` / `SVG`.
- Guia de integração `docs/INTEGRACAO_ACBR_NFEPHP.md`.

## v1.5.0 (2026-12-28)
- Download de XML `nfeProc` simulado em `GET /v1/xml/{chave}` (`tpAmb=2`).
- Manifestação do Destinatário (`210200`, `210210`, `210220`, `210240`) em `NFeRecepcaoEvento4`.
- `Makefile` e `docs/EXEMPLOS_CURL.md`.

## v1.4.0 (2026-12-28)
- `NFeDistribuicaoDFe` com entrega real `cStat 138` (`docZip` gzip+base64).
- Persistência opcional via `-state-file ./sefaz-state.json`.
- Especificação OpenAPI 3.0 offline em `GET /openapi.json`.

## v1.3.0 (2026-12-28)
- Endpoints ANTT: `POST /antt/v1/ciot` (bloqueio abaixo do piso -> `422`) e `POST /antt/v1/vale-pedagio` (bloqueio espécie -> `422`).
- Preview SVG offline em `GET /v1/preview/{chave}`.
- Release multi-plataforma automática no GitHub Actions (`.github/workflows/release.yml`).

## v1.2.0 (2026-12-28)
- CT-e 4.00 (`CTeStatusServicoV4`, `CTeRecepcaoSincV4`, bloqueia `tpCTe=2` extinto -> `215`).
- MDF-e 3.00 (`MDFeRecepcaoSinc`, `MDFeRecepcaoEvento` encerramento `110112`, bloqueio `528` de CT-e vinculado).
- NFS-e Nacional (`POST /nfse/v1/dps`) e CI GitHub Actions (`.github/workflows/ci.yml`).

## v1.1.0 (2026-12-28)
- Fluxo assíncrono `indSinc=0` (`103` + `nRec`) + `NFeRetAutorizacao4` (`104/100` ou `106`).
- `NFeInutilizacao4` (`102`, bloqueia emissão futura na faixa com `206`).
- Painel local de status `GET /`.

## v1.0.0 (2026-12-28)
- Binário único Go (pure stdlib, zero DB), SOAP 1.2 NF-e/NFC-e 4.00, modo caos determinístico, `NT 2025.002` (`IBS/CBS`), mTLS/XMLDSig opcionais, MCP `POST /mcp` e exemplos em Go, Python e Delphi.
