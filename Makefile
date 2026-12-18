test:
	go vet ./...
	go test ./...

testacc:
	TF_ACC=1 go test ./internal/provider -run Acc -count=1 -v

build:
	go build -o bin/terraform-provider-qryptex .

.PHONY: test testacc build

# make release VERSION=0.1.0 — builds and signs dist/ (see scripts/release.sh)
release:
	scripts/release.sh $(VERSION)

.PHONY: release
