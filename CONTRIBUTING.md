# Contribuindo

Obrigado por ajudar a melhorar o **`sefaz-simulador`**!

## Regras simples

1. **Zero dependências externas obrigatórias** — mantenha o servidor principal em Go pure stdlib para continuar compilando como binário único leve (`CGO_ENABLED=0`).
2. **100% offline / sem valor fiscal** — nunca adicione chamadas para SEFAZ, Receita Federal ou APIs externas; mantenha `<tpAmb>2</tpAmb>` em todas as respostas.
3. **Sem segredos ou certificados reais** no repositório.
4. **Rode os testes antes do PR:**

```bash
go vet ./...
go test -v ./...
```

## Ideias bem-vindas

- Novos códigos `cStat` e variações de `xMotivo` por UF/autorizador em `internal/server/responses.go`.
- Novas regras de validação `NT 2025.002` (`IBSCBS`) em `internal/server/xml_validator.go`.
- Exemplos adicionais em linguagens de uso comum no mercado fiscal brasileiro (sempre sem dependências pagas).
