package provider

import (
	"context"
	"time"

	qryptex "github.com/QryptexAI/qryptex-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// --- qryptex_profile: find a profile by name or id ---

type profileDataSource struct{ c *qryptex.Client }

type profileDataModel struct {
	Name         types.String `tfsdk:"name"`
	ID           types.String `tfsdk:"id"`
	KeyUsages    types.List   `tfsdk:"key_usages"`
	ExtKeyUsages types.List   `tfsdk:"ext_key_usages"`
	ValidityDays types.Int64  `tfsdk:"validity_days"`
}

func newProfileDataSource() datasource.DataSource { return &profileDataSource{} }

func (d *profileDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_profile"
}

func (d *profileDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	d.c = clientFrom(req.ProviderData)
}

func (d *profileDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A certificate profile this key may use, found by name (or id).",
		Attributes: map[string]schema.Attribute{
			"name":           schema.StringAttribute{Required: true},
			"id":             schema.StringAttribute{Computed: true},
			"key_usages":     schema.ListAttribute{ElementType: types.StringType, Computed: true},
			"ext_key_usages": schema.ListAttribute{ElementType: types.StringType, Computed: true},
			"validity_days":  schema.Int64Attribute{Computed: true},
		},
	}
}

func (d *profileDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m profileDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := d.c.FindProfile(ctx, m.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Profile not found", err.Error())
		return
	}
	m.ID = types.StringValue(p.ID)
	m.KeyUsages = toList(ctx, p.KeyUsages)
	m.ExtKeyUsages = toList(ctx, p.ExtKeyUsages)
	m.ValidityDays = types.Int64Value(p.ValiditySeconds / 86400)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// --- qryptex_certificate_authorities: the organization's CAs ---

type casDataSource struct{ c *qryptex.Client }

type caModel struct {
	ID        types.String `tfsdk:"id"`
	Tier      types.String `tfsdk:"tier"`
	ParentID  types.String `tfsdk:"parent_id"`
	SubjectDN types.String `tfsdk:"subject_dn"`
	CertPEM   types.String `tfsdk:"cert_pem"`
	NotAfter  types.String `tfsdk:"not_after"`
}

type casDataModel struct {
	Items []caModel `tfsdk:"items"`
}

func newCAsDataSource() datasource.DataSource { return &casDataSource{} }

func (d *casDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_certificate_authorities"
}

func (d *casDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	d.c = clientFrom(req.ProviderData)
}

func (d *casDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The organization's CAs: root, intermediate and issuing.",
		Attributes: map[string]schema.Attribute{
			"items": schema.ListNestedAttribute{Computed: true, NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"id":         schema.StringAttribute{Computed: true},
					"tier":       schema.StringAttribute{Computed: true, Description: "root, intermediate or issuing"},
					"parent_id":  schema.StringAttribute{Computed: true},
					"subject_dn": schema.StringAttribute{Computed: true},
					"cert_pem":   schema.StringAttribute{Computed: true},
					"not_after":  schema.StringAttribute{Computed: true},
				},
			}},
		},
	}
}

func (d *casDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	cas, err := d.c.ListCAs(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Cannot list the CAs", err.Error())
		return
	}
	m := casDataModel{Items: []caModel{}}
	for _, ca := range cas {
		m.Items = append(m.Items, caModel{
			ID: types.StringValue(ca.ID), Tier: types.StringValue(ca.Tier), ParentID: types.StringValue(ca.ParentID),
			SubjectDN: types.StringValue(ca.SubjectDN), CertPEM: types.StringValue(ca.CertPEM),
			NotAfter: types.StringValue(ca.NotAfter.UTC().Format(time.RFC3339)),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// --- qryptex_ca_chain: a CA's certificate and its parents, for trust stores ---

type caChainDataSource struct{ c *qryptex.Client }

type caChainModel struct {
	CAID     types.String `tfsdk:"ca_id"`
	ChainPEM types.String `tfsdk:"chain_pem"`
}

func newCAChainDataSource() datasource.DataSource { return &caChainDataSource{} }

func (d *caChainDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ca_chain"
}

func (d *caChainDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	d.c = clientFrom(req.ProviderData)
}

func (d *caChainDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A CA's certificate followed by its parents up to the root, as PEM.",
		Attributes: map[string]schema.Attribute{
			"ca_id":     schema.StringAttribute{Required: true},
			"chain_pem": schema.StringAttribute{Computed: true},
		},
	}
}

func (d *caChainDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m caChainModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	chain, err := d.c.CAChain(ctx, m.CAID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Cannot read the CA chain", err.Error())
		return
	}
	m.ChainPEM = types.StringValue(chain)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
