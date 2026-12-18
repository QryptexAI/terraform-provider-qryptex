package provider

import (
	"context"

	qryptex "github.com/QryptexAI/qryptex-go"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// qryptex_certificate_profile: what certificates issued under it contain.
type profileResource struct{ c *qryptex.Client }

type profileModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	KeyUsages    types.List   `tfsdk:"key_usages"`
	ExtKeyUsages types.List   `tfsdk:"ext_key_usages"`
	ValidityDays types.Int64  `tfsdk:"validity_days"`
	Public       types.Bool   `tfsdk:"public"`
	Group        types.String `tfsdk:"group"`
}

func newProfileResource() resource.Resource { return &profileResource{} }

func (r *profileResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_certificate_profile"
}

func (r *profileResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	r.c = clientFrom(req.ProviderData)
}

func (r *profileResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A certificate profile. Deleting it does not affect certificates already issued under it.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"name": schema.StringAttribute{Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}, Description: "Cannot be changed; a new name makes a new profile."},
			"key_usages": schema.ListAttribute{ElementType: types.StringType, Optional: true, Computed: true,
				PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()}, Description: "e.g. digitalSignature, keyEncipherment."},
			"ext_key_usages": schema.ListAttribute{ElementType: types.StringType, Optional: true, Computed: true,
				PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()}, Description: "e.g. serverAuth, clientAuth."},
			"validity_days": schema.Int64Attribute{Required: true},
			"public":        schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Usable by every department."},
			"group": schema.StringAttribute{Optional: true, Computed: true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}, Description: "The department that may use it."},
		},
	}
}

func (r *profileResource) request(ctx context.Context, m profileModel) qryptex.ProfileRequest {
	secs := m.ValidityDays.ValueInt64() * 86400
	pub := m.Public.ValueBool()
	req := qryptex.ProfileRequest{
		Name: m.Name.ValueString(), KeyUsages: fromList(ctx, m.KeyUsages), ExtKeyUsages: fromList(ctx, m.ExtKeyUsages),
		ValiditySeconds: &secs, Public: &pub,
	}
	if !m.Group.IsNull() && !m.Group.IsUnknown() {
		g := m.Group.ValueString()
		req.Group = &g
	}
	return req
}

func (r *profileResource) set(ctx context.Context, m *profileModel, p *qryptex.Profile) {
	m.ID = types.StringValue(p.ID)
	m.Name = types.StringValue(p.Name)
	m.KeyUsages = toList(ctx, p.KeyUsages)
	m.ExtKeyUsages = toList(ctx, p.ExtKeyUsages)
	m.ValidityDays = types.Int64Value(p.ValiditySeconds / 86400)
	m.Public = types.BoolValue(p.Public)
	m.Group = types.StringValue(p.Group)
}

func (r *profileResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan profileModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.c.CreateProfile(ctx, r.request(ctx, plan))
	if err != nil {
		resp.Diagnostics.AddError("The PKI did not create the profile", err.Error())
		return
	}
	r.set(ctx, &plan, p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *profileResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state profileModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.c.GetProfile(ctx, state.ID.ValueString())
	if isNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Cannot read the profile", err.Error())
		return
	}
	r.set(ctx, &state, p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *profileResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state profileModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.c.UpdateProfile(ctx, state.ID.ValueString(), r.request(ctx, plan))
	if err != nil {
		resp.Diagnostics.AddError("The PKI did not change the profile", err.Error())
		return
	}
	r.set(ctx, &plan, p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *profileResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state profileModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if err := r.c.DeleteProfile(ctx, state.ID.ValueString()); err != nil && !isNotFound(err) {
		resp.Diagnostics.AddError("Cannot delete the profile", err.Error())
	}
}

// ImportState: terraform import qryptex_certificate_profile.web <profile id>
func (r *profileResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}
