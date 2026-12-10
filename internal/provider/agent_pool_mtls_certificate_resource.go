package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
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
	_ resource.Resource              = &agentPoolMTLSCertificateResource{}
	_ resource.ResourceWithConfigure = &agentPoolMTLSCertificateResource{}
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
	Id             types.String `tfsdk:"id"`
	AgentPoolID    types.String `tfsdk:"agent_pool_id"`
	CSRPEM         types.String `tfsdk:"csr_pem"`
	NotValidAfter  types.String `tfsdk:"not_valid_after"`
	CertificatePEM types.String `tfsdk:"certificate_pem"`
	Fingerprint    types.String `tfsdk:"fingerprint"`
	SerialNumber   types.String `tfsdk:"serial_number"`
}

// agentPoolMTLSCertificateResourceModelFromAPI maps the certificate to the model. The API returns
// the CSR and the certificate PEM only when it signs the CSR, so they come from the prior values.
func agentPoolMTLSCertificateResourceModelFromAPI(
	cert *schemas.AgentPoolMTLSCertificate,
	agentPoolID, csrPEM, certificatePEM types.String,
) *agentPoolMTLSCertificateResourceModel {
	return &agentPoolMTLSCertificateResourceModel{
		Id:             types.StringValue(cert.ID),
		AgentPoolID:    agentPoolID,
		CSRPEM:         csrPEM,
		NotValidAfter:  types.StringValue(cert.Attributes.NotValidAfter.UTC().Format(time.RFC3339)),
		CertificatePEM: certificatePEM,
		Fingerprint:    types.StringValue(cert.Attributes.Fingerprint),
		SerialNumber:   types.StringValue(cert.Attributes.SerialNumber),
	}
}

// certificateFingerprint returns the SHA-256 fingerprint of a PEM certificate as lowercase hex,
// the form the API stores.
func certificateFingerprint(certificatePEM string) (string, error) {
	block, _ := pem.Decode([]byte(certificatePEM))
	if block == nil {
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
		MarkdownDescription: "Signs a certificate signing request (CSR) for an agent pool and manages the issued" +
			" mTLS client certificate. Agents of a pool with mTLS enforcement present the certificate" +
			" when they connect to Scalr. See [Mutual TLS authentication](https://docs.scalr.io/docs/mtls).\n\n" +
			"The new certificate replaces the active certificates of the pool: agents that use an older" +
			" certificate are rejected. Destroying the resource revokes the certificate." +
			" A revoked or expired certificate is created again on the next apply.\n\n" +
			"Create the private key and the CSR with the `tls` provider (`tls_private_key`, `tls_cert_request`)." +
			" Scalr ignores the CSR subject and sets the agent pool and account in the certificate.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The ID of the certificate.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"agent_pool_id": schema.StringAttribute{
				MarkdownDescription: "The ID of the agent pool, in the format `apool-<RANDOM STRING>`.",
				Required:            true,
				Validators: []validator.String{
					stringvalidation.StringIsNotWhiteSpace(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"csr_pem": schema.StringAttribute{
				MarkdownDescription: "The PEM certificate signing request, such as `tls_cert_request.<name>.cert_request_pem`.",
				Required:            true,
				Validators: []validator.String{
					stringvalidation.StringIsNotWhiteSpace(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"not_valid_after": schema.StringAttribute{
				MarkdownDescription: "The time the certificate expires, in RFC 3339 format, such as `2027-12-01T00:00:00Z`." +
					" Defaults to one year after signing. Scalr limits the lifetime.",
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					stringvalidation.StringIsRFC3339(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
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

func (r *agentPoolMTLSCertificateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan agentPoolMTLSCertificateResourceModel

	// Read plan data
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// A pool keeps one active certificate, so the new one replaces it.
	opts := schemas.CertificateSigningRequest{
		Csr:                 plan.CSRPEM.ValueString(),
		ReplaceFingerprints: true,
	}
	if !plan.NotValidAfter.IsNull() && !plan.NotValidAfter.IsUnknown() {
		// The validator checked the format.
		opts.NotValidAfter, _ = time.Parse(time.RFC3339, plan.NotValidAfter.ValueString())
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

	// The signing response has no certificate ID.
	cert, err := r.findAgentPoolMTLSCertificate(ctx, agentPoolID, fingerprint)
	if err != nil {
		resp.Diagnostics.AddError("Error retrieving agent pool certificate", err.Error())
		return
	}
	if cert == nil {
		resp.Diagnostics.AddError(
			"Error retrieving agent pool certificate",
			fmt.Sprintf("The agent pool %s has no certificate with the fingerprint %s.", agentPoolID, fingerprint),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, agentPoolMTLSCertificateResourceModelFromAPI(
		cert, plan.AgentPoolID, plan.CSRPEM, types.StringValue(signed.Certificate),
	))...)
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
	// A revoked or expired certificate no longer works, so it is created again.
	if cert == nil || cert.Attributes.Status != schemas.AgentPoolMTLSCertificateStatusActive {
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, agentPoolMTLSCertificateResourceModelFromAPI(
		cert, state.AgentPoolID, state.CSRPEM, state.CertificatePEM,
	))...)
}

// Update is never called: every configurable attribute requires a replacement.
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

	err = r.ClientV2.AgentPoolMTLSCertificate.RevokeMtlsCertificate(ctx, agentPoolID, cert.ID)
	if err != nil && !errors.Is(err, client.ErrNotFound) {
		resp.Diagnostics.AddError("Error revoking agent pool certificate", err.Error())
		return
	}
}
