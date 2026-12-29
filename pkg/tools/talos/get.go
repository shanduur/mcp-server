// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosGetInput struct {
	tools.ResourceQuery
	talosTarget
}

func talosGet(b backends) tools.Tool[talosGetInput] {
	return tools.Tool[talosGetInput]{
		Def: &mcp.Tool{
			Name:        "talos_get",
			Description: "Get or list Talos COSI resources as YAML on each node, equivalent to `talosctl get`. Use type 'rd' to discover available types.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosGetInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				props["type"].Description = "resource type or alias as accepted by talosctl get, e.g. members, service, machineconfig"
				props["selector"].Description = "label selector for list, e.g. key=value"
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosGetInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				return tools.GetResources(ctx, c.State(), in.ResourceQuery)
			})
		},
	}
}
