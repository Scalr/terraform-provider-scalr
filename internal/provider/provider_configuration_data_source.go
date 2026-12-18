package provider

import (
	"context"
	"fmt"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/scalr/go-scalr/v2/scalr/ops/provider_configuration"

	"github.com/scalr/terraform-provider-scalr/internal/framework"
	"github.com/scalr/terraform-provider-scalr/internal/framework/validation/stringvalidation"
)

// Compile-time interface checks
var (
	_ datasource.DataSource                     = &providerConfigurationDataSource{}
	_ datasource.DataSourceWithConfigure        = &providerConfigurationDataSource{}
	_ datasource.DataSourceWithConfigValidators = &providerConfigurationDataSource{}
)

func newProviderConfigurationDataSource() datasource.DataSource {
	return &providerConfigurationDataSource{}
}

// providerConfigurationDataSource defines the data source implementation.
type providerConfigurationDataSource struct {
	framework.DataSourceWithScalrClient
}

// providerConfigurationDataSourceModel describes the data source data model.
type providerConfigurationDataSourceModel struct {
	Id           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	ProviderName types.String `tfsdk:"provider_name"`
	Environments types.List   `tfsdk:"environments"`
	Owners       types.List   `tfsdk:"owners"`
	AccountID    types.String `tfsdk:"account_id"`
	ApplyOnly    types.Bool   `tfsdk:"apply_only"`
}

func (r *providerConfigurationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_provider_configuration"
}

func (r *providerConfigurationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Retrieves information about a single provider configuration.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The provider configuration ID, in the format `pcfg-xxxxxxxxxxx`.",
				Optional:            true,
				Computed:            true,
				Validators: []validator.String{
					stringvalidation.StringIsNotWhiteSpace(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of a Scalr provider configuration.",
				Optional:            true,
				Computed:            true,
				Validators: []validator.String{
					stringvalidation.StringIsNotWhiteSpace(),
				},
			},
			"provider_name": schema.StringAttribute{
				MarkdownDescription: "The name of a Terraform provider.",
				Optional:            true,
			},
			"environments": schema.ListAttribute{
				MarkdownDescription: "The list of environment identifiers that the provider configuration is shared to, or `[\"*\"]` if shared with all environments.",
				Computed:            true,
				ElementType:         types.StringType,
			},
			"owners": schema.ListAttribute{
				MarkdownDescription: "The teams, the provider configuration belongs to.",
				Computed:            true,
				ElementType:         types.StringType,
			},
			"account_id": schema.StringAttribute{
				MarkdownDescription: "The identifier of the Scalr account, in the format `acc-<RANDOM STRING>`.",
				Optional:            true,
				Computed:            true,
			},
			"apply_only": schema.BoolAttribute{
				MarkdownDescription: "Whether the provider configuration is used only during the apply phase of the run.",
				Computed:            true,
			},
		},
	}
}

func (r *providerConfigurationDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{}
}

func (r *providerConfigurationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg providerConfigurationDataSourceModel

	// Read Terraform configuration data into the model
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	filter := map[string]string{}
	if v := cfg.Id.ValueString(); v != "" {
		filter["provider-configuration"] = v
	}
	if v := cfg.AccountID.ValueString(); v != "" {
		filter["account"] = v
	}
	if v := cfg.Name.ValueString(); v != "" {
		filter["name"] = v
	}
	if v := cfg.ProviderName.ValueString(); v != "" {
		filter["provider-name"] = v
	}
	opts := provider_configuration.ListProviderConfigurationsOptions{Filter: filter}

	providerConfigurations, err := r.ClientV2.ProviderConfiguration.ListProviderConfigurations(ctx, &opts)
	if err != nil {
		resp.Diagnostics.AddError("Error retrieving provider_configuration", err.Error())
		return
	}

	if len(providerConfigurations) > 1 {
		resp.Diagnostics.AddError(
			"Error retrieving provider_configuration",
			"Your query returned more than one result. Please try a more specific search criteria.",
		)
		return
	}

	if len(providerConfigurations) == 0 {
		resp.Diagnostics.AddError(
			"Error retrieving provider_configuration",
			fmt.Sprintf("Could not find provider_configuration with ID '%s', name '%s' and provider_name '%s'.", cfg.Id.ValueString(), cfg.Name.ValueString(), cfg.ProviderName.ValueString()),
		)
		return
	}

	pcfg := providerConfigurations[0]
	providerName, _ := pcfg.Attributes.ProviderName.(string)

	cfg.Id = types.StringValue(pcfg.ID)
	cfg.Name = types.StringValue(pcfg.Attributes.Name)
	cfg.ProviderName = types.StringValue(providerName)
	if pcfg.Relationships.Account != nil {
		cfg.AccountID = types.StringValue(pcfg.Relationships.Account.ID)
	}
	cfg.ApplyOnly = types.BoolValue(pcfg.Attributes.ApplyOnly)

	owners := make([]string, len(pcfg.Relationships.Owners))
	for i, owner := range pcfg.Relationships.Owners {
		owners[i] = owner.ID
	}
	sort.Strings(owners)
	ownersValue, d := types.ListValueFrom(ctx, types.StringType, owners)
	resp.Diagnostics.Append(d...)
	cfg.Owners = ownersValue

	var environments []string
	if pcfg.Attributes.IsShared {
		environments = []string{"*"}
	} else {
		environments = make([]string, len(pcfg.Relationships.Environments))
		for i, environment := range pcfg.Relationships.Environments {
			environments[i] = environment.ID
		}
		sort.Strings(environments)
	}
	environmentsValue, d := types.ListValueFrom(ctx, types.StringType, environments)
	resp.Diagnostics.Append(d...)
	cfg.Environments = environmentsValue

	resp.Diagnostics.Append(resp.State.Set(ctx, &cfg)...)
}
