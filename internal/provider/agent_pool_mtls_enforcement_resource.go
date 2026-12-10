package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/scalr/go-scalr/v2/scalr/client"

	"github.com/scalr/terraform-provider-scalr/internal/framework"
	"github.com/scalr/terraform-provider-scalr/internal/framework/validation/stringvalidation"
)

// Compile-time interface checks
var (
	_ resource.Resource                = &agentPoolMTLSEnforcementResource{}
	_ resource.ResourceWithConfigure   = &agentPoolMTLSEnforcementResource{}
	_ resource.ResourceWithImportState = &agentPoolMTLSEnforcementResource{}
)

func newAgentPoolMTLSEnforcementResource() resource.Resource {
	return &agentPoolMTLSEnforcementResource{}
}

// agentPoolMTLSEnforcementResource turns on mTLS enforcement of an agent pool.
type agentPoolMTLSEnforcementResource struct {
	framework.ResourceWithScalrClient
}

// agentPoolMTLSEnforcementResourceModel describes the resource data model.
type agentPoolMTLSEnforcementResourceModel struct {
	Id          types.String `tfsdk:"id"`
	AgentPoolID types.String `tfsdk:"agent_pool_id"`
}

func (r *agentPoolMTLSEnforcementResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent_pool_mtls_enforcement"
}

func (r *agentPoolMTLSEnforcementResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Turns on mTLS enforcement for an agent pool. With enforcement on, agents of the pool must " +
			"present an mTLS client certificate signed by Scalr, see `scalr_agent_pool_mtls_certificate`. " +
			"See [Mutual TLS authentication](https://docs.scalr.io/docs/mtls).\n\n" +
			"Requires the Enterprise plan and the `agent-pools:update` permission on the agent pool.\n\n" +
			"Lifecycle:\n\n" +
			"- Creating the resource turns enforcement on. Scalr refuses this while an agent of the pool is " +
			"online without a certificate. Kubernetes worker agents are not counted.\n" +
			"- Creating the resource fails when the pool already has enforcement. Import the pool instead.\n" +
			"- Destroying the resource turns enforcement off, so manage each pool with one resource.\n" +
			"- When enforcement is turned off outside Terraform, the next apply turns it on again.\n\n" +
			"Agent pool tokens: a token created while enforcement is on points the agent to the mTLS host " +
			"of the account. A token created before keeps the regular host. Set `agent_pool_id` of " +
			"`scalr_agent_pool_token` from this resource, so that Terraform creates the token after " +
			"enforcement is on. To replace an existing token when enforcement is turned on, add `lifecycle " +
			"{ replace_triggered_by = [scalr_agent_pool_mtls_enforcement.<name>] }` to the token, then give " +
			"the new token to the agents.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The ID of the agent pool.",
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
		},
	}
}

func (r *agentPoolMTLSEnforcementResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan agentPoolMTLSEnforcementResourceModel

	// Read plan data
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// A pool that already has enforcement may be managed elsewhere, and destroying this resource
	// would turn enforcement off for it.
	err := r.ClientV2.AgentPoolMTLSCertificate.EnableMtlsEnforcement(ctx, plan.AgentPoolID.ValueString())
	if errors.Is(err, client.ErrConflict) {
		resp.Diagnostics.AddError(
			"Error enabling mTLS enforcement",
			fmt.Sprintf(
				"The agent pool %s already has mTLS enforcement. Import it with"+
					" `terraform import scalr_agent_pool_mtls_enforcement.<name> %[1]s`, and manage it"+
					" with one resource only.",
				plan.AgentPoolID.ValueString(),
			),
		)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error enabling mTLS enforcement", err.Error())
		return
	}

	plan.Id = plan.AgentPoolID
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *agentPoolMTLSEnforcementResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	// Get current state
	var state agentPoolMTLSEnforcementResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	pool, err := r.ClientV2.AgentPool.GetAgentPool(ctx, state.Id.ValueString(), nil)
	if err != nil {
		if errors.Is(err, client.ErrNotFound) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error retrieving agent pool", err.Error())
		return
	}
	// Enforcement turned off outside Terraform is turned on again.
	if !pool.Attributes.MtlsEnforcement {
		resp.State.RemoveResource(ctx)
		return
	}

	state.AgentPoolID = types.StringValue(pool.ID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update is never called: the only attribute requires a replacement.
func (r *agentPoolMTLSEnforcementResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan agentPoolMTLSEnforcementResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *agentPoolMTLSEnforcementResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	// Get current state
	var state agentPoolMTLSEnforcementResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.ClientV2.AgentPoolMTLSCertificate.DisableMtlsEnforcement(ctx, state.Id.ValueString())
	if err != nil && !errors.Is(err, client.ErrNotFound) && !errors.Is(err, client.ErrConflict) {
		resp.Diagnostics.AddError("Error disabling mTLS enforcement", err.Error())
		return
	}
}

func (r *agentPoolMTLSEnforcementResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("agent_pool_id"), req.ID)...)
}
