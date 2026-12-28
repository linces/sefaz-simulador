# Exemplos rápidos (curl)

## 1. Status do serviço (107)

```bash
curl -X POST http://127.0.0.1:8099/ws/NFeStatusServico4 \
  -H "Content-Type: application/soap+xml; charset=utf-8" \
  -d '<consStatServ versao="4.00"><tpAmb>2</tpAmb><cUF>31</cUF></consStatServ>'
```

## 2. Forçar rejeição `656` com texto `SVRS`

```bash
curl -X POST http://127.0.0.1:8099/ws/NFeStatusServico4 \
  -H "X-Mock-CStat: 656" \
  -H "X-Mock-Profile: svrs"
```

## 3. Manifestação do Destinatário (`210210` Ciência da Operação)

```bash
curl -X POST http://127.0.0.1:8099/ws/NFeRecepcaoEvento4 \
  -H "Content-Type: application/soap+xml; charset=utf-8" \
  -d '<envEvento><infEvento><chNFe>31261212345678000195550010000004441000004443</chNFe><tpEvento>210210</tpEvento></infEvento></envEvento>'
```

## 4. NFS-e Nacional (DPS JSON)

```bash
curl -X POST http://127.0.0.1:8099/nfse/v1/dps \
  -H "Content-Type: application/json" \
  -d '{"prestador":"12345678000195","ibscbs":{"vIBS":1.2,"vCBS":8.8}}'
```

## 5. ANTT CIOT (teste de bloqueio abaixo do piso)

```bash
curl -X POST http://127.0.0.1:8099/antt/v1/ciot \
  -H "Content-Type: application/json" \
  -d '{"rntrc":"12345678","valorFrete":500,"pisoMinimo":900}'
```

## 6. Baixar XML `nfeProc` ou abrir preview SVG

```bash
curl -O http://127.0.0.1:8099/v1/xml/{CHAVE_44_DIGITOS}
curl -O http://127.0.0.1:8099/v1/preview/{CHAVE_44_DIGITOS}
```
