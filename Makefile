GNOROOT ?= $(HOME)/gno
export GNOROOT

GNO_PKGS = gno/p/assayer/pager/v0 gno/p/assayer/guard/v0 gno/r/assayer/board gno/r/assayer3/board demo/r/fastboard

.PHONY: build test test-go test-gno test-eval demo serve chain clean web web-demos vercel e2e

build:
	cd cli && go build -o ../bin/assayer ./cmd/assayer

test: test-go test-gno test-eval

# Everything, end to end, on a private local chain: see scripts/e2e-local.sh.
e2e:
	scripts/e2e-local.sh

test-go:
	cd cli && go vet ./... && go test ./...

# The evaluation scripts still run, and the confidence labels match verdicts.tsv.
test-eval:
	python3 docs/evaluation/score.py >/dev/null
	python3 docs/evaluation/confidence.py -check

test-gno:
	@for d in $(GNO_PKGS); do gno test ./$$d || exit 1; gno lint ./$$d || exit 1; done

demo: build
	./bin/assayer audit demo/r/leakyvault -out out/leakyvault
	./bin/assayer audit demo/r/slowboard -config demo/bench/slowboard.json -out out/slowboard
	./bin/assayer audit demo/r/fastboard -config demo/bench/slowboard.json -out out/fastboard
	-./bin/assayer diff out/slowboard/report.json out/fastboard/report.json

# make chain ADENA=g1...   also premines 100,000 GNOT to your Adena address
chain:
	gnodev local $(if $(ADENA),-add-account $(ADENA)=100000000000ugnot) \
		gno/p/assayer/pager/v0 gno/p/assayer/guard/v0 gno/r/assayer/board gno/r/assayer3/board demo/r/slowboard demo/r/fastboard demo/r/leakyvault

serve: build
	./bin/assayer serve -dev-key test1

# The hosted dApp in site/: the server compiled to WebAssembly plus the UI.
# web-demos re-measures the examples with gno test (needs gno); web reuses
# cli/cmd/assayer-web/demos.json. Files are overwritten in place.
web-demos: build
	./bin/assayer web-demos > cli/cmd/assayer-web/demos.json

web:
	mkdir -p site
	cp cli/internal/server/web/* site/
	r="$$(cd cli && go env GOROOT)"; cp "$$r/lib/wasm/wasm_exec.js" site/ 2>/dev/null || cp "$$r/misc/wasm/wasm_exec.js" site/
	cd cli && GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o ../site/assayer.wasm ./cmd/assayer-web
	gzip -9 -n -f site/assayer.wasm
	sed 's|<script src="app.js" type="module"></script>|<script>window.ASSAYER_WEB = true</script><script src="wasm_exec.js"></script><script src="app.js" type="module"></script>|' cli/internal/server/web/index.html > site/index.html
	cp deploy/vercel.json site/
	touch site/.nojekyll

# The app's one public address is GitHub Pages (pages.yml). The Vercel project
# this checkout is linked to (`vercel link`, .vercel/ is not committed) only
# redirects there, so older Vercel links still land on the app.
vercel:
	mkdir -p deploy/vercel-redirect/.vercel
	cp .vercel/project.json deploy/vercel-redirect/.vercel/
	cd deploy/vercel-redirect && vercel deploy --prod --yes

clean:
	rm -rf bin out
