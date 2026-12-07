package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// rpcClient is a thin Tendermint JSON-RPC client that speaks only the
// two methods the crawler needs: abci_query and status (to read the
// latest block height). The gnoclient package would also work, but it
// pulls a very large dependency tree into a 90-line binary.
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
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

// ABCIQuery wraps the tendermint abci_query call. On a non-zero response
// code it returns the response's log as an error so the caller can tell
// a missing path (log "unknown...") apart from a transport failure.
type abciResponse struct {
	Response struct {
		ResponseBase struct {
			Error *struct {
				Message string `json:"message"`
			} `json:"Error"`
			Data string `json:"Data"` // base64
			Log  string `json:"Log"`
		} `json:"ResponseBase"`
		Height string `json:"Height"`
	} `json:"response"`
}

func (c *rpcClient) ABCIQuery(path string, data []byte) ([]byte, error) {
	c.id++
	req := rpcRequest{
		JSONRPC: "2.0",
		ID:      c.id,
		Method:  "abci_query",
		Params: map[string]any{
			"path":   path,
			"data":   base64.StdEncoding.EncodeToString(data),
			"height": "0",
			"prove":  false,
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
		return nil, fmt.Errorf("rpc decode: %w; body=%q", err, body)
	}
	if parsed.Error != nil {
		return nil, parsed.Error
	}
	var abci abciResponse
	if err := json.Unmarshal(parsed.Result, &abci); err != nil {
		return nil, fmt.Errorf("rpc result decode: %w", err)
	}
	if abci.Response.ResponseBase.Error != nil {
		return nil, fmt.Errorf("abci error: %s (log: %s)",
			abci.Response.ResponseBase.Error.Message,
			abci.Response.ResponseBase.Log)
	}
	if abci.Response.ResponseBase.Data == "" {
		return nil, nil
	}
	val, err := base64.StdEncoding.DecodeString(abci.Response.ResponseBase.Data)
	if err != nil {
		return nil, fmt.Errorf("rpc value base64: %w", err)
	}
	return val, nil
}

// Status returns the latest block height as reported by the node.
func (c *rpcClient) Status() (int64, error) {
	c.id++
	req := rpcRequest{JSONRPC: "2.0", ID: c.id, Method: "status", Params: map[string]any{}}
	buf, _ := json.Marshal(req)
	hreq, _ := http.NewRequest(http.MethodPost, c.endpoint, bytes.NewReader(buf))
	hreq.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(hreq)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, err
	}
	if resp.StatusCode != 200 {
		return 0, fmt.Errorf("rpc http %d: %s", resp.StatusCode, body)
	}
	var parsed rpcResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return 0, err
	}
	if parsed.Error != nil {
		return 0, parsed.Error
	}
	var st struct {
		SyncInfo struct {
			LatestBlockHeight string `json:"latest_block_height"`
		} `json:"sync_info"`
	}
	if err := json.Unmarshal(parsed.Result, &st); err != nil {
		return 0, err
	}
	if st.SyncInfo.LatestBlockHeight == "" {
		return 0, errors.New("no latest_block_height in status")
	}
	var h int64
	_, err = fmt.Sscanf(st.SyncInfo.LatestBlockHeight, "%d", &h)
	return h, err
}
