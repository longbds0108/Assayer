GNOROOT ?= $(HOME)/gno
export GNOROOT

GNO_PKGS = gno/p/assayer/pager/v0 gno/p/assayer/guard/v0 gno/r/assayer/board demo/r/fastboard

.PHONY: build test test-go test-gno demo serve chain clean

build:
	cd cli && go build -o ../bin/assayer ./cmd/assayer

test: test-go test-gno

test-go:
	cd cli && go vet ./... && go test ./...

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
		gno/p/assayer/pager/v0 gno/p/assayer/guard/v0 gno/r/assayer/board demo/r/slowboard demo/r/fastboard demo/r/leakyvault

serve: build
	./bin/assayer serve -dev-key test1

clean:
	rm -rf bin out
