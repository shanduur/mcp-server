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

type talosRollbackInput struct {
	directTarget
}

func talosRollback(b backends) tools.Tool[talosRollbackInput] {
	return tools.Tool[talosRollbackInput]{
		Def: &mcp.Tool{
			Name: "talos_rollback",
			Description: "Boot a node into the previously installed Talos version, equivalent to `talosctl rollback`. Reboots the node. " +
				"Direct Talos access only.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    false,
				DestructiveHint: new(true),
				IdempotentHint:  false,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosRollbackInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				singleNode(props)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosRollbackInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.target(), func(ctx context.Context, c *talosclient.Client) (string, error) {
				if err := c.Rollback(ctx); err != nil {
					return "", err
				}

				return "rolled back, rebooting\n", nil
			})
		},
	}
}
