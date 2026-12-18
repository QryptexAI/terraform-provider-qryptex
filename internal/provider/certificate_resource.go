package provider

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	qryptex "github.com/QryptexAI/qryptex-go"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// qryptex_certificate: issued on create, renewed in place on the first apply
// inside renew_before of expiry, revoked on destroy.
type certificateResource struct{ c *qryptex.Client }

type certificateModel struct {
	ID              types.String `tfsdk:"id"`
	ProfileID       types.String `tfsdk:"profile_id"`
	CommonName      types.String `tfsdk:"common_name"`
	SANs            types.List   `tfsdk:"sans"`
	KeyType         types.String `tfsdk:"key_type"`
	CSRPEM          types.String `tfsdk:"csr_pem"`
	SubCAID         types.String `tfsdk:"sub_ca_id"`
	RenewBefore     types.String `tfsdk:"renew_before"`
	RevokeOnDestroy types.Bool   `tfsdk:"revoke_on_destroy"`
	SerialNumber    types.String `tfsdk:"serial_number"`
	CertificatePEM  types.String `tfsdk:"certificate_pem"`
	ChainPEM        types.String `tfsdk:"chain_pem"`
	PrivateKeyPEM   types.String `tfsdk:"private_key_pem"`
	NotBefore       types.String `tfsdk:"not_before"`
	NotAfter        types.String `tfsdk:"not_after"`
	Status          types.String `tfsdk:"status"`
}

func newCertificateResource() resource.Resource { return &certificateResource{} }

func (r *certificateResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_certificate"
}

func (r *certificateResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	r.c = clientFrom(req.ProviderData)
}

func (r *certificateResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		Description: "A certificate. The private key is made by the provider and kept in the state (sensitive), " +
			"unless csr_pem is given. Renewed in place on the first apply within renew_before of expiry; revoked on destroy.",
		Attributes: map[string]schema.Attribute{
			"id":          schema.StringAttribute{Computed: true, Description: "The current certificate's id; changes on renewal.", PlanModifiers: keep},
			"profile_id":  schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "The profile to issue under."},
			"common_name": schema.StringAttribute{Required: true, PlanModifiers: replace},
			"sans": schema.ListAttribute{ElementType: types.StringType, Optional: true,
				PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplace()},
				Description:   "DNS names, IP addresses or email addresses. Default: the common name."},
			"key_type": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("EC_P256"), PlanModifiers: replace,
				Description: "EC_P256, EC_P384, RSA_2048, RSA_3072, RSA_4096, ED25519, ML_DSA_44, ML_DSA_65 or ML_DSA_87. Ignored with csr_pem."},
			"csr_pem": schema.StringAttribute{Optional: true, PlanModifiers: replace,
				Description: "Your own CSR (PEM), when the key must not be in the Terraform state. It is sent again on renewal."},
			"sub_ca_id": schema.StringAttribute{Optional: true, PlanModifiers: replace, Description: "Issue from this sub-CA instead of the default."},
			"renew_before": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("30d"),
				Description: "Renew on the first apply this long before expiry: days (30d) or a Go duration (720h)."},
			"revoke_on_destroy": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true),
				Description: "Revoke the certificate (cessation of operation) when it is destroyed."},
			"serial_number":   schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"certificate_pem": schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"chain_pem":       schema.StringAttribute{Computed: true, PlanModifiers: keep, Description: "The certificate followed by its issuing CAs."},
			"private_key_pem": schema.StringAttribute{Computed: true, Sensitive: true, PlanModifiers: keep, Description: "PKCS#8; empty with csr_pem."},
			"not_before":      schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"not_after":       schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"status":          schema.StringAttribute{Computed: true, PlanModifiers: keep},
		},
	}
}

// ModifyPlan turns an apply inside the renewal window into an in-place renewal.
func (r *certificateResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var state, plan certificateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || plan.RenewBefore.IsUnknown() {
		return
	}
	window, err := parseWindow(plan.RenewBefore.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("renew_before"), "Invalid renew_before", err.Error())
		return
	}
	notAfter, err := time.Parse(time.RFC3339, state.NotAfter.ValueString())
	if err != nil || time.Now().Before(notAfter.Add(-window)) {
		return
	}
	for _, a := range []string{"id", "serial_number", "certificate_pem", "chain_pem", "not_before", "not_after", "status"} {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(a), types.StringUnknown())...)
	}
}

func (r *certificateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan certificateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := parseWindow(plan.RenewBefore.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("renew_before"), "Invalid renew_before", err.Error())
		return
	}
	csr, keyPEM := plan.CSRPEM.ValueString(), ""
	if csr == "" {
		key, err := qryptex.GenerateKey(plan.KeyType.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("key_type"), "Cannot make the key", err.Error())
			return
		}
		if keyPEM, err = qryptex.MarshalKey(key); err == nil {
			csr, err = qryptex.CreateCSR(key, plan.CommonName.ValueString(), sansOf(ctx, plan))
		}
		if err != nil {
			resp.Diagnostics.AddError("Cannot make the CSR", err.Error())
			return
		}
	}
	cert, err := r.c.IssueCertificate(ctx, qryptex.IssueRequest{CSR: csr, ProfileID: plan.ProfileID.ValueString(), SubCAID: plan.SubCAID.ValueString()})
	if err != nil {
		resp.Diagnostics.AddError("The PKI did not issue the certificate", err.Error())
		return
	}
	if keyPEM == "" {
		plan.PrivateKeyPEM = types.StringValue("")
	} else {
		plan.PrivateKeyPEM = types.StringValue(keyPEM)
	}
	r.setIssued(ctx, &plan, cert)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *certificateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state certificateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	cert, err := r.c.GetCertificate(ctx, state.ID.ValueString())
	if isNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Cannot read the certificate", err.Error())
		return
	}
	// Revoked outside Terraform: drop it, so the next apply issues a new one.
	if strings.EqualFold(cert.Status, "REVOKED") {
		resp.State.RemoveResource(ctx)
		return
	}
	state.Status = types.StringValue(cert.Status)
	state.NotAfter = types.StringValue(cert.NotAfter.UTC().Format(time.RFC3339))
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *certificateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state certificateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !plan.SerialNumber.IsUnknown() { // only renew_before / revoke_on_destroy changed
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}
	csr := plan.CSRPEM.ValueString()
	if csr == "" {
		key, err := qryptex.ParseKey(state.PrivateKeyPEM.ValueString())
		if err == nil {
			csr, err = qryptex.CreateCSR(key, plan.CommonName.ValueString(), sansOf(ctx, plan))
		}
		if err != nil {
			resp.Diagnostics.AddError("Cannot make the renewal CSR from the stored key", err.Error())
			return
		}
	}
	cert, err := r.c.RenewCertificate(ctx, state.ID.ValueString(), csr)
	if err != nil {
		resp.Diagnostics.AddError("The PKI did not renew the certificate", err.Error())
		return
	}
	plan.PrivateKeyPEM = state.PrivateKeyPEM
	r.setIssued(ctx, &plan, cert)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *certificateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state certificateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !state.RevokeOnDestroy.ValueBool() {
		return
	}
	_, err := r.c.RevokeCertificate(ctx, state.ID.ValueString(), qryptex.ReasonCessationOfOperation)
	if err != nil && !isNotFound(err) && !alreadyRevoked(err) {
		resp.Diagnostics.AddError("Cannot revoke the certificate", err.Error())
	}
}

func (r *certificateResource) setIssued(ctx context.Context, m *certificateModel, cert *qryptex.Certificate) {
	chain := cert.ChainPEM
	if chain == "" {
		if full, err := r.c.CertificateChain(ctx, cert.ID); err == nil {
			chain = full
		}
	}
	m.ID = types.StringValue(cert.ID)
	m.SerialNumber = types.StringValue(cert.SerialNumber)
	m.CertificatePEM = types.StringValue(cert.PEM)
	m.ChainPEM = types.StringValue(chain)
	m.NotBefore = types.StringValue(cert.NotBefore.UTC().Format(time.RFC3339))
	m.NotAfter = types.StringValue(cert.NotAfter.UTC().Format(time.RFC3339))
	m.Status = types.StringValue(cert.Status)
}

func sansOf(ctx context.Context, m certificateModel) []string {
	if s := fromList(ctx, m.SANs); len(s) > 0 {
		return s
	}
	return []string{m.CommonName.ValueString()}
}

// alreadyRevoked: revoking twice is refused as an invalid state change (409).
func alreadyRevoked(err error) bool {
	var e *qryptex.Error
	return errors.As(err, &e) && e.Status == 409 && e.Code == "INVALID_STATE"
}

// parseWindow reads "30d" or a Go duration such as "720h".
func parseWindow(s string) (time.Duration, error) {
	if d, ok := strings.CutSuffix(s, "d"); ok {
		n, err := strconv.Atoi(d)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("%q: want a whole number of days, e.g. 30d", s)
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("%q: want days (30d) or a duration (720h)", s)
	}
	return d, nil
}
