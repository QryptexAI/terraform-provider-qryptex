// Package provider is the Terraform provider for the Qryptex PKI. It calls the PKI
// through the Go client (qryptex-go) with an API key.
package provider

import (
	"context"
	"errors"
	"os"

	qryptex "github.com/QryptexAI/qryptex-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type qryptexProvider struct{ version string }

type providerModel struct {
	URL    types.String `tfsdk:"url"`
	APIKey types.String `tfsdk:"api_key"`
}

// New returns the provider; version is the provider's own release.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &qryptexProvider{version: version} }
}

func (p *qryptexProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "qryptex"
	resp.Version = p.version
}

func (p *qryptexProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Certificates and PKI setup in a Qryptex PKI, through an API key (Administration → API keys).",
		Attributes: map[string]schema.Attribute{
			"url": schema.StringAttribute{
				Optional:    true,
				Description: "The PKI's address, e.g. https://pki.example.com. Default: the QRYPTEX_URL environment variable.",
			},
			"api_key": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "An API key (qpk_…). Default: the QRYPTEX_API_KEY environment variable.",
			},
		},
	}
}

func (p *qryptexProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	url, key := cfg.URL.ValueString(), cfg.APIKey.ValueString()
	if url == "" {
		url = os.Getenv("QRYPTEX_URL")
	}
	if key == "" {
		key = os.Getenv("QRYPTEX_API_KEY")
	}
	if url == "" {
		resp.Diagnostics.AddAttributeError(path.Root("url"), "No PKI address", "Set url in the provider block or QRYPTEX_URL.")
	}
	if key == "" {
		resp.Diagnostics.AddAttributeError(path.Root("api_key"), "No API key", "Set api_key in the provider block or QRYPTEX_API_KEY. An organization admin makes keys under Administration → API keys.")
	}
	if resp.Diagnostics.HasError() {
		return
	}
	c := qryptex.New(url, key)
	resp.ResourceData, resp.DataSourceData = c, c
}

func (p *qryptexProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{newCertificateResource, newProfileResource}
}

func (p *qryptexProvider) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{newProfileDataSource, newCAsDataSource, newCAChainDataSource}
}

// --- shared helpers ---

func clientFrom(data any) *qryptex.Client {
	c, _ := data.(*qryptex.Client)
	return c
}

func isNotFound(err error) bool {
	var e *qryptex.Error
	return errors.As(err, &e) && e.Status == 404
}

func toList(ctx context.Context, ss []string) types.List {
	if ss == nil {
		ss = []string{}
	}
	l, _ := types.ListValueFrom(ctx, types.StringType, ss)
	return l
}

func fromList(ctx context.Context, l types.List) []string {
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	var out []string
	l.ElementsAs(ctx, &out, false)
	return out
}
