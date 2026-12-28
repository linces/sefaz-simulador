package server

import (
	"encoding/json"
	"net/http"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"POST required"}`, http.StatusMethodNotAllowed)
		return
	}
	var req rpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		_ = json.NewEncoder(w).Encode(rpcResponse{JSONRPC: "2.0", ID: nil, Error: &rpcError{Code: -32700, Message: "parse error"}})
		return
	}

	switch req.Method {
	case "initialize":
		_ = json.NewEncoder(w).Encode(rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"serverInfo":      map[string]any{"name": "sefaz-dropin-mock", "version": "1.0.0"},
				"capabilities":    map[string]any{"tools": map[string]any{}},
			},
		})
	case "tools/list":
		_ = json.NewEncoder(w).Encode(rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": []map[string]any{
					{
						"name":        "sefaz_validate_xml",
						"description": "Valida estruturalmente um XML NF-e/NFC-e 4.00 (chave mod 11, soma vNF, IBS/CBS NT 2025.002 e XMLDSig) totalmente offline.",
						"inputSchema": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"xml":     map[string]any{"type": "string"},
								"profile": map[string]any{"type": "string", "enum": []string{"sefaz", "svrs"}},
							},
							"required": []string{"xml"},
						},
					},
					{
						"name":        "sefaz_lookup_cstat",
						"description": "Lista codigos cStat e diferencas de xMotivo entre SEFAZ propria e SVRS.",
						"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
					},
				},
			},
		})
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			_ = json.NewEncoder(w).Encode(rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid params"}})
			return
		}
		var payload any
		switch params.Name {
		case "sefaz_validate_xml":
			rawXML, _ := params.Arguments["xml"].(string)
			profile, _ := params.Arguments["profile"].(string)
			payload = ExtractInfNFeData([]byte(rawXML), s.cfg.RequireSignature, profile)
		case "sefaz_lookup_cstat":
			payload = map[string]any{"cStats": ListCStats()}
		default:
			_ = json.NewEncoder(w).Encode(rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "unknown tool"}})
			return
		}
		txt, _ := json.MarshalIndent(payload, "", "  ")
		_ = json.NewEncoder(w).Encode(rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"content": []map[string]any{{"type": "text", "text": string(txt)}}},
		})
	default:
		_ = json.NewEncoder(w).Encode(rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found"}})
	}
}
