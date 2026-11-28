package chain

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Deployment is one package added on chain.
type Deployment struct {
	Height  int64  `json:"height"`
	PkgPath string `json:"pkgpath"`
	Creator string `json:"creator"`
	TxHash  string `json:"txhash"`
}

// RecentDeployments asks a tx-indexer GraphQL endpoint for successful
// MsgAddPackage transactions above height whose path starts with prefix.
func RecentDeployments(indexer string, height int64, prefix string, limit int) ([]Deployment, error) {
	q := fmt.Sprintf(`{ getTransactions(where: {block_height: {gt: %d}, success: {eq: true}, messages: {value: {MsgAddPackage: {package: {path: {like: %q}}}}}}, order: {heightAndIndex: ASC}) { block_height hash messages { value { ... on MsgAddPackage { creator package { path } } } } } }`,
		height, prefix)
	body, _ := json.Marshal(map[string]string{"query": q})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, indexer, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	var out struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
		Data struct {
			Txs []struct {
				Height   int64  `json:"block_height"`
				Hash     string `json:"hash"`
				Messages []struct {
					Value struct {
						Creator string `json:"creator"`
						Package struct {
							Path string `json:"path"`
						} `json:"package"`
					} `json:"value"`
				} `json:"messages"`
			} `json:"getTransactions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("indexer: %w", err)
	}
	if len(out.Errors) > 0 {
		return nil, fmt.Errorf("indexer: %s", out.Errors[0].Message)
	}
	var ds []Deployment
	for _, tx := range out.Data.Txs {
		for _, m := range tx.Messages {
			p := m.Value.Package.Path
			if p == "" || !strings.HasPrefix(p, prefix) {
				continue
			}
			ds = append(ds, Deployment{Height: tx.Height, PkgPath: p, Creator: m.Value.Creator, TxHash: tx.Hash})
			if limit > 0 && len(ds) >= limit {
				return ds, nil
			}
		}
	}
	return ds, nil
}

// LatestHeight returns the indexer's latest block height.
func LatestHeight(indexer string) (int64, error) {
	body := []byte(`{"query":"{ latestBlockHeight }"}`)
	req, err := http.NewRequest(http.MethodPost, indexer, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	c := &http.Client{Timeout: 30 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var out struct {
		Data struct {
			Latest int64 `json:"latestBlockHeight"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return 0, err
	}
	return out.Data.Latest, nil
}
