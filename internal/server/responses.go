package server

import (
	"fmt"
	"strings"
	"time"
)

// CStatEntry documents common NF-e/NFC-e status codes supported by the mock.
type CStatEntry struct {
	CStat       string `json:"cStat"`
	SEFAZText   string `json:"sefaz"`
	SVRSText    string `json:"svrs"`
	Description string `json:"description"`
}

var cStatCatalog = []CStatEntry{
	{"100", "Autorizado o uso da NF-e", "Autorizado o uso da NF-e", "Documento autorizado em ambiente de simulacao."},
	{"102", "Inutilizacao de numero homologado", "Inutilizacao de numero homologado", "Faixa de numeracao inutilizada no simulador."},
	{"103", "Lote recebido com sucesso", "Lote recebido com sucesso", "Lote assincrono aceito; consultar via NFeRetAutorizacao4."},
	{"104", "Lote processado", "Lote processado", "Lote sincrono/assincrono processado com sucesso."},
	{"106", "Lote nao localizado", "Lote nao localizado", "Numero de recibo (nRec) nao encontrado."},
	{"107", "Servico em Operacao", "Servico em Operacao", "Webservice disponivel."},
	{"135", "Evento registrado e vinculado a NF-e", "Evento registrado e vinculado a NF-e", "Evento (ex.: cancelamento/CC-e) registrado."},
	{"137", "Nenhum documento localizado", "Nenhum documento localizado", "Consulta DFe sem novos documentos."},
	{"204", "Rejeicao: Duplicidade de NF-e", "Rejeicao: Duplicidade de NF-e [nRec:mock]", "Mesma chave de acesso e mesmo conteudo."},
	{"206", "Rejeicao: NF-e ja esta inutilizada na Base de dados da SEFAZ", "Rejeicao: NF-e ja esta inutilizada na Base de dados da SVRS", "Numero dentro de faixa previamente inutilizada."},
	{"215", "Rejeicao: Falha no schema XML", "Rejeicao: Falha no schema XML do lote de NFe", "XML malformado, chave invalida ou tag fora do padrao."},
	{"217", "Rejeicao: NF-e nao consta na base de dados da SEFAZ", "Rejeicao: NF-e nao consta na base de dados da SVRS", "Chave consultada nao existe no store."},
	{"297", "Rejeicao: Assinatura difere do calculado", "Rejeicao: Assinatura difere do calculado", "Assinatura XMLDSig ausente ou invalida."},
	{"528", "Rejeicao: Valor do ICMS difere do produto BC e Aliquota", "Rejeicao: Valor do ICMS difere do produto BC e Aliquota", "Divergencia de calculo tributario."},
	{"539", "Rejeicao: Duplicidade de NF-e, com diferenca na Chave de Acesso", "Rejeicao: Duplicidade de NF-e com diferenca na Chave de Acesso", "Chave repetida com digest/conteudo diferente."},
	{"610", "Rejeicao: Total da NF difere do somatorio dos Valores compoe o valor Total da NF", "Rejeicao: Total da NF difere do somatorio dos Valores que compoem o valor Total da NF", "vNF diferente da soma dos itens."},
	{"656", "Rejeicao: Consumo Indevido", "Rejeicao: Consumo Indevido (aguardar 1 hora)", "Rate limit ou loop de consultas DFe."},
}

func xMotivoFor(cStat, profile string) string {
	isSVRS := strings.EqualFold(profile, "svrs")
	for _, e := range cStatCatalog {
		if e.CStat == cStat {
			if isSVRS {
				return e.SVRSText
			}
			return e.SEFAZText
		}
	}
	return fmt.Sprintf("Status simulado %s", cStat)
}

// ListCStats returns the full catalog of supported cStat codes.
func ListCStats() []CStatEntry {
	out := make([]CStatEntry, len(cStatCatalog))
	copy(out, cStatCatalog)
	return out
}

func nowSEFAZ() string {
	return time.Now().Format("2006-01-02T15:04:05-07:00")
}

func soapEnvelope(resultTag, innerXML string) []byte {
	s := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<soap12:Envelope xmlns:soap12="http://www.w3.org/2003/05/soap-envelope">
  <soap12:Body>
    <%s xmlns="http://www.portalfiscal.inf.br/nfe/wsdl/%s">
      %s
    </%s>
  </soap12:Body>
</soap12:Envelope>`, resultTag, strings.TrimSuffix(resultTag, "Result"), innerXML, resultTag)
	return []byte(s)
}

func statusServicoSOAP(cUF, cStat, xMotivo string) []byte {
	inner := fmt.Sprintf(`<retConsStatServ versao="4.00" xmlns="http://www.portalfiscal.inf.br/nfe">
        <tpAmb>2</tpAmb>
        <verAplic>SEFAZ-MOCK-1.0</verAplic>
        <cStat>%s</cStat>
        <xMotivo>%s</xMotivo>
        <cUF>%s</cUF>
        <dhRecbto>%s</dhRecbto>
        <tMed>1</tMed>
      </retConsStatServ>`, cStat, xmlEscape(xMotivo), cUF, nowSEFAZ())
	return soapEnvelope("nfeStatusServicoNFResult", inner)
}

func autorizacaoSOAP(cUF, chNFe, nProt, digVal, cStat, xMotivo string) []byte {
	prot := ""
	if chNFe != "" && cStat == "100" {
		prot = fmt.Sprintf(`<protNFe versao="4.00">
          <infProt>
            <tpAmb>2</tpAmb>
            <verAplic>SEFAZ-MOCK-1.0</verAplic>
            <chNFe>%s</chNFe>
            <dhRecbto>%s</dhRecbto>
            <nProt>%s</nProt>
            <digVal>%s</digVal>
            <cStat>%s</cStat>
            <xMotivo>%s</xMotivo>
          </infProt>
        </protNFe>`, chNFe, nowSEFAZ(), nProt, digVal, cStat, xmlEscape(xMotivo))
	}
	loteStat := cStat
	loteMotivo := xMotivo
	if cStat == "100" {
		loteStat = "104"
		loteMotivo = "Lote processado"
	}
	inner := fmt.Sprintf(`<retEnviNFe versao="4.00" xmlns="http://www.portalfiscal.inf.br/nfe">
        <tpAmb>2</tpAmb>
        <verAplic>SEFAZ-MOCK-1.0</verAplic>
        <cStat>%s</cStat>
        <xMotivo>%s</xMotivo>
        <cUF>%s</cUF>
        <dhRecbto>%s</dhRecbto>
        %s
      </retEnviNFe>`, loteStat, xmlEscape(loteMotivo), cUF, nowSEFAZ(), prot)
	return soapEnvelope("nfeAutorizacaoLoteResult", inner)
}

func consultaProtocoloSOAP(cUF, chNFe, nProt, cStat, xMotivo string) []byte {
	prot := ""
	if nProt != "" {
		prot = fmt.Sprintf(`<protNFe versao="4.00"><infProt><tpAmb>2</tpAmb><verAplic>SEFAZ-MOCK-1.0</verAplic><chNFe>%s</chNFe><dhRecbto>%s</dhRecbto><nProt>%s</nProt><cStat>%s</cStat><xMotivo>%s</xMotivo></infProt></protNFe>`,
			chNFe, nowSEFAZ(), nProt, cStat, xmlEscape(xMotivo))
	}
	inner := fmt.Sprintf(`<retConsSitNFe versao="4.00" xmlns="http://www.portalfiscal.inf.br/nfe">
        <tpAmb>2</tpAmb>
        <verAplic>SEFAZ-MOCK-1.0</verAplic>
        <cStat>%s</cStat>
        <xMotivo>%s</xMotivo>
        <cUF>%s</cUF>
        <dhRecbto>%s</dhRecbto>
        <chNFe>%s</chNFe>
        %s
      </retConsSitNFe>`, cStat, xmlEscape(xMotivo), cUF, nowSEFAZ(), chNFe, prot)
	return soapEnvelope("nfeConsultaNFResult", inner)
}

func eventoSOAP(cUF, chNFe, tpEvento, nProt, cStat, xMotivo string) []byte {
	inner := fmt.Sprintf(`<retEnvEvento versao="1.00" xmlns="http://www.portalfiscal.inf.br/nfe">
        <idLote>1</idLote>
        <tpAmb>2</tpAmb>
        <verAplic>SEFAZ-MOCK-1.0</verAplic>
        <cOrgao>%s</cOrgao>
        <cStat>128</cStat>
        <xMotivo>Lote de Evento Processado</xMotivo>
        <retEvento versao="1.00">
          <infEvento>
            <tpAmb>2</tpAmb>
            <verAplic>SEFAZ-MOCK-1.0</verAplic>
            <cOrgao>%s</cOrgao>
            <cStat>%s</cStat>
            <xMotivo>%s</xMotivo>
            <chNFe>%s</chNFe>
            <tpEvento>%s</tpEvento>
            <nSeqEvento>1</nSeqEvento>
            <dhRegEvento>%s</dhRegEvento>
            <nProt>%s</nProt>
          </infEvento>
        </retEvento>
      </retEnvEvento>`, cUF, cUF, cStat, xmlEscape(xMotivo), chNFe, tpEvento, nowSEFAZ(), nProt)
	return soapEnvelope("nfeRecepcaoEventoResult", inner)
}

func distDFeSOAP(cStat, xMotivo, nsu string) []byte {
	inner := fmt.Sprintf(`<retDistDFeInt versao="1.01" xmlns="http://www.portalfiscal.inf.br/nfe">
        <tpAmb>2</tpAmb>
        <verAplic>SEFAZ-MOCK-1.0</verAplic>
        <cStat>%s</cStat>
        <xMotivo>%s</xMotivo>
        <dhResp>%s</dhResp>
        <ultNSU>%s</ultNSU>
        <maxNSU>%s</maxNSU>
      </retDistDFeInt>`, cStat, xmlEscape(xMotivo), nowSEFAZ(), nsu, nsu)
	return soapEnvelope("nfeDistDFeInteresseResult", inner)
}

func retAutorizacaoAsyncSOAP(cUF, nRec string) []byte {
	inner := fmt.Sprintf(`<retEnviNFe versao="4.00" xmlns="http://www.portalfiscal.inf.br/nfe">
        <tpAmb>2</tpAmb>
        <verAplic>SEFAZ-SIMULADOR-1.1</verAplic>
        <cStat>103</cStat>
        <xMotivo>Lote recebido com sucesso</xMotivo>
        <cUF>%s</cUF>
        <dhRecbto>%s</dhRecbto>
        <infRec>
          <nRec>%s</nRec>
          <tMed>1</tMed>
        </infRec>
      </retEnviNFe>`, cUF, nowSEFAZ(), nRec)
	return soapEnvelope("nfeAutorizacaoLoteResult", inner)
}

func retAutorizacaoPollSOAP(cUF, nRec, chNFe, nProt, digVal, cStat, xMotivo string) []byte {
	loteStat := "104"
	loteMotivo := "Lote processado"
	prot := ""
	if cStat == "106" {
		loteStat = "106"
		loteMotivo = xMotivo
	} else if chNFe != "" {
		prot = fmt.Sprintf(`<protNFe versao="4.00">
          <infProt>
            <tpAmb>2</tpAmb>
            <verAplic>SEFAZ-SIMULADOR-1.1</verAplic>
            <chNFe>%s</chNFe>
            <dhRecbto>%s</dhRecbto>
            <nProt>%s</nProt>
            <digVal>%s</digVal>
            <cStat>%s</cStat>
            <xMotivo>%s</xMotivo>
          </infProt>
        </protNFe>`, chNFe, nowSEFAZ(), nProt, digVal, cStat, xmlEscape(xMotivo))
	}
	inner := fmt.Sprintf(`<retConsReciNFe versao="4.00" xmlns="http://www.portalfiscal.inf.br/nfe">
        <tpAmb>2</tpAmb>
        <verAplic>SEFAZ-SIMULADOR-1.1</verAplic>
        <nRec>%s</nRec>
        <cStat>%s</cStat>
        <xMotivo>%s</xMotivo>
        <cUF>%s</cUF>
        <dhRecbto>%s</dhRecbto>
        %s
      </retConsReciNFe>`, nRec, loteStat, xmlEscape(loteMotivo), cUF, nowSEFAZ(), prot)
	return soapEnvelope("nfeRetAutorizacaoLoteResult", inner)
}

func inutilizacaoSOAP(cUF, cnpj, mod, serie, nIni, nFin, nProt, cStat, xMotivo string) []byte {
	inner := fmt.Sprintf(`<retInutNFe versao="4.00" xmlns="http://www.portalfiscal.inf.br/nfe">
        <infInut>
          <tpAmb>2</tpAmb>
          <verAplic>SEFAZ-SIMULADOR-1.1</verAplic>
          <cStat>%s</cStat>
          <xMotivo>%s</xMotivo>
          <cUF>%s</cUF>
          <CNPJ>%s</CNPJ>
          <mod>%s</mod>
          <serie>%s</serie>
          <nNFIni>%s</nNFIni>
          <nNFFin>%s</nNFFin>
          <dhRecbto>%s</dhRecbto>
          <nProt>%s</nProt>
        </infInut>
      </retInutNFe>`, cStat, xmlEscape(xMotivo), cUF, cnpj, mod, serie, nIni, nFin, nowSEFAZ(), nProt)
	return soapEnvelope("nfeInutilizacaoNFResult", inner)
}

func xmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
}
