// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

func talosServices(b backends) tools.Tool[talosTarget] {
	return tools.Tool[talosTarget]{
		Def: &mcp.Tool{
			Name:        "talos_services",
			Description: "List Talos services with their state, health and recent events on each node, equivalent to `talosctl services`.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosTarget](b.targetSchema),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosTarget) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in, func(ctx context.Context, c *talosclient.Client) (string, error) {
				return jsonLine(c.ServiceList(ctx))
			})
		},
	}
}
