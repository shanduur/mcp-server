// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosStatfsInput struct {
	Path string `json:"path" jsonschema:"mount point, or any path on the filesystem, e.g. /var"`
	talosTarget
}

func talosStatfs(b backends) tools.Tool[talosStatfsInput] {
	return tools.Tool[talosStatfsInput]{
		Def: &mcp.Tool{
			Name:        "talos_statfs",
			Description: "Get size, usage and inodes of the filesystem holding a path on each node, like `df`. Requires Talos 1.15 or later.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosStatfsInput](b.targetSchema),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosStatfsInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				return jsonLine(c.MachineStorageService().Statfs(ctx, &machine.StorageServiceStatfsRequest{Path: in.Path}))
			})
		},
	}
}
