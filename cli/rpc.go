package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// rpcClient is a tiny Tendermint JSON-RPC client; only abci_query is
// needed by the CLI (reads only, no transactions).
type rpcClient struct {
	endpoint string
	http     *http.Client
	id       int
}

func newRPCClient(endpoint string) *rpcClient {
	return &rpcClient{
		endpoint: endpoint,
		http:     &http.Client{Timeout: 30 * time.Second},
	}
}

type rpcRequest struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      int            `json:"id"`
	Method  string         `json:"method"`
	Params  map[string]any `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    string `json:"data"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("rpc %d: %s %s", e.Code, e.Message, e.Data) }

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

type abciResponse struct {
	Response struct {
		Code  uint32 `json:"code"`
		Value string `json:"value"`
		Log   string `json:"log"`
	} `json:"response"`
}

func (c *rpcClient) ABCIQuery(path string, data []byte) ([]byte, error) {
	c.id++
	req := rpcRequest{
		JSONRPC: "2.0", ID: c.id, Method: "abci_query",
		Params: map[string]any{
			"path": path, "data": fmt.Sprintf("%X", data),
			"height": "0", "prove": false,
		},
	}
	buf, _ := json.Marshal(req)
	hreq, err := http.NewRequest(http.MethodPost, c.endpoint, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(hreq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("rpc http %d: %s", resp.StatusCode, body)
	}
	var parsed rpcResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("rpc decode: %w", err)
	}
	if parsed.Error != nil {
		return nil, parsed.Error
	}
	var abci abciResponse
	if err := json.Unmarshal(parsed.Result, &abci); err != nil {
		return nil, err
	}
	if abci.Response.Code != 0 {
		return nil, fmt.Errorf("abci %d: %s", abci.Response.Code, abci.Response.Log)
	}
	if abci.Response.Value == "" {
		return nil, nil
	}
	return base64.StdEncoding.DecodeString(abci.Response.Value)
}

// QEval wraps vm/qeval. The data payload is "<pkgpath>.<expression>",
// matching gnoclient's convention.
func (c *rpcClient) QEval(pkgPath, expr string) (string, error) {
	data := []byte(pkgPath + "." + expr)
	raw, err := c.ABCIQuery("vm/qeval", data)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// QFile wraps vm/qfile; returns the raw body for a file path, or the
// newline-separated listing when called on a package path.
func (c *rpcClient) QFile(path string) ([]byte, error) {
	return c.ABCIQuery("vm/qfile", []byte(path))
}
