package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/scalr/go-scalr/v2/scalr/client"
	"github.com/scalr/go-scalr/v2/scalr/ops/agent_pool_mtls_certificate"
	"github.com/scalr/go-scalr/v2/scalr/schemas"

	"github.com/scalr/terraform-provider-scalr/internal/framework"
	"github.com/scalr/terraform-provider-scalr/internal/framework/validation/stringvalidation"
)

// Compile-time interface checks
var (
	_ resource.Resource               = &agentPoolMTLSCertificateResource{}
	_ resource.ResourceWithConfigure  = &agentPoolMTLSCertificateResource{}
	_ resource.ResourceWithModifyPlan = &agentPoolMTLSCertificateResource{}
)

func newAgentPoolMTLSCertificateResource() resource.Resource {
	return &agentPoolMTLSCertificateResource{}
}

// agentPoolMTLSCertificateResource defines the resource implementation.
type agentPoolMTLSCertificateResource struct {
	framework.ResourceWithScalrClient
}

// agentPoolMTLSCertificateResourceModel describes the resource data model.
type agentPoolMTLSCertificateResourceModel struct {
	Id                  types.String `tfsdk:"id"`
	AgentPoolID         types.String `tfsdk:"agent_pool_id"`
	CSRPEM              types.String `tfsdk:"csr_pem"`
	NotValidAfter       types.String `tfsdk:"not_valid_after"`
	ReplaceFingerprints types.Bool   `tfsdk:"replace_fingerprints"`
	CertificatePEM      types.String `tfsdk:"certificate_pem"`
	Fingerprint         types.String `tfsdk:"fingerprint"`
	SerialNumber        types.String `tfsdk:"serial_number"`
}

// agentPoolMTLSCertificateResourceModelFromAPI maps the certificate to the model. The API returns
// the CSR and the certificate PEM only when it signs the CSR, and does not store
// replace_fingerprints, so they come from the prior model.
func agentPoolMTLSCertificateResourceModelFromAPI(
	cert *schemas.AgentPoolMTLSCertificate,
	prior *agentPoolMTLSCertificateResourceModel,
) *agentPoolMTLSCertificateResourceModel {
	return &agentPoolMTLSCertificateResourceModel{
		Id:                  types.StringValue(cert.ID),
		AgentPoolID:         prior.AgentPoolID,
		CSRPEM:              prior.CSRPEM,
		NotValidAfter:       notValidAfterValue(prior.NotValidAfter, cert.Attributes.NotValidAfter),
		ReplaceFingerprints: prior.ReplaceFingerprints,
		CertificatePEM:      prior.CertificatePEM,
		Fingerprint:         types.StringValue(cert.Attributes.Fingerprint),
		SerialNumber:        types.StringValue(cert.Attributes.SerialNumber),
	}
}

// Scalr stores expiry times in whole UTC seconds.
func sameCertificateExpiry(a, b types.String) bool {
	if a.Equal(b) {
		return true
	}
	left, leftErr := time.Parse(time.RFC3339, a.ValueString())
	right, rightErr := time.Parse(time.RFC3339, b.ValueString())
	return leftErr == nil && rightErr == nil && left.Truncate(time.Second).Equal(right.Truncate(time.Second))
}

func notValidAfterValue(prior types.String, apiTime time.Time) types.String {
	expiry := types.StringValue(apiTime.UTC().Format(time.RFC3339))
	if sameCertificateExpiry(prior, expiry) {
		return prior
	}
	return expiry
}

// certificateFingerprint returns the SHA-256 fingerprint of a PEM certificate as lowercase hex,
// the form the API stores.
func certificateFingerprint(certificatePEM string) (string, error) {
	block := stringvalidation.DecodeSignedPEM(certificatePEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return "", errors.New("the signed certificate is not in PEM format")
	}
	sum := sha256.Sum256(block.Bytes)
	return hex.EncodeToString(sum[:]), nil
}

// findAgentPoolMTLSCertificate returns the certificate of the agent pool with the fingerprint,
// or nil when the pool has none.
func (r *agentPoolMTLSCertificateResource) findAgentPoolMTLSCertificate(
	ctx context.Context, agentPoolID, fingerprint string,
) (*schemas.AgentPoolMTLSCertificate, error) {
	certs, err := r.ClientV2.AgentPoolMTLSCertificate.ListMtlsCertificates(
		ctx, agentPoolID, &agent_pool_mtls_certificate.ListMtlsCertificatesOptions{Query: fingerprint},
	)
	if err != nil {
		return nil, err
	}
	for _, cert := range certs {
		if cert.Attributes.Fingerprint == fingerprint {
			return cert, nil
		}
	}
	return nil, nil
}

func (r *agentPoolMTLSCertificateResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent_pool_mtls_certificate"
}

func (r *agentPoolMTLSCertificateResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Signs a certificate signing request (CSR) for an agent pool and manages the issued mTLS client " +
			"certificate. Agents of a pool with mTLS enforcement (`scalr_agent_pool_mtls_enforcement`) " +
			"present this certificate when they connect to Scalr. See [Mutual TLS " +
			"authentication](https://docs.scalr.io/docs/mtls).\n\n" +
			"Requires the Enterprise plan and the `agent-pools:update` permission on the agent pool.\n\n" +
			"Lifecycle:\n\n" +
			"- Creating the resource signs the CSR. The new certificate is added to the active certificates " +
			"of the pool, unless `replace_fingerprints` is `true`.\n" +
			"- Changing `agent_pool_id`, `csr_pem` or the expiry time replaces the certificate. " +
			"By default, Terraform revokes the old certificate first. Set `create_before_destroy = true` " +
			"in the `lifecycle` block so the old certificate stays active if signing fails.\n" +
			"- Destroying the resource revokes the certificate.\n" +
			"- Terraform does not renew certificates before expiry. With the default lifetime, Terraform " +
			"requests a new certificate on the first apply after expiry. Agents cannot use the expired " +
			"certificate in the meantime. If you set `not_valid_after`, update it to a future time before applying.\n" +
			"- A certificate revoked outside Terraform stays in the state, and each plan shows a warning. " +
			"Terraform does not sign the same key again. To replace the certificate, set `csr_pem` to a CSR " +
			"of a new key.\n\n" +
			"To rotate a certificate while agents keep working, add a second " +
			"`scalr_agent_pool_mtls_certificate` resource for the pool, move the agents to its certificate, " +
			"and then remove the old resource.\n\n" +
			"Scalr receives only the CSR. A `tls_private_key` resource stores the private key in the " +
			"Terraform state in plain text. To keep the key out of the state, generate the key and the CSR " +
			"on the agent host and set `csr_pem` to the CSR only.\n\n" +
			"Scalr ignores the CSR subject and sets the agent pool ID and the account ID in the certificate.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The ID of the certificate.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"agent_pool_id": schema.StringAttribute{
				MarkdownDescription: "The ID of the agent pool, in the format `apool-<RANDOM STRING>`. Changing it replaces the certificate.",
				Required:            true,
				Validators: []validator.String{
					stringvalidation.StringIsNotWhiteSpace(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"csr_pem": schema.StringAttribute{
				MarkdownDescription: "The certificate signing request in PEM format, such as `tls_cert_request.<name>.cert_request_pem`." +
					" Changing it replaces the certificate.",
				Required: true,
				Validators: []validator.String{
					stringvalidation.StringIsValidCSR(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"not_valid_after": schema.StringAttribute{
				MarkdownDescription: "A future expiry time in RFC 3339 format, such as `2027-12-01T00:00:00Z`." +
					" If omitted, Scalr uses the configured certificate lifetime. Changing the expiry time replaces" +
					" the certificate. The provider compares whole UTC seconds. Equivalent offsets and changes" +
					" within the same second keep the existing certificate." +
					" See [Rotation and revocation](https://docs.scalr.io/docs/mtls#rotation-and-revocation)" +
					" for lifetime limits.",
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					stringvalidation.StringIsRFC3339(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplaceIf(
						func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
							resp.RequiresReplace = !sameCertificateExpiry(req.StateValue, req.PlanValue)
						},
						"Changing the expiry time replaces the certificate.",
						"Changing the expiry time replaces the certificate.",
					),
				},
			},
			"replace_fingerprints": schema.BoolAttribute{
				MarkdownDescription: "When `true`, every signing revokes all other active certificates in the pool," +
					" including those issued outside Terraform. This also happens on replacement and re-signing" +
					" after expiry, even for certificates added since the previous apply. For a one-time revocation," +
					" set this back to `false` after the apply and apply again. Changing only this flag updates" +
					" Terraform state in place without signing or revoking any certificates. Defaults to `false`.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
			},
			"certificate_pem": schema.StringAttribute{
				MarkdownDescription: "The PEM client certificate signed by Scalr.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"fingerprint": schema.StringAttribute{
				MarkdownDescription: "The SHA-256 fingerprint of the certificate, in lowercase hex.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"serial_number": schema.StringAttribute{
				MarkdownDescription: "The serial number of the certificate, in lowercase hex.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func certificateExpiry(value string) (time.Time, error) {
	expiry, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, err
	}
	expiry = expiry.UTC().Truncate(time.Second)
	if !expiry.After(time.Now()) {
		return time.Time{}, errors.New("not_valid_after must be in the future")
	}
	return expiry, nil
}

func (r *agentPoolMTLSCertificateResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// Check replacements before Terraform revokes the old certificate. During
	// destroy, refresh can already have removed an expired certificate from state.
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() {
		return
	}
	var config, plan, state agentPoolMTLSCertificateResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || config.NotValidAfter.IsNull() || config.NotValidAfter.IsUnknown() {
		return
	}
	if plan.AgentPoolID.Equal(state.AgentPoolID) && plan.CSRPEM.Equal(state.CSRPEM) &&
		sameCertificateExpiry(plan.NotValidAfter, state.NotValidAfter) {
		return
	}
	if _, err := certificateExpiry(config.NotValidAfter.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("not_valid_after"), "Invalid certificate expiry", err.Error())
	}
}

func (r *agentPoolMTLSCertificateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan agentPoolMTLSCertificateResourceModel

	// Read plan data
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	opts := schemas.CertificateSigningRequest{
		Csr:                 plan.CSRPEM.ValueString(),
		ReplaceFingerprints: plan.ReplaceFingerprints.ValueBool(),
	}
	if !plan.NotValidAfter.IsNull() && !plan.NotValidAfter.IsUnknown() {
		notValidAfter, err := certificateExpiry(plan.NotValidAfter.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("not_valid_after"), "Invalid certificate expiry", err.Error())
			return
		}
		opts.NotValidAfter = notValidAfter
	}

	agentPoolID := plan.AgentPoolID.ValueString()
	body, err := r.ClientV2.AgentPoolMTLSCertificate.SignCsr(ctx, agentPoolID, &opts)
	if err != nil {
		resp.Diagnostics.AddError("Error signing agent pool CSR", err.Error())
		return
	}

	var signed struct {
		Certificate string `json:"certificate"`
	}
	if err := json.Unmarshal([]byte(body), &signed); err != nil {
		resp.Diagnostics.AddError("Error signing agent pool CSR", fmt.Sprintf("Cannot parse the response: %s", err))
		return
	}

	fingerprint, err := certificateFingerprint(signed.Certificate)
	if err != nil {
		resp.Diagnostics.AddError("Error signing agent pool CSR", err.Error())
		return
	}

	plan.CertificatePEM = types.StringValue(signed.Certificate)

	// The signing response has no certificate ID. When the lookup fails, the state keeps the
	// fingerprint and the resource is tainted, so the next apply revokes the certificate.
	cert, err := r.findAgentPoolMTLSCertificate(ctx, agentPoolID, fingerprint)
	if err == nil && cert == nil {
		err = fmt.Errorf("the agent pool %s has no certificate with the fingerprint %s", agentPoolID, fingerprint)
	}
	if err != nil {
		resp.Diagnostics.AddError("Error retrieving agent pool certificate", err.Error())
		plan.Id = types.StringNull()
		plan.Fingerprint = types.StringValue(fingerprint)
		plan.SerialNumber = types.StringNull()
		if plan.NotValidAfter.IsUnknown() {
			plan.NotValidAfter = types.StringNull()
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, agentPoolMTLSCertificateResourceModelFromAPI(cert, &plan))...)
}

func (r *agentPoolMTLSCertificateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	// Get current state
	var state agentPoolMTLSCertificateResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Get refreshed resource state from API
	cert, err := r.findAgentPoolMTLSCertificate(ctx, state.AgentPoolID.ValueString(), state.Fingerprint.ValueString())
	if err != nil {
		if errors.Is(err, client.ErrNotFound) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error retrieving agent pool certificate", err.Error())
		return
	}
	// An expired certificate is signed again. A revoked one is kept: it may have been revoked
	// because the key leaked, so only a new CSR replaces it.
	if cert == nil || cert.Attributes.Status == schemas.AgentPoolMTLSCertificateStatusExpired {
		resp.State.RemoveResource(ctx)
		return
	}
	if cert.Attributes.Status == schemas.AgentPoolMTLSCertificateStatusRevoked {
		resp.Diagnostics.AddWarning(
			"Agent pool certificate is revoked",
			fmt.Sprintf(
				"The certificate %s of the agent pool %s is revoked, and agents cannot use it."+
					" Change csr_pem to a CSR of a new key to sign a new certificate.",
				cert.ID, state.AgentPoolID.ValueString(),
			),
		)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, agentPoolMTLSCertificateResourceModelFromAPI(cert, &state))...)
}

// Update records changes to the flag or timestamp format without signing a certificate.
func (r *agentPoolMTLSCertificateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan agentPoolMTLSCertificateResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *agentPoolMTLSCertificateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	// Get current state
	var state agentPoolMTLSCertificateResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	agentPoolID := state.AgentPoolID.ValueString()
	cert, err := r.findAgentPoolMTLSCertificate(ctx, agentPoolID, state.Fingerprint.ValueString())
	if err != nil {
		if errors.Is(err, client.ErrNotFound) {
			return
		}
		resp.Diagnostics.AddError("Error retrieving agent pool certificate", err.Error())
		return
	}
	// A certificate that a newer one replaced, or that expired, is already inactive.
	if cert == nil || cert.Attributes.Status != schemas.AgentPoolMTLSCertificateStatusActive {
		return
	}

	// Conflict: the certificate was revoked after the lookup.
	err = r.ClientV2.AgentPoolMTLSCertificate.RevokeMtlsCertificate(ctx, agentPoolID, cert.ID)
	if err != nil && !errors.Is(err, client.ErrNotFound) && !errors.Is(err, client.ErrConflict) {
		resp.Diagnostics.AddError("Error revoking agent pool certificate", err.Error())
		return
	}
}
