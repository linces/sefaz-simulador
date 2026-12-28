package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// ValidationResult summarizes offline structural and NT 2025.002 checks on an NF-e/NFC-e XML.
type ValidationResult struct {
	Valid         bool     `json:"valid"`
	CStat         string   `json:"cStat"`
	XMotivo       string   `json:"xMotivo"`
	ChNFe         string   `json:"chNFe,omitempty"`
	CUF           string   `json:"cUF,omitempty"`
	Mod           string   `json:"mod,omitempty"`
	TpAmb         string   `json:"tpAmb,omitempty"`
	VNF           float64  `json:"vNF,omitempty"`
	SumProd       float64  `json:"sumProd,omitempty"`
	HasSignature  bool     `json:"hasSignature"`
	HasIBSCBS     bool     `json:"hasIBSCBS"`
	DigVal        string   `json:"digVal,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
	Errors        []string `json:"errors,omitempty"`
}

// ExtractInfNFeData parses an NF-e XML (standalone or wrapped inside SOAP 1.2) and validates key rules.
func ExtractInfNFeData(raw []byte, requireSignature bool, profile string) ValidationResult {
	res := ValidationResult{Valid: true, CStat: "100", XMotivo: xMotivoFor("100", profile)}

	body := string(raw)
	if strings.TrimSpace(body) == "" {
		return failValidation("215", profile, "XML vazio ou ausente.")
	}

	// Quick well-formedness check across the entire payload.
	dec := xml.NewDecoder(strings.NewReader(body))
	var (
		inInfNFe   bool
		inIde      bool
		inTotal    bool
		inICMSTot  bool
		inDet      bool
		inProd     bool
		inEvent    bool
		currentTag string
		vNFSet     bool
		vProdSum   float64
		vDescSum   float64
		vFreteSum  float64
		vOutroSum  float64
		vIBSSum    float64
		vCBSSum    float64
		inIBSCBST  bool
		ibscbsTag  bool
		emitCNPJ   string
		inEmit     bool
		idDest     string
		cfopList   []string
		vBC        float64
		pICMS      float64
		vICMS      float64
		hasICMS    bool
		inICMSItem bool
	)

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return failValidation("215", profile, fmt.Sprintf("XML malformado: %v", err))
		}

		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local
			currentTag = name
			switch name {
			case "infNFe":
				inInfNFe = true
				for _, a := range t.Attr {
					if a.Name.Local == "Id" {
						ch := strings.TrimPrefix(a.Value, "NFe")
						res.ChNFe = ch
					}
				}
			case "Signature":
				res.HasSignature = true
			case "ide":
				if inInfNFe {
					inIde = true
				}
			case "emit":
				if inInfNFe {
					inEmit = true
				}
			case "det":
				if inInfNFe {
					inDet = true
				}
			case "prod":
				if inDet {
					inProd = true
				}
			case "total":
				if inInfNFe {
					inTotal = true
				}
			case "ICMSTot":
				if inTotal {
					inICMSTot = true
				}
			case "IBSCBS", "gIBSCBS":
				res.HasIBSCBS = true
				ibscbsTag = true
			case "IBSCBSTot":
				res.HasIBSCBS = true
				inIBSCBST = true
			case "ICMS00", "ICMS10", "ICMS20":
				inICMSItem = true
			case "infEvento":
				inEvent = true
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "infNFe":
				inInfNFe = false
			case "ide":
				inIde = false
			case "emit":
				inEmit = false
			case "prod":
				inProd = false
			case "det":
				inDet = false
			case "ICMSTot":
				inICMSTot = false
			case "total":
				inTotal = false
			case "IBSCBSTot":
				inIBSCBST = false
			case "ICMS00", "ICMS10", "ICMS20":
				inICMSItem = false
			case "infEvento":
				inEvent = false
			}
			currentTag = ""
		case xml.CharData:
			val := strings.TrimSpace(string(t))
			if val == "" {
				continue
			}
			if inIde {
				switch currentTag {
				case "cUF":
					res.CUF = val
				case "mod":
					res.Mod = val
				case "tpAmb":
					res.TpAmb = val
				case "idDest":
					idDest = val
				}
			}
			if inICMSItem {
				switch currentTag {
				case "vBC":
					if f, err := strconv.ParseFloat(val, 64); err == nil {
						vBC = f
						hasICMS = true
					}
				case "pICMS":
					if f, err := strconv.ParseFloat(val, 64); err == nil {
						pICMS = f
					}
				case "vICMS":
					if f, err := strconv.ParseFloat(val, 64); err == nil {
						vICMS = f
					}
				}
			}
			if inProd && currentTag == "CFOP" {
				cfopList = append(cfopList, val)
			}
			if inEmit && currentTag == "CNPJ" {
				emitCNPJ = val
			}
			if inEvent && currentTag == "chNFe" && res.ChNFe == "" {
				res.ChNFe = val
			}
			if inProd {
				switch currentTag {
				case "vProd":
					if f, err := strconv.ParseFloat(val, 64); err == nil {
						vProdSum += f
					}
				case "vDesc":
					if f, err := strconv.ParseFloat(val, 64); err == nil {
						vDescSum += f
					}
				case "vFrete":
					if f, err := strconv.ParseFloat(val, 64); err == nil {
						vFreteSum += f
					}
				case "vOutro":
					if f, err := strconv.ParseFloat(val, 64); err == nil {
						vOutroSum += f
					}
				}
			}
			if inICMSTot && currentTag == "vNF" {
				if f, err := strconv.ParseFloat(val, 64); err == nil {
					res.VNF = f
					vNFSet = true
				}
			}
			if inIBSCBST {
				switch currentTag {
				case "vIBS":
					if f, err := strconv.ParseFloat(val, 64); err == nil {
						vIBSSum += f
					}
				case "vCBS":
					if f, err := strconv.ParseFloat(val, 64); err == nil {
						vCBSSum += f
					}
				}
			}
		}
	}

	// Calculate deterministic digest fingerprint for duplicate detection (204 vs 539).
	sum := sha256.Sum256(raw)
	res.DigVal = hex.EncodeToString(sum[:12])
	res.SumProd = vProdSum

	// If this is only a query/event XML without infNFe, return valid metadata.
	if res.ChNFe == "" {
		return failValidation("215", profile, "Tag infNFe/@Id ou chNFe nao encontrada no XML.")
	}

	if !IsValidAccessKey(res.ChNFe) {
		return failValidation("215", profile, fmt.Sprintf("Chave de acesso invalida (44 digitos + DV modulo 11): %s", res.ChNFe))
	}

	if res.CUF == "" && len(res.ChNFe) >= 2 {
		res.CUF = res.ChNFe[:2]
	}
	if res.Mod == "" && len(res.ChNFe) >= 22 {
		res.Mod = res.ChNFe[20:22]
	}

	// Magic CNPJ chaos trigger for tests without custom HTTP headers.
	if emitCNPJ == "00000000000215" {
		return failValidation("215", profile, "Falha de schema simulada por CNPJ gatilho.")
	}
	if emitCNPJ == "00000000000656" {
		return failValidation("656", profile, "Consumo indevido simulado por CNPJ gatilho.")
	}

	if requireSignature && !res.HasSignature {
		return failValidation("297", profile, "Assinatura digital XMLDSig ausente (-require-signature ativo).")
	}

	if res.TpAmb == "1" {
		res.Warnings = append(res.Warnings, "tpAmb=1 recebido no mock; todas as respostas forcam tpAmb=2 (sem valor fiscal).")
	}

	// Check NT 2025.002 IBS/CBS basic coherence.
	if ibscbsTag && (vIBSSum < 0 || vCBSSum < 0) {
		return failValidation("215", profile, "NT 2025.002: valores de vIBS/vCBS nao podem ser negativos.")
	}

	// Real ICMS 528 validation when vBC, pICMS and vICMS are provided.
	if hasICMS && vBC > 0 && pICMS > 0 {
		expectedICMS := vBC * (pICMS / 100.0)
		if math.Abs(vICMS-expectedICMS) > 0.05 {
			return failValidation("528", profile, fmt.Sprintf("vICMS (%.2f) difere de vBC*pICMS (%.2f).", vICMS, expectedICMS))
		}
	}

	// CFOP coherence vs idDest (1=interna expects 5xxx, 2=interestadual expects 6xxx).
	if idDest != "" {
		for _, cfop := range cfopList {
			if idDest == "1" && strings.HasPrefix(cfop, "6") {
				return failValidation("215", profile, fmt.Sprintf("Operacao interna (idDest=1) incompativel com CFOP interestadual %s.", cfop))
			}
			if idDest == "2" && strings.HasPrefix(cfop, "5") {
				return failValidation("215", profile, fmt.Sprintf("Operacao interestadual (idDest=2) incompativel com CFOP interno %s.", cfop))
			}
		}
	}

	// Check item sum vs vNF (tolerance 0.05 for rounding).
	if vNFSet && vProdSum > 0 {
		expected := vProdSum - vDescSum + vFreteSum + vOutroSum
		if math.Abs(res.VNF-expected) > 0.05 {
			return failValidation("610", profile, fmt.Sprintf("Total da NF (%.2f) difere do somatorio esperado dos itens (%.2f).", res.VNF, expected))
		}
	}

	return res
}

// IsValidAccessKey checks 44 numeric digits and official SEFAZ modulo-11 check digit.
func IsValidAccessKey(ch string) bool {
	if len(ch) != 44 {
		return false
	}
	for i := 0; i < 44; i++ {
		if ch[i] < '0' || ch[i] > '9' {
			return false
		}
	}
	weight := 2
	total := 0
	for i := 42; i >= 0; i-- {
		total += int(ch[i]-'0') * weight
		weight++
		if weight > 9 {
			weight = 2
		}
	}
	mod := total % 11
	dv := 0
	if mod >= 2 {
		dv = 11 - mod
	}
	return dv == int(ch[43]-'0')
}

func failValidation(cStat, profile, detail string) ValidationResult {
	return ValidationResult{
		Valid:   false,
		CStat:   cStat,
		XMotivo: fmt.Sprintf("%s (%s)", xMotivoFor(cStat, profile), detail),
		Errors:  []string{detail},
	}
}
