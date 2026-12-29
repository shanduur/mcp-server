// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosDmesgInput struct {
	talosTarget
	TailLines int `json:"tail_lines,omitempty" jsonschema:"number of lines from the end"`
}

func talosDmesg(b backends) tools.Tool[talosDmesgInput] {
	return tools.Tool[talosDmesgInput]{
		Def: &mcp.Tool{
			Name:        "talos_dmesg",
			Description: "Get kernel log from each node, equivalent to `talosctl dmesg`.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosDmesgInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				tailLines(props)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosDmesgInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				stream, err := c.Dmesg(ctx, false, false)
				if err != nil {
					return "", err
				}

				out, err := readStream(stream.Recv)
				if err != nil {
					return "", err
				}

				lines := strings.SplitAfter(out, "\n")

				return strings.Join(lines[max(0, len(lines)-in.TailLines):], ""), nil
			})
		},
	}
}
