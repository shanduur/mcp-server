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

func talosEtcdDefrag(b backends) tools.Tool[talosTarget] {
	return tools.Tool[talosTarget]{
		Def: &mcp.Tool{
			Name: "talos_etcd_defrag",
			Description: "Defragment the etcd database of a control plane node, equivalent to `talosctl etcd defrag`. " +
				"Blocks reads and writes of the member while it runs: do one node at a time, the leader last.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    false,
				DestructiveHint: new(true),
				IdempotentHint:  false,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosTarget](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				singleNode(props)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosTarget) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in, func(ctx context.Context, c *talosclient.Client) (string, error) {
				if _, err := c.EtcdDefragment(ctx); err != nil {
					return "", err
				}

				return "defragmented\n", nil
			})
		},
	}
}
