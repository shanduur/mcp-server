// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosDuInput struct {
	Path string `json:"path" jsonschema:"absolute path of the file or directory, e.g. /var"`
	talosTarget
	Depth int  `json:"depth,omitempty" jsonschema:"how many directory levels below the path to report; 0 reports only the total"`
	All   bool `json:"all,omitempty" jsonschema:"report files too, not only directories"`
}

func talosDu(b backends) tools.Tool[talosDuInput] {
	return tools.Tool[talosDuInput]{
		Def: &mcp.Tool{
			Name:        "talos_du",
			Description: "Get disk usage in bytes of a path on each node, equivalent to `talosctl usage`.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosDuInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				bounds(props["depth"], 1, 0, 10)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosDuInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				stream, err := c.DiskUsage(ctx, &machine.DiskUsageRequest{
					Paths: []string{in.Path},
					All:   in.All,
					// the API counts the path itself as a level, and takes 0 as unlimited
					RecursionDepth: int32(in.Depth) + 1,
				})
				if err != nil {
					return "", err
				}

				return readEntries(stream.Recv, func(u *machine.DiskUsageInfo) string {
					if u.GetError() != "" {
						return fmt.Sprintf("%s: error: %s\n", u.GetName(), u.GetError())
					}

					return fmt.Sprintf("%d %s\n", u.GetSize(), u.GetName())
				})
			})
		},
	}
}
