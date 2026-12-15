// Package chain talks to a gno.land node: ABCI queries over JSON-RPC (stdlib
// only) and transactions through the gnokey binary.
package chain

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Well-known endpoints (docs.gno.land/resources/gnoland-networks).
const (
	OnyxRPC     = "https://rpc.onyx.testnets.gno.land:443"
	OnyxChainID = "onyx-1"
	OnyxIndexer = "https://indexer.onyx.testnets.gno.land/graphql/query"
	// LatestTestnetRPC always points at the current testnet; its chain ID
	// changes with each testnet, so read it from /status.
	LatestTestnetRPC = "https://rpc.latest.testnets.gno.land:443"
	TestnetGnoweb    = "https://latest.testnets.gno.land"
	TestnetFaucet    = "https://faucet.gno.land"
	MainnetRPC       = "https://rpc.gno.land:443"
	MainnetChainID   = "gnoland-1"
	MainnetGnoweb    = "https://gno.land"
	LocalRPC         = "127.0.0.1:26657"
	LocalGnoweb      = "http://127.0.0.1:8888"
)

// NetEndpoints maps a network name (the CLI's -net) to its RPC and chain ID.
func NetEndpoints(name string) (rpc, chainID string, ok bool) {
	switch strings.ToLower(name) {
	case "mainnet", "gnoland-1":
		return MainnetRPC, MainnetChainID, true
	case "onyx", "testnet", "onyx-1":
		return OnyxRPC, OnyxChainID, true
	}
	return "", "", false
}

// KnownChainID is the chain ID of a well-known RPC, or "".
func KnownChainID(rpc string) string {
	switch strings.TrimSuffix(rpc, "/") {
	case MainnetRPC, "https://rpc.gno.land":
		return MainnetChainID
	case OnyxRPC, "https://rpc.onyx.testnets.gno.land":
		return OnyxChainID
	}
	return ""
}

// ChainID reads the chain ID from the node's /status.
func (c *Client) ChainID() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL()+"/status", nil)
	if err != nil {
		return "", err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var st struct {
		Result struct {
			NodeInfo struct {
				Network string `json:"network"`
			} `json:"node_info"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return "", err
	}
	if st.Result.NodeInfo.Network == "" {
		return "", errors.New("no chain id in /status")
	}
	return st.Result.NodeInfo.Network, nil
}

// Client queries a node.
type Client struct {
	Remote string
	HTTP   *http.Client
}

// NewClient returns a client for remote ("127.0.0.1:26657", "https://…").
func NewClient(remote string) *Client {
	return &Client{Remote: remote, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// URL normalizes the remote to an http(s) URL.
func (c *Client) URL() string {
	r := c.Remote
	if !strings.HasPrefix(r, "http://") && !strings.HasPrefix(r, "https://") {
		if strings.HasSuffix(r, ":443") {
			r = "https://" + r
		} else {
			r = "http://" + r
		}
	}
	return strings.TrimSuffix(r, "/")
}

type rpcResp struct {
	Error *struct {
		Message string `json:"message"`
		Data    string `json:"data"`
	} `json:"error"`
	Result struct {
		Response struct {
			ResponseBase struct {
				Error json.RawMessage `json:"Error"`
				Data  string          `json:"Data"`
				Log   string          `json:"Log"`
			} `json:"ResponseBase"`
		} `json:"response"`
	} `json:"result"`
}

// Query runs abci_query and returns the decoded response data.
func (c *Client) Query(path, data string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "abci_query",
		"params": map[string]string{"path": path, "data": base64.StdEncoding.EncodeToString([]byte(data))},
	})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, c.URL(), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return "", err
	}
	var r rpcResp
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", fmt.Errorf("%s: bad RPC response: %w", c.URL(), err)
	}
	if r.Error != nil {
		return "", fmt.Errorf("rpc: %s %s", r.Error.Message, r.Error.Data)
	}
	rb := r.Result.Response.ResponseBase
	if len(rb.Error) > 0 && string(rb.Error) != "null" {
		msg := rb.Log
		if msg == "" {
			msg = string(rb.Error)
		}
		return "", errors.New(firstLine(msg))
	}
	dec, err := base64.StdEncoding.DecodeString(rb.Data)
	if err != nil {
		return "", err
	}
	return string(dec), nil
}

// QFile lists a package (path) or reads one file (path/name).
func (c *Client) QFile(path string) (string, error) { return c.Query("vm/qfile", path) }

// QRender calls Render(path) of a realm.
func (c *Client) QRender(pkgPath, path string) (string, error) {
	return c.Query("vm/qrender", pkgPath+":"+path)
}

// GasPrice returns ugnot per gas from auth/gasprice, e.g. 0.001.
func (c *Client) GasPrice() (float64, error) {
	out, err := c.Query("auth/gasprice", "")
	if err != nil {
		return 0, err
	}
	var gp struct {
		Gas   json.Number `json:"gas"`
		Price string      `json:"price"`
	}
	if err := json.Unmarshal([]byte(out), &gp); err != nil {
		return 0, err
	}
	gas, _ := gp.Gas.Float64()
	price, _ := strconv.ParseFloat(strings.TrimSuffix(gp.Price, "ugnot"), 64)
	if gas == 0 {
		return 0, errors.New("gas price: zero gas")
	}
	return price / gas, nil
}

// StoragePrice returns ugnot per byte from the vm params.
func (c *Client) StoragePrice() (int64, error) {
	out, err := c.Query("params/vm:p:storage_price", "")
	if err != nil {
		return 0, err
	}
	s := strings.Trim(strings.TrimSpace(out), `"`)
	return strconv.ParseInt(strings.TrimSuffix(s, "ugnot"), 10, 64)
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l != "" && !strings.HasPrefix(l, "--=") && !strings.HasPrefix(l, "Data:") && !strings.HasPrefix(l, "Msg Traces") {
			return l
		}
	}
	return s
}

// ---------------------------------------------------------------- gnokey

// Gnokey runs transactions with the gnokey binary.
type Gnokey struct {
	Bin      string // default "gnokey"
	Key      string
	Remote   string
	ChainID  string
	Home     string // optional keybase dir
	Password string // sent on stdin with -insecure-password-stdin
}

// TxResult is the parsed gnokey output.
type TxResult struct {
	GasWanted    int64  `json:"gasWanted"`
	GasUsed      int64  `json:"gasUsed"`
	StorageDelta int64  `json:"storageDelta"`
	StorageFee   string `json:"storageFee,omitempty"`
	Height       int64  `json:"height,omitempty"`
	Hash         string `json:"hash,omitempty"`
	Info         string `json:"info,omitempty"`
	Data         string `json:"data,omitempty"`
}

var (
	reGasWanted = regexp.MustCompile(`(?m)^GAS WANTED:\s*(\d+)`)
	reGasUsed   = regexp.MustCompile(`(?m)^GAS USED:\s*(\d+)`)
	reStorage   = regexp.MustCompile(`(?m)^STORAGE DELTA:\s*(-?\d+) bytes`)
	reStorFee   = regexp.MustCompile(`(?m)^STORAGE FEE:\s*(\S+)`)
	reHeight    = regexp.MustCompile(`(?m)^HEIGHT:\s*(\d+)`)
	reHash      = regexp.MustCompile(`(?m)^TX HASH:\s*(\S+)`)
	reInfo      = regexp.MustCompile(`(?m)^INFO:\s*(.*)$`)
	reData      = regexp.MustCompile(`(?m)^\((.*)\)\s*$`)
)

// ParseTx reads the summary gnokey prints after a call/run/simulation
// (format of gno.land/pkg/keyscli/root.go v1.8.0).
func ParseTx(out string) (TxResult, error) {
	var r TxResult
	m := reGasUsed.FindStringSubmatch(out)
	if m == nil {
		return r, fmt.Errorf("no GAS USED in gnokey output: %s", firstLine(out))
	}
	r.GasUsed, _ = strconv.ParseInt(m[1], 10, 64)
	if m := reGasWanted.FindStringSubmatch(out); m != nil {
		r.GasWanted, _ = strconv.ParseInt(m[1], 10, 64)
	}
	if m := reStorage.FindStringSubmatch(out); m != nil {
		r.StorageDelta, _ = strconv.ParseInt(m[1], 10, 64)
	}
	if m := reStorFee.FindStringSubmatch(out); m != nil {
		r.StorageFee = m[1]
	}
	if m := reHeight.FindStringSubmatch(out); m != nil {
		r.Height, _ = strconv.ParseInt(m[1], 10, 64)
	}
	if m := reHash.FindStringSubmatch(out); m != nil {
		r.Hash = m[1]
	}
	if m := reInfo.FindStringSubmatch(out); m != nil {
		r.Info = strings.TrimSpace(m[1])
	}
	if m := reData.FindStringSubmatch(out); m != nil {
		r.Data = m[1]
	}
	return r, nil
}

// TxOpts are the per-transaction knobs.
type TxOpts struct {
	GasWanted int64
	GasFee    string // e.g. "1000000ugnot"
	Simulate  string // "only", "test" (default) or "skip"
}

func (g Gnokey) bin() string {
	if g.Bin != "" {
		return g.Bin
	}
	return "gnokey"
}

func (g Gnokey) common(o TxOpts) []string {
	args := []string{"-gas-wanted", strconv.FormatInt(o.GasWanted, 10), "-gas-fee", o.GasFee,
		"-broadcast", "-chainid", g.ChainID, "-remote", g.Remote}
	if !g.prompts() {
		args = append(args, "-insecure-password-stdin")
	}
	if o.Simulate != "" {
		args = append(args, "-simulate", o.Simulate)
	}
	if g.Home != "" {
		args = append(args, "-home", g.Home)
	}
	return args
}

// CallArgs builds the argument list of `gnokey maketx call` (also shown to
// the user by `assayer submit` without -exec).
func (g Gnokey) CallArgs(pkgPath, fn string, args []string, o TxOpts) []string {
	a := []string{"maketx", "call", "-pkgpath", pkgPath, "-func", fn}
	for _, x := range args {
		a = append(a, "-args", x)
	}
	a = append(a, g.common(o)...)
	return append(a, g.Key)
}

// Call executes a realm function.
func (g Gnokey) Call(pkgPath, fn string, args []string, o TxOpts) (TxResult, string, error) {
	return g.exec(g.CallArgs(pkgPath, fn, args, o))
}

// Send transfers coins (e.g. "10000000000ugnot") to an address.
func (g Gnokey) Send(to, amount string, o TxOpts) (TxResult, string, error) {
	a := append([]string{"maketx", "send", "-to", to, "-send", amount}, g.common(o)...)
	return g.exec(append(a, g.Key))
}

// Run executes a Gno script with `maketx run`.
func (g Gnokey) Run(script string, o TxOpts) (TxResult, string, error) {
	dir, err := os.MkdirTemp("", "assayer-run-")
	if err != nil {
		return TxResult{}, "", err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "main.gno")
	if err := os.WriteFile(file, []byte(script), 0o644); err != nil {
		return TxResult{}, "", err
	}
	a := append([]string{"maketx", "run"}, g.common(o)...)
	a = append(a, g.Key, file)
	return g.exec(a)
}

func (g Gnokey) exec(args []string) (TxResult, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, g.bin(), args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if g.prompts() {
		// gnokey reads the password from the terminal without echo and
		// prints its prompt on stderr, which the user has to see.
		cmd.Stdin = os.Stdin
		cmd.Stderr = io.MultiWriter(&out, os.Stderr)
	} else {
		cmd.Stdin = strings.NewReader(g.Password + "\n")
	}
	err := cmd.Run()
	s := out.String()
	res, perr := ParseTx(s)
	if err != nil {
		return res, s, fmt.Errorf("gnokey %s: %s", args[1], firstLine(s))
	}
	return res, s, perr
}

// prompts says whether gnokey should ask for the password itself: no
// password was given and stdin is a terminal. Otherwise the password (empty
// for a key without one) is piped with -insecure-password-stdin.
func (g Gnokey) prompts() bool {
	if g.Password != "" {
		return false
	}
	st, err := os.Stdin.Stat()
	if err != nil || st.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	// /dev/null is a character device too, but nobody can type into it.
	if null, err := os.Stat(os.DevNull); err == nil && os.SameFile(st, null) {
		return false
	}
	return true
}

// ShellQuote renders a command for display.
func ShellQuote(bin string, args []string) string {
	parts := []string{bin}
	for _, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\"'$|;&()<>*?`\\") {
			a = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
		parts = append(parts, a)
	}
	return strings.Join(parts, " ")
}
