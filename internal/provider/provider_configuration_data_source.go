package provider

import (
	"context"
	"fmt"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/scalr/go-scalr/v2/scalr/ops/provider_configuration"
	"github.com/scalr/go-scalr/v2/scalr/schemas"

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
	Id                   types.String `tfsdk:"id"`
	Name                 types.String `tfsdk:"name"`
	ProviderName         types.String `tfsdk:"provider_name"`
	Environments         types.List   `tfsdk:"environments"`
	Owners               types.List   `tfsdk:"owners"`
	AccountID            types.String `tfsdk:"account_id"`
	ApplyOnly            types.Bool   `tfsdk:"apply_only"`
	ExportShellVariables types.Bool   `tfsdk:"export_shell_variables"`
	Aws                  types.List   `tfsdk:"aws"`
	Azurerm              types.List   `tfsdk:"azurerm"`
	Google               types.List   `tfsdk:"google"`
}

type providerConfigurationAwsDataSourceModel struct {
	AccountType       types.String `tfsdk:"account_type"`
	CredentialsType   types.String `tfsdk:"credentials_type"`
	CredentialsSource types.String `tfsdk:"credentials_source"`
	TrustedEntityType types.String `tfsdk:"trusted_entity_type"`
	RoleArn           types.String `tfsdk:"role_arn"`
	ExternalId        types.String `tfsdk:"external_id"`
	Audience          types.String `tfsdk:"audience"`
	DefaultTags       types.List   `tfsdk:"default_tags"`
}

type providerConfigurationAwsDefaultTagsDataSourceModel struct {
	Tags             types.Map    `tfsdk:"tags"`
	Strategy         types.String `tfsdk:"strategy"`
	FailOnMergeError types.Bool   `tfsdk:"fail_on_merge_error"`
}

type providerConfigurationAzurermDataSourceModel struct {
	AuthType       types.String `tfsdk:"auth_type"`
	ClientId       types.String `tfsdk:"client_id"`
	TenantId       types.String `tfsdk:"tenant_id"`
	SubscriptionId types.String `tfsdk:"subscription_id"`
	Audience       types.String `tfsdk:"audience"`
}

type providerConfigurationGoogleDataSourceModel struct {
	AuthType             types.String `tfsdk:"auth_type"`
	Project              types.String `tfsdk:"project"`
	UseDefaultProject    types.Bool   `tfsdk:"use_default_project"`
	ServiceAccountEmail  types.String `tfsdk:"service_account_email"`
	WorkloadProviderName types.String `tfsdk:"workload_provider_name"`
	DefaultLabels        types.List   `tfsdk:"default_labels"`
}

type providerConfigurationGoogleDefaultLabelsDataSourceModel struct {
	Labels           types.Map    `tfsdk:"labels"`
	Strategy         types.String `tfsdk:"strategy"`
	FailOnMergeError types.Bool   `tfsdk:"fail_on_merge_error"`
}

var (
	providerConfigurationAwsDefaultTagsAttrTypes = map[string]attr.Type{
		"tags":                types.MapType{ElemType: types.StringType},
		"strategy":            types.StringType,
		"fail_on_merge_error": types.BoolType,
	}
	providerConfigurationAwsAttrTypes = map[string]attr.Type{
		"account_type":        types.StringType,
		"credentials_type":    types.StringType,
		"credentials_source":  types.StringType,
		"trusted_entity_type": types.StringType,
		"role_arn":            types.StringType,
		"external_id":         types.StringType,
		"audience":            types.StringType,
		"default_tags": types.ListType{
			ElemType: types.ObjectType{AttrTypes: providerConfigurationAwsDefaultTagsAttrTypes},
		},
	}
	providerConfigurationAzurermAttrTypes = map[string]attr.Type{
		"auth_type":       types.StringType,
		"client_id":       types.StringType,
		"tenant_id":       types.StringType,
		"subscription_id": types.StringType,
		"audience":        types.StringType,
	}
	providerConfigurationGoogleDefaultLabelsAttrTypes = map[string]attr.Type{
		"labels":              types.MapType{ElemType: types.StringType},
		"strategy":            types.StringType,
		"fail_on_merge_error": types.BoolType,
	}
	providerConfigurationGoogleAttrTypes = map[string]attr.Type{
		"auth_type":              types.StringType,
		"project":                types.StringType,
		"use_default_project":    types.BoolType,
		"service_account_email":  types.StringType,
		"workload_provider_name": types.StringType,
		"default_labels": types.ListType{
			ElemType: types.ObjectType{AttrTypes: providerConfigurationGoogleDefaultLabelsAttrTypes},
		},
	}
)

func (r *providerConfigurationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_provider_configuration"
}

func (r *providerConfigurationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Retrieves information about a single provider configuration." +
			" Secrets (AWS access and secret keys, Azure client secret, Google credentials, Scalr token) are never returned.",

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
			"export_shell_variables": schema.BoolAttribute{
				MarkdownDescription: "Whether the provider variables are exported into the run environment.",
				Computed:            true,
			},
			"aws": schema.ListAttribute{
				MarkdownDescription: "Settings of the aws provider configuration, with the same attribute names as the `aws` block of the `scalr_provider_configuration` resource." +
					" Has one element for a built-in `aws` configuration and is empty otherwise. `access_key` and `secret_key` are not returned." +
					" `default_tags` has one element when tags or a strategy are set; its `fail_on_merge_error` tells whether the run fails" +
					" when the `default_tags` of the aws provider in the configuration cannot be merged with these tags.",
				ElementType: types.ObjectType{AttrTypes: providerConfigurationAwsAttrTypes},
				Computed:    true,
			},
			"azurerm": schema.ListAttribute{
				MarkdownDescription: "Settings of the azurerm provider configuration, with the same attribute names as the `azurerm` block of the `scalr_provider_configuration` resource." +
					" Has one element for a built-in `azurerm` configuration and is empty otherwise. `client_secret` is not returned.",
				ElementType: types.ObjectType{AttrTypes: providerConfigurationAzurermAttrTypes},
				Computed:    true,
			},
			"google": schema.ListAttribute{
				MarkdownDescription: "Settings of the google provider configuration, with the same attribute names as the `google` block of the `scalr_provider_configuration` resource." +
					" Has one element for a built-in `google` configuration and is empty otherwise. `credentials` is not returned." +
					" `default_labels` has one element when labels or a strategy are set; its `fail_on_merge_error` tells whether the run fails" +
					" when the `default_labels` of the google provider in the configuration cannot be merged with these labels.",
				ElementType: types.ObjectType{AttrTypes: providerConfigurationGoogleAttrTypes},
				Computed:    true,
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
	cfg.ExportShellVariables = types.BoolValue(pcfg.Attributes.ExportShellVariables)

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

	isCustom := pcfg.Attributes.IsCustom != nil && *pcfg.Attributes.IsCustom
	aws := make([]providerConfigurationAwsDataSourceModel, 0, 1)
	azurerm := make([]providerConfigurationAzurermDataSourceModel, 0, 1)
	google := make([]providerConfigurationGoogleDataSourceModel, 0, 1)
	if !isCustom {
		switch providerName {
		case "aws":
			m, d := providerConfigurationAwsFromAPI(ctx, &pcfg.Attributes)
			resp.Diagnostics.Append(d...)
			aws = append(aws, m)
		case "azurerm":
			azurerm = append(azurerm, providerConfigurationAzurermFromAPI(&pcfg.Attributes))
		case "google":
			m, d := providerConfigurationGoogleFromAPI(ctx, &pcfg.Attributes)
			resp.Diagnostics.Append(d...)
			google = append(google, m)
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}

	awsValue, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: providerConfigurationAwsAttrTypes}, aws)
	resp.Diagnostics.Append(d...)
	cfg.Aws = awsValue

	azurermValue, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: providerConfigurationAzurermAttrTypes}, azurerm)
	resp.Diagnostics.Append(d...)
	cfg.Azurerm = azurermValue

	googleValue, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: providerConfigurationGoogleAttrTypes}, google)
	resp.Diagnostics.Append(d...)
	cfg.Google = googleValue

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &cfg)...)
}

func providerConfigurationAwsFromAPI(
	ctx context.Context, attrs *schemas.ProviderConfigurationAttributes,
) (providerConfigurationAwsDataSourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics

	m := providerConfigurationAwsDataSourceModel{
		AccountType:       types.StringNull(),
		CredentialsType:   types.StringNull(),
		CredentialsSource: types.StringNull(),
		TrustedEntityType: types.StringNull(),
		RoleArn:           types.StringPointerValue(attrs.AwsRoleArn),
		ExternalId:        types.StringPointerValue(attrs.AwsExternalId),
		Audience:          types.StringPointerValue(attrs.AwsAudience),
	}
	if attrs.AwsAccountType != nil {
		m.AccountType = types.StringValue(string(*attrs.AwsAccountType))
	}
	if attrs.AwsCredentialsType != nil {
		m.CredentialsType = types.StringValue(string(*attrs.AwsCredentialsType))
	}
	if attrs.AwsCredentialsSource != nil {
		m.CredentialsSource = types.StringValue(string(*attrs.AwsCredentialsSource))
	}
	if attrs.AwsTrustedEntityType != nil {
		m.TrustedEntityType = types.StringValue(string(*attrs.AwsTrustedEntityType))
	}

	strategy := types.StringNull()
	if attrs.AwsDefaultTagsStrategy != nil && *attrs.AwsDefaultTagsStrategy != "" {
		strategy = types.StringValue(string(*attrs.AwsDefaultTagsStrategy))
	}

	defaultTags := make([]providerConfigurationAwsDefaultTagsDataSourceModel, 0, 1)
	if (attrs.AwsDefaultTags != nil && len(*attrs.AwsDefaultTags) > 0) || !strategy.IsNull() {
		tags := types.MapNull(types.StringType)
		if attrs.AwsDefaultTags != nil {
			tagValues := make(map[string]string, len(*attrs.AwsDefaultTags))
			for k, v := range *attrs.AwsDefaultTags {
				tagValues[k] = fmt.Sprint(v)
			}
			var d diag.Diagnostics
			tags, d = types.MapValueFrom(ctx, types.StringType, tagValues)
			diags.Append(d...)
		}
		defaultTags = append(defaultTags, providerConfigurationAwsDefaultTagsDataSourceModel{
			Tags:             tags,
			Strategy:         strategy,
			FailOnMergeError: types.BoolPointerValue(attrs.AwsDefaultTagsFailOnMergeError),
		})
	}

	defaultTagsValue, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: providerConfigurationAwsDefaultTagsAttrTypes}, defaultTags)
	diags.Append(d...)
	m.DefaultTags = defaultTagsValue

	return m, diags
}

func providerConfigurationAzurermFromAPI(attrs *schemas.ProviderConfigurationAttributes) providerConfigurationAzurermDataSourceModel {
	m := providerConfigurationAzurermDataSourceModel{
		AuthType:       types.StringNull(),
		ClientId:       types.StringPointerValue(attrs.AzurermClientId),
		TenantId:       types.StringPointerValue(attrs.AzurermTenantId),
		SubscriptionId: types.StringPointerValue(attrs.AzurermSubscriptionId),
		Audience:       types.StringPointerValue(attrs.AzurermAudience),
	}
	if attrs.AzurermAuthType != nil {
		m.AuthType = types.StringValue(string(*attrs.AzurermAuthType))
	}

	return m
}

func providerConfigurationGoogleFromAPI(
	ctx context.Context, attrs *schemas.ProviderConfigurationAttributes,
) (providerConfigurationGoogleDataSourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics

	m := providerConfigurationGoogleDataSourceModel{
		AuthType:             types.StringNull(),
		Project:              types.StringPointerValue(attrs.GoogleProject),
		UseDefaultProject:    types.BoolPointerValue(attrs.GoogleUseDefaultProject),
		ServiceAccountEmail:  types.StringPointerValue(attrs.GoogleServiceAccountEmail),
		WorkloadProviderName: types.StringPointerValue(attrs.GoogleWorkloadProviderName),
	}
	if attrs.GoogleAuthType != nil {
		m.AuthType = types.StringValue(string(*attrs.GoogleAuthType))
	}

	strategy := types.StringNull()
	if attrs.GoogleDefaultLabelStrategy != nil && *attrs.GoogleDefaultLabelStrategy != "" {
		strategy = types.StringValue(string(*attrs.GoogleDefaultLabelStrategy))
	}

	defaultLabels := make([]providerConfigurationGoogleDefaultLabelsDataSourceModel, 0, 1)
	if (attrs.GoogleDefaultLabels != nil && len(*attrs.GoogleDefaultLabels) > 0) || !strategy.IsNull() {
		labels := types.MapNull(types.StringType)
		if attrs.GoogleDefaultLabels != nil {
			labelValues := make(map[string]string, len(*attrs.GoogleDefaultLabels))
			for k, v := range *attrs.GoogleDefaultLabels {
				labelValues[k] = fmt.Sprint(v)
			}
			var d diag.Diagnostics
			labels, d = types.MapValueFrom(ctx, types.StringType, labelValues)
			diags.Append(d...)
		}
		defaultLabels = append(defaultLabels, providerConfigurationGoogleDefaultLabelsDataSourceModel{
			Labels:           labels,
			Strategy:         strategy,
			FailOnMergeError: types.BoolPointerValue(attrs.GoogleDefaultLabelsFailOnMergeError),
		})
	}

	defaultLabelsValue, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: providerConfigurationGoogleDefaultLabelsAttrTypes}, defaultLabels)
	diags.Append(d...)
	m.DefaultLabels = defaultLabelsValue

	return m, diags
}
