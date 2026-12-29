# sefaz-simulador

Simulador **source-available** (**Licença [`MIT + NO CLAUDE (MITNC-1.0)`](./LICENSE)**, `LicenseRef-MITNC-1.0`) em binário único Go para testar emissores fiscais NF-e/NFC-e 4.00, CT-e 4.00, MDF-e 3.00, NFS-e Nacional e ANTT — **uso livre localmente, em CI/CD ou em nuvem**, exceto para `Excluded Parties` nos termos da `MITNC-1.0`, sem depender da instabilidade da homologação da SEFAZ e sem exigir PostgreSQL ou Node.js.

**Manual completo passo a passo (sem Swagger):** [MANUAL.md](./MANUAL.md)

**Aviso:** Todas as respostas forçam `<tpAmb>2</tpAmb>` (sem valor fiscal) e o servidor nunca envia dados para a SEFAZ, Receita Federal ou qualquer serviço externo.

## Diferenciais

- **Drop-In SOAP 1.2 + XML:** aponte a URL de homologação do seu cliente real diretamente para `/ws/*`.
- **Zero dependências externas / Zero DB:** binário único Go (pure stdlib) com estado em memória thread-safe.
- **Modo Caos Determinístico via HTTP Headers ou CNPJ gatilho:** simule `cStat` `204`, `215`, `297`, `528`, `539`, `610`, `656`, latência (`X-Mock-Delay-Ms`), `HTTP 504` (`X-Mock-HTTP-Status`) e diferenças de `xMotivo` entre perfil `sefaz` e `svrs`.
- **Validação estrutural `NT 2025.002` (IBS/CBS):** checagem básica de `IBSCBS`/`IBSCBSTot`, chave de acesso (44 dígitos + DV módulo 11) e soma dos itens vs `vNF`.
- **mTLS e checagem de XMLDSig opcionais:** via flags `-mtls`, `-cert`, `-key`, `-ca` e `-require-signature`.
- **Endpoint MCP (`POST /mcp`):** JSON-RPC 2.0 para agentes validarem XMLs e consultarem `cStat` offline.
- **Exemplos gratuitos em 3 linguagens:** `examples/go/`, `examples/python/` e `examples/delphi/` (sem componentes pagos).

## Como rodar

```bash
go run ./cmd/sefaz-mock -addr :8099
```

Com persistência opcional em arquivo JSON (sem precisar de banco externo):

```bash
go run ./cmd/sefaz-mock -addr :8099 -state-file ./sefaz-state.json
```

Com assinatura obrigatória (`cStat 297`):

```bash
go run ./cmd/sefaz-mock -addr :8099 -require-signature
```

Com TLS/mTLS opcional:

```bash
go run ./cmd/sefaz-mock -addr :8443 -cert server.pem -key server.key -ca ca.pem -mtls
```

Via Docker:

```bash
docker build -t sefaz-simulador .
docker run --rm -p 8099:8099 sefaz-simulador
```

## Endpoints

| Método | Rota | Descrição |
| --- | --- | --- |
| `GET` | `/` | Página de status local (contadores em tempo real e tabela de rotas) |
| `POST` | `/ws/NFeStatusServico4` | SOAP 1.2 Status do Serviço (`107`) |
| `POST` | `/ws/NFeAutorizacao4` | SOAP 1.2 Autorização síncrona (`100`/`104`) ou assíncrona `indSinc=0` (`103`), duplicidade (`204`/`539`), inutilizada (`206`), schema (`215`), assinatura (`297`), total (`610`) |
| `POST` | `/ws/NFeRetAutorizacao4` | SOAP 1.2 Consulta recibo assíncrono (`nRec` -> `104`/`100` ou `106`) |
| `POST` | `/ws/NFeConsultaProtocolo4` | SOAP 1.2 Consulta por `chNFe` (`100`/`217`) |
| `POST` | `/ws/NFeRecepcaoEvento4` | SOAP 1.2 Eventos / Cancelamento (`135`/`217`) |
| `POST` | `/ws/NFeInutilizacao4` | SOAP 1.2 Inutilização de numeração (`102`, bloqueia emissão futura na faixa com `206`) |
| `POST` | `/ws/NFeDistribuicaoDFe` | SOAP 1.2 DFe (`138` com `docZip` gzip+base64, `137` vazio, `656` após `-max-dist-hits`) |
| `POST` | `/ws/CTeStatusServicoV4` | SOAP 1.2 Status CT-e 4.00 (`107`) |
| `POST` | `/ws/CTeRecepcaoSincV4` | SOAP 1.2 CT-e 4.00 síncrono (rejeita `tpCTe=2` extinto -> `215`) |
| `POST` | `/ws/MDFeRecepcaoSinc` | SOAP 1.2 MDF-e 3.00 (vincula CT-e e bloqueia cancelamento -> `528`) |
| `POST` | `/ws/MDFeRecepcaoEvento` | SOAP 1.2 Encerramento MDF-e (`110112`, libera CT-e vinculado) |
| `POST` | `/nfse/v1/dps` | REST/JSON NFS-e Nacional (SEFIN/DPS com suporte `ibscbs`) |
| `POST` | `/antt/v1/ciot` | REST/JSON ANTT CIOT (bloqueia frete abaixo do piso mínimo -> `422`) |
| `POST` | `/antt/v1/vale-pedagio` | REST/JSON ANTT Vale-Pedágio (bloqueia pagamento em espécie -> `422`) |
| `GET` | `/v1/preview/{chave}` | Preview SVG offline do documento com marca `SEM VALOR FISCAL` |
| `GET` | `/v1/xml/{chave}` | Download do XML `nfeProc` simulado (`<tpAmb>2</tpAmb>`) |
| `POST` | `/v1/scenarios/seed` | Popula 3 documentos de exemplo (NF-e `55`, NFC-e `65`, CT-e `57`) |
| `GET` | `/v1/requests` | Inspeciona as últimas 50 requisições recebidas (método, rota, HTTP, latência, payload) |
| `POST` | `/v1/requests/{id}/replay` | Reenvia exatamente uma requisição capturada (1 clique) |
| `GET/POST` | `/v1/suite/run` | Executa a suíte integrada de **12 cenários fiscais** isolada e devolve relatório JSON |
| `GET/POST/DELETE` | `/v1/chaos` | Controla caos global (próximas N reqs em `/ws/NFe*`) sem mexer no client |
| `POST` | `/ws/svcan/*` e `/ws/svcrs/*` | Espelhos de contingência (permanecem saudáveis durante caos no primário) |
| `GET` | `/v1/test-cert.pem` | Baixa certificado TLS autoassinado (quando iniciado com `-generate-test-cert`) |
| `GET` | `/openapi.json` | Especificação OpenAPI 3.0 (importável em Postman, Insomnia e Bruno) |
| `POST` | `/v1/validate` | Validação REST JSON de XML NF-e/NFC-e |
| `GET` | `/v1/cstats` | Catálogo de `cStat` (`sefaz` vs `svrs`) |
| `POST` | `/v1/reset` | Limpa o estado em memória |
| `GET` | `/health` | Healthcheck JSON |
| `POST` | `/mcp` | JSON-RPC 2.0 MCP (`sefaz_validate_xml`, `sefaz_lookup_cstat`) |

## Headers de Modo Caos

| Header | Exemplo | Efeito |
| --- | --- | --- |
| `X-Mock-CStat` | `656` | Força o `cStat` de resposta |
| `X-Mock-Profile` | `svrs` ou `sefaz` | Alterna texto realista de `xMotivo` |
| `X-Mock-UF` | `31` | Define `cUF` da resposta |
| `X-Mock-Delay-Ms` | `2500` | Injeta latência para testar timeout |
| `X-Mock-HTTP-Status` | `504` | Força erro HTTP (teste de contingência SVC/offline) |

CNPJs gatilho (sem precisar de header): `00000000000215` (`215`) e `00000000000656` (`656`).

## Testes

```bash
go test -v ./...
```

## Ferramentas Online e Ecossistema

- **Validador online gratuito NT 2025.002 (`IBS/CBS`):** [https://zaptvupt.com.br/ferramentas/validador-nt-2025-002/](https://zaptvupt.com.br/ferramentas/validador-nt-2025-002/)
- **Emissão NF-e, NFC-e, NFS-e Nacional e DF-e:** [https://ecossistemafiscal.com.br/](https://ecossistemafiscal.com.br/)
- **Biblioteca / SDKs comerciais para Delphi e projetos fiscais:** [https://zaptvupt.com.br/dev/](https://zaptvupt.com.br/dev/)
- **Outros repositórios gratuitos (`MITNC-1.0`):**
  - [`linces/nfe-xml-lint-go`](https://github.com/linces/nfe-xml-lint-go)
  - [`linces/cnpj-alfanumerico-br`](https://github.com/linces/cnpj-alfanumerico-br)
  - [`linces/cnpj-alfanumerico-go`](https://github.com/linces/cnpj-alfanumerico-go)
  - [`linces/delphi-lc214-cclasstrib-reforma-2027`](https://github.com/linces/delphi-lc214-cclasstrib-reforma-2027)

## Licença

**MIT + NO CLAUDE License (`MITNC-1.0`)** — `SPDX-License-Identifier: LicenseRef-MITNC-1.0`  
Copyright (c) 2026 Linces Marques — ZaptVupt Engenharia.  
Consulte o texto integral em [LICENSE](./LICENSE).
