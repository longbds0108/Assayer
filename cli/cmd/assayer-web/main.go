//go:build js && wasm

// Command assayer-web is Assayer's server compiled to WebAssembly, for the
// hosted dApp: the same handlers as `assayer serve`, called from app.js
// through globalThis.assayerFetch instead of HTTP. Static audits, board
// reads, comparisons and wallet signing run in the browser; gas measurement
// (gno test) and re-runs need the local app. The demos carry the gas that
// `gno test` measured when the site was built (demos.json, `make web`).
package main

import (
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall/js"

	"assayer/internal/chain"
	"assayer/internal/server"
)

//go:embed demos.json
var demosJSON []byte

// assayerBoard is the Assayer board's path; it is the same on the Onyx
// testnet and on mainnet (gnoland-1).
const assayerBoard = "gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board"

// sealedBoard is the commit-reveal board. It is deployed on mainnet only, so
// only the mainnet network sets it; the app shows the Sealed results switch there.
const sealedBoard = "gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer3/board"

func main() {
	var demos []server.WebDemo
	if err := json.Unmarshal(demosJSON, &demos); err != nil {
		panic(err)
	}
	cfg := server.Config{
		Web:      true,
		WebDemos: demos,
		// The first network is the one a new visitor starts on.
		Networks: []server.Network{
			{ID: "mainnet", Name: "Mainnet", RPC: chain.MainnetRPC, ChainID: chain.MainnetChainID, Board: assayerBoard,
				SealedBoard: sealedBoard, Gnoweb: chain.MainnetGnoweb, Up: true},
			{ID: "testnet", Name: "Testnet (Onyx)", RPC: chain.OnyxRPC, ChainID: chain.OnyxChainID, Board: assayerBoard,
				Indexer: chain.OnyxIndexer, Gnoweb: "https://onyx.testnets.gno.land", Faucet: chain.TestnetFaucet, Up: true},
		},
	}
	srv, err := server.New(cfg)
	if err != nil {
		panic(err)
	}
	h := srv.Handler()

	// assayerFetch(method, path, body) -> Promise<{status, body}>
	js.Global().Set("assayerFetch", js.FuncOf(func(_ js.Value, args []js.Value) any {
		method, path, body := args[0].String(), args[1].String(), ""
		if len(args) > 2 && args[2].Type() == js.TypeString {
			body = args[2].String()
		}
		return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, pr []js.Value) any {
			resolve := pr[0]
			go func() {
				req := httptest.NewRequest(method, path, strings.NewReader(body))
				if body != "" {
					req.Header.Set("Content-Type", "application/json")
				}
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				out, _ := io.ReadAll(rec.Result().Body)
				res := js.Global().Get("Object").New()
				res.Set("status", rec.Code)
				res.Set("body", string(out))
				resolve.Invoke(res)
			}()
			return nil
		}))
	}))
	js.Global().Set("assayerReady", true)
	if cb := js.Global().Get("onAssayerReady"); cb.Type() == js.TypeFunction {
		cb.Invoke()
	}
	_ = http.StatusOK
	select {}
}
