// Copyright 2023 Ubie, inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/services"
)

// Ensure provider defined types fully satisfy framework interfaces.
var (
	_ datasource.DataSource              = &projectBigqueryConnectionDataSource{}
	_ datasource.DataSourceWithConfigure = &projectBigqueryConnectionDataSource{}
)

func NewProjectBigqueryConnectionDataSource() datasource.DataSource {
	return &projectBigqueryConnectionDataSource{}
}

// projectBigqueryConnectionDataSource reads the managed, non-sensitive settings of a BigQuery connection.
type projectBigqueryConnectionDataSource struct {
	client *api.Client
}

// projectBigqueryConnectionDataSourceModel describes the data source data model.
type projectBigqueryConnectionDataSourceModel struct {
	ID                     types.String `tfsdk:"id"`
	ProjectUUID            types.String `tfsdk:"project_uuid"`
	GCPProject             types.String `tfsdk:"gcp_project"`
	Dataset                types.String `tfsdk:"dataset"`
	Location               types.String `tfsdk:"location"`
	RequireUserCredentials types.Bool   `tfsdk:"require_user_credentials"`
	AllowUserCredentials   types.Bool   `tfsdk:"allow_user_credentials"`
	TimeoutSeconds         types.Int64  `tfsdk:"timeout_seconds"`
	Priority               types.String `tfsdk:"priority"`
	MaximumBytesBilled     types.Int64  `tfsdk:"maximum_bytes_billed"`
}

// Metadata defines the metadata for the data source.
func (d *projectBigqueryConnectionDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_bigquery_connection"
}

// Schema defines the schema for the data source.
func (d *projectBigqueryConnectionDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	markdownDescription, err := readMarkdownDescription(ctx, "internal/provider/docs/data_sources/data_source_lightdash_project_bigquery_connection.md")
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read markdown description",
			fmt.Sprintf("Unable to read schema markdown description file: %s", err.Error()),
		)
		return
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: markdownDescription,
		Description:         "Lightdash project BigQuery connection data source",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The project UUID.",
				Computed:            true,
			},
			"project_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the Lightdash project that owns the connection.",
				Required:            true,
			},
			"gcp_project": schema.StringAttribute{
				MarkdownDescription: "The Google Cloud project ID that BigQuery queries run in.",
				Computed:            true,
			},
			"dataset": schema.StringAttribute{
				MarkdownDescription: "The BigQuery dataset that Lightdash uses.",
				Computed:            true,
			},
			"location": schema.StringAttribute{
				MarkdownDescription: "The BigQuery location.",
				Computed:            true,
			},
			"require_user_credentials": schema.BoolAttribute{
				MarkdownDescription: "Whether every user must supply their own credentials.",
				Computed:            true,
			},
			"allow_user_credentials": schema.BoolAttribute{
				MarkdownDescription: "Whether users may supply their own credentials.",
				Computed:            true,
			},
			"timeout_seconds": schema.Int64Attribute{
				MarkdownDescription: "The query timeout in seconds.",
				Computed:            true,
			},
			"priority": schema.StringAttribute{
				MarkdownDescription: "The BigQuery query priority: `interactive` or `batch`.",
				Computed:            true,
			},
			"maximum_bytes_billed": schema.Int64Attribute{
				MarkdownDescription: "The maximum number of bytes a query may bill. Null when Lightdash has no limit.",
				Computed:            true,
			},
		},
	}
}

// Configure configures the data source.
func (d *projectBigqueryConnectionDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*api.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *api.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	d.client = client
}

// Read reads the data source. It never returns key material, because Lightdash does not send it.
func (d *projectBigqueryConnectionDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state projectBigqueryConnectionDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectUUID := state.ProjectUUID.ValueString()
	connection, err := services.NewProjectBigqueryConnectionService(d.client).Get(projectUUID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read BigQuery connection",
			fmt.Sprintf("Could not read the warehouse connection of project %s: %s", projectUUID, err.Error()),
		)
		return
	}
	if connection == nil {
		resp.Diagnostics.AddError(
			"BigQuery connection not found",
			fmt.Sprintf("Project %s has no warehouse connection. Create lightdash_project_bigquery_connection for it, or import it.", projectUUID),
		)
		return
	}

	state.ID = state.ProjectUUID
	state.GCPProject = types.StringValue(connection.Project)
	state.Dataset = types.StringValue(connection.Dataset)
	state.Location = types.StringPointerValue(connection.Location)
	state.RequireUserCredentials = types.BoolValue(connection.RequireUserCredentials)
	state.AllowUserCredentials = types.BoolValue(connection.AllowUserCredentials)
	state.TimeoutSeconds = types.Int64PointerValue(connection.TimeoutSeconds)
	state.Priority = types.StringPointerValue(connection.Priority)
	state.MaximumBytesBilled = types.Int64PointerValue(connection.MaximumBytesBilled)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
