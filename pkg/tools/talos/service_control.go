// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosServiceControlInput struct {
	Service string `json:"service" jsonschema:"service ID, e.g. kubelet"`
	Action  string `json:"action"`
	talosTarget
}

func talosServiceControl(b backends) tools.Tool[talosServiceControlInput] {
	return tools.Tool[talosServiceControlInput]{
		Def: &mcp.Tool{
			Name:        "talos_service_control",
			Description: "Start, stop or restart a Talos service on each node, equivalent to `talosctl service <id> <action>`.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    false,
				DestructiveHint: new(true),
				IdempotentHint:  false,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosServiceControlInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				props["action"].Enum = []any{"start", "stop", "restart"}
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosServiceControlInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				switch in.Action {
				case "start":
					return jsonLine(c.ServiceStart(ctx, in.Service))
				case "stop":
					return jsonLine(c.ServiceStop(ctx, in.Service))
				case "restart":
					return jsonLine(c.ServiceRestart(ctx, in.Service))
				default:
					return "", fmt.Errorf("unknown action %q", in.Action)
				}
			})
		},
	}
}
