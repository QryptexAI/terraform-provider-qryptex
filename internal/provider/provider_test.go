package provider

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	qryptex "github.com/QryptexAI/qryptex-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestSchemasAreValid(t *testing.T) {
	ctx := context.Background()
	p := New("test")()
	for _, f := range p.Resources(ctx) {
		var resp resource.SchemaResponse
		f().Schema(ctx, resource.SchemaRequest{}, &resp)
		resp.Diagnostics.Append(resp.Schema.ValidateImplementation(ctx)...)
		if resp.Diagnostics.HasError() {
			t.Errorf("resource schema: %v", resp.Diagnostics)
		}
	}
	for _, f := range p.DataSources(ctx) {
		var resp datasource.SchemaResponse
		f().Schema(ctx, datasource.SchemaRequest{}, &resp)
		resp.Diagnostics.Append(resp.Schema.ValidateImplementation(ctx)...)
		if resp.Diagnostics.HasError() {
			t.Errorf("data source schema: %v", resp.Diagnostics)
		}
	}
}

func TestParseWindow(t *testing.T) {
	for in, want := range map[string]time.Duration{"30d": 720 * time.Hour, "0d": 0, "720h": 720 * time.Hour, "90m": 90 * time.Minute} {
		if got, err := parseWindow(in); err != nil || got != want {
			t.Errorf("parseWindow(%q) = %v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "30", "-1d", "xd", "1y"} {
		if _, err := parseWindow(bad); err == nil {
			t.Errorf("parseWindow(%q) accepted", bad)
		}
	}
}

var factories = map[string]func() (tfprotov6.ProviderServer, error){
	"qryptex": providerserver.NewProtocol6WithError(New("test")()),
}

// TestAccCertificateLifecycle runs the real Terraform CLI against a PKI:
//
//	TF_ACC=1 QRYPTEX_URL=… QRYPTEX_API_KEY=… go test ./internal/provider -run Acc
//
// The key needs certificate and profile permissions. It checks the A4 promise:
// apply issues, an apply inside the renewal window renews, destroy revokes.
func TestAccCertificateLifecycle(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("set TF_ACC=1, QRYPTEX_URL and QRYPTEX_API_KEY to run against a PKI")
	}
	name := fmt.Sprintf("tf-acc-%d", time.Now().UnixNano())
	config := func(renewBefore string) string {
		return fmt.Sprintf(`
resource "qryptex_certificate_profile" "web" {
  name           = %q
  key_usages     = ["digitalSignature"]
  ext_key_usages = ["serverAuth"]
  validity_days  = 90
}

resource "qryptex_certificate" "svc" {
  profile_id   = qryptex_certificate_profile.web.id
  common_name  = "svc.example.com"
  sans         = ["svc.example.com", "10.0.0.7"]
  renew_before = %q
}

data "qryptex_profile" "web" {
  name = qryptex_certificate_profile.web.name
}

data "qryptex_certificate_authorities" "all" {}

data "qryptex_ca_chain" "first" {
  ca_id = data.qryptex_certificate_authorities.all.items[0].id
}
`, name, renewBefore)
	}

	var firstSerial, lastID string
	tfresource.Test(t, tfresource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []tfresource.TestStep{
			{ // issue
				Config: config("30d"),
				Check: tfresource.ComposeAggregateTestCheckFunc(
					tfresource.TestCheckResourceAttr("qryptex_certificate.svc", "status", "ISSUED"),
					tfresource.TestCheckResourceAttrSet("qryptex_certificate.svc", "private_key_pem"),
					tfresource.TestCheckResourceAttrWith("qryptex_certificate.svc", "chain_pem", nonEmpty),
					tfresource.TestCheckResourceAttrPair("data.qryptex_profile.web", "id", "qryptex_certificate_profile.web", "id"),
					tfresource.TestCheckResourceAttrWith("data.qryptex_ca_chain.first", "chain_pem", nonEmpty),
					tfresource.TestCheckResourceAttrWith("qryptex_certificate.svc", "serial_number", func(v string) error { firstSerial = v; return nil }),
				),
			},
			{ // nothing to do outside the window
				Config:   config("30d"),
				PlanOnly: true,
			},
			{ // a window longer than the validity: this apply renews in place
				// (and every later plan would renew again, hence the non-empty plan)
				Config:             config("100d"),
				ExpectNonEmptyPlan: true,
				Check: tfresource.ComposeAggregateTestCheckFunc(
					tfresource.TestCheckResourceAttrWith("qryptex_certificate.svc", "serial_number", func(v string) error {
						if v == firstSerial {
							return fmt.Errorf("serial %s did not change: not renewed", v)
						}
						return nil
					}),
					tfresource.TestCheckResourceAttrWith("qryptex_certificate.svc", "id", func(v string) error { lastID = v; return nil }),
				),
			},
		},
		CheckDestroy: func(*terraform.State) error {
			c := qryptex.New(os.Getenv("QRYPTEX_URL"), os.Getenv("QRYPTEX_API_KEY"))
			cert, err := c.GetCertificate(context.Background(), lastID)
			if err != nil {
				return err
			}
			if cert.Status != "REVOKED" || cert.RevocationReason != qryptex.ReasonCessationOfOperation {
				return fmt.Errorf("after destroy the certificate is %s (reason %d), want REVOKED (5)", cert.Status, cert.RevocationReason)
			}
			return nil
		},
	})
}

func nonEmpty(v string) error {
	if v == "" {
		return fmt.Errorf("empty")
	}
	return nil
}
