# Manual Prático — `sefaz-simulador`

Guia direto ao ponto para instalar, testar **NF-e (55)**, **NFC-e (65)**, **CT-e (57)**, **MDF-e (58)**, **NFS-e Nacional**, **ANTT** e **Reforma Tributária (`IBS/CBS`)** no seu computador ou CI/CD — **sem depender da homologação da SEFAZ**.

> **Aviso importante:** Todas as respostas saem com `<tpAmb>2</tpAmb>` e aviso `SIMULACAO — SEM VALOR FISCAL`. O programa nunca envia dados para a SEFAZ, Receita Federal ou qualquer servidor externo.

---

## 1. Começar em 30 segundos

### Opção A — Binário pronto (mais fácil)
1. Baixe o arquivo do seu sistema na aba [Releases](https://github.com/linces/sefaz-simulador/releases):
   - Windows: `sefaz-simulador-windows-amd64.exe`
   - Linux: `sefaz-simulador-linux-amd64` (ou `arm64`)
   - macOS (Apple Silicon): `sefaz-simulador-darwin-arm64`
2. Execute no terminal:

```bash
./sefaz-simulador-windows-amd64.exe -addr :8099
```

3. Abra no navegador: **`http://127.0.0.1:8099/`**

### Opção B — Via código-fonte (Go 1.24+)
```bash
git clone https://github.com/linces/sefaz-simulador.git
cd sefaz-simulador
go run ./cmd/sefaz-mock -addr :8099
```

### Opção C — Via Docker
```bash
docker build -t sefaz-simulador .
docker run --rm -p 8099:8099 sefaz-simulador
```

---

## 2. Flags úteis na inicialização

| Flag | Exemplo | Para que serve |
|---|---|---|
| `-addr` | `:8099` | Endereço e porta do servidor |
| `-uf` | `31` | UF padrão (`31` = MG, `35` = SP, `41` = PR, etc.) |
| `-state-file` | `./estado.json` | Salva notas, recibos, inutilizações e MDF-es entre reinícios (sem banco externo) |
| `-require-signature` | *(sem valor)* | Exige `<Signature>` XMLDSig no XML; se faltar, rejeita com **`cStat 297`** |
| `-max-dist-hits` | `20` | Quantidade de consultas DFe antes de simular bloqueio **`cStat 656`** |
| `-generate-test-cert` | *(sem valor)* | Sobe em **HTTPS** com certificado autoassinado em memória (download em `/v1/test-cert.pem`) |
| `-cert` / `-key` / `-ca` / `-mtls` | caminhos `.pem` | Ativa TLS/mTLS com certificado próprio de teste |

---

## 3. Primeiro teste rápido (sem escrever código)

1. Abra **`http://127.0.0.1:8099/`** no navegador.
2. Clique em **`Gerar 3 exemplos`** — o simulador cria na hora uma **NF-e (`55`)**, uma **NFC-e (`65`)** e um **CT-e (`57`)** com chaves válidas (módulo 11).
3. Na tabela **Documentos no simulador**:
   - Clique em **`XML`** para baixar o `nfeProc` simulado.
   - Clique em **`SVG`** para abrir o preview visual (A4 para `55`/`57`, **bobina térmica `80mm`** para `NFC-e 65`).
4. Para rodar a bateria automática de verificação:

```bash
python examples/self_test.py http://127.0.0.1:8099
```

---

## 4. Como testar NFC-e (mod. 65)

1. Envie o XML SOAP 1.2 com `<mod>65</mod>` para `POST http://127.0.0.1:8099/ws/NFeAutorizacao4`.
2. Abra `http://127.0.0.1:8099/v1/preview/{CHAVE_44_DIGITOS}` para visualizar o **cupom vertical em bobina `80mm`** (com total, status, ambiente `2` e área QR-Code v3).
3. Para simular cancelamento ou **cancelamento por substituição**, envie `tpEvento=110111` ou `110112` para `/ws/NFeRecepcaoEvento4`.

---

## 5. Como testar falhas reais e contingência (`SVC-AN`, `SVC-RS`, `EPEC`)

### Jeito 1 — Pelo painel (ideal para ACBr, NFePHP e Delphi sem alterar código)
Em **`http://127.0.0.1:8099/`**, use os botões:
- **`Caos: 3x 504`** — derruba as próximas 3 chamadas em `/ws/NFe*` com `HTTP 504`. Os espelhos **`/ws/svcan/*`** e **`/ws/svcrs/*`** continuam saudáveis (`107`/`100`) para você validar o fallback do seu sistema.
- **`Caos: 3x 656 SVRS`** — força rejeição de consumo indevido com texto típico da SVRS.
- **`Restaurar`** — volta ao funcionamento normal imediatamente.

### Jeito 2 — Por headers HTTP (ideal para testes automatizados / CI)
| Header | Exemplo | Efeito |
|---|---|---|
| `X-Mock-CStat` | `656` | Força o código de retorno |
| `X-Mock-Profile` | `svrs` ou `sefaz` | Alterna texto de `xMotivo` |
| `X-Mock-Delay-Ms` | `3000` | Simula lentidão/timeout |
| `X-Mock-HTTP-Status` | `504` | Simula indisponibilidade HTTP |
| `X-Mock-UF` | `35` | Define a UF da resposta |

### Jeito 3 — CNPJs gatilho (sem header e sem painel)
- `00000000000215` → força **`cStat 215`** (falha de schema).
- `00000000000656` → força **`cStat 656`** (consumo indevido).

### EPEC (`110140`)
Envie `tpEvento=110140` para `/ws/NFeRecepcaoEvento4` — o simulador registra o evento com **`cStat 135`** mesmo se a nota ainda não tiver sido emitida no store principal.

---

## 6. O que o simulador valida automaticamente

- **Chave de acesso:** 44 dígitos + dígito verificador módulo 11 (`cStat 215`).
- **Duplicidade real:** mesma chave + mesmo conteúdo = **`204`**; mesma chave + conteúdo diferente = **`539`**.
- **Soma de itens vs `vNF`:** divergência acima de R$ 0,05 = **`610`**.
- **ICMS real (`ICMS00/10/20`):** `vICMS` divergente de `vBC * pICMS / 100` = **`528`**.
- **CFOP x `idDest`:** `idDest=1` (interna) com CFOP `6xxx` ou `idDest=2` (interestadual) com CFOP `5xxx` = **`215`**.
- **Reforma Tributária (`NT 2025.002`):** detecta tags `IBSCBS` / `IBSCBSTot` e rejeita valores negativos (`215`).
- **Inutilização (`NFeInutilizacao4`):** homologa a faixa (`102`) e bloqueia qualquer emissão futura dentro dela com **`206`**.
- **Vínculo CT-e × MDF-e:** rejeita `tpCTe=2` extinto (`215`); bloqueia cancelamento de CT-e enquanto houver MDF-e aberto (`528`) e libera após encerramento `110112`.
- **ANTT:** CIOT abaixo do piso mínimo = `422`; Vale-Pedágio em espécie = `422`.

---

## 7. Como usar em ACBr, NFePHP, Go, Python e Delphi

- **ACBr / NFePHP:** mapeamento completo das 11 URLs SOAP 1.2 em [`docs/INTEGRACAO_ACBR_NFEPHP.md`](docs/INTEGRACAO_ACBR_NFEPHP.md).
- **Go (stdlib):** [`examples/go/main.go`](examples/go/main.go)
- **Python (stdlib):** [`examples/python/client.py`](examples/python/client.py)
- **Delphi (`THTTPClient` puro):** [`examples/delphi/uSefazMockClient.pas`](examples/delphi/uSefazMockClient.pas)
- **Postman / Insomnia / Bruno:** [`examples/postman_collection.json`](examples/postman_collection.json)
- **Exemplos `curl`:** [`docs/EXEMPLOS_CURL.md`](docs/EXEMPLOS_CURL.md)

---

## 8. Depurar o que seu sistema enviou

- Abra **`http://127.0.0.1:8099/v1/requests`** (ou clique em **`Ultimas reqs`** na tela inicial) para ver as últimas **50 requisições** (horário, método, rota, status HTTP, latência e headers de caos).
- Para reiniciar todo o estado em memória entre baterias de teste, envie `POST /v1/reset`.

---

## 9. Perguntas frequentes (FAQ)

- **Preciso instalar PostgreSQL ou Node.js?** Não. É um único binário sem banco externo.
- **Meus dados ou certificados saem da minha máquina?** Não. Tudo roda 100% local e offline.
- **Posso usar no GitHub Actions / CI?** Sim. Basta subir o binário Linux em background e rodar seus testes contra `http://127.0.0.1:8099`.
- **Posso alterar e usar em empresa?** Sim, salvo entidades excluídas pelos termos da licença **`MITNC-1.1` (`MIT + No Claude / No Capture`, `LicenseRef-MITNC-1.1`)**. Veja o texto completo em [LICENSE](./LICENSE).
