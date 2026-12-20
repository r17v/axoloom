package mcp

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

func newSessionID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "sess-fallback"
	}
	return hex.EncodeToString(b[:])
}

// ServeHTTP exposes the MCP server over Streamable HTTP (JSON-RPC 2.0 POST requests).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
	if err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(rpcResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &rpcError{Code: -32700, Message: "failed to read request body"},
		})
		return
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(rpcResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &rpcError{Code: -32600, Message: "empty JSON-RPC payload"},
		})
		return
	}

	sessionID := strings.TrimSpace(r.Header.Get("Mcp-Session-Id"))
	var reqs []rpcRequest
	isBatch := trimmed[0] == '['
	if isBatch {
		if err := json.Unmarshal(trimmed, &reqs); err != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(rpcResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &rpcError{Code: -32700, Message: "invalid JSON-RPC batch"},
			})
			return
		}
	} else {
		var req rpcRequest
		if err := json.Unmarshal(trimmed, &req); err != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(rpcResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &rpcError{Code: -32700, Message: "invalid JSON-RPC request"},
			})
			return
		}
		reqs = []rpcRequest{req}
	}

	if sessionID == "" {
		for _, req := range reqs {
			if req.Method == "initialize" {
				sessionID = newSessionID()
				break
			}
		}
	}
	if sessionID != "" {
		w.Header().Set("Mcp-Session-Id", sessionID)
	} else {
		sessionID = "http-stateless"
	}

	var resps []rpcResponse
	for _, req := range reqs {
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}
		resps = append(resps, s.handleRequestForSession(req, sessionID))
	}
	if len(resps) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	if isBatch {
		_ = enc.Encode(resps)
	} else {
		_ = enc.Encode(resps[0])
	}
}
