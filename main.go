// Command terraform-provider-qryptex is the Terraform and OpenTofu provider for the Qryptex PKI.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/QryptexAI/terraform-provider-qryptex/internal/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
)

// version is set at build time (-ldflags "-X main.version=…").
var version = "dev"

func main() {
	debug := flag.Bool("debug", false, "run with support for debuggers such as delve")
	flag.Parse()
	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/qryptexai/qryptex",
		Debug:   *debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
