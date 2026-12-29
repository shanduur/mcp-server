// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosRebootInput struct {
	Mode string `json:"mode,omitempty" jsonschema:"default (kexec when possible), powercycle (skip kexec) or force (skip graceful teardown)"`
	talosTarget
}

func talosReboot(b backends) tools.Tool[talosRebootInput] {
	return tools.Tool[talosRebootInput]{
		Def: &mcp.Tool{
			Name: "talos_reboot",
			Description: "Reboot a node, equivalent to `talosctl reboot --wait=false`. Returns before the reboot completes: " +
				"check the node with talos_services and talos_etcd before rebooting the next one.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    false,
				DestructiveHint: new(true),
				IdempotentHint:  false,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosRebootInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				singleNode(props)
				enum(props["mode"], "default", "powercycle", "force")
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosRebootInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				mode := machine.RebootRequest_Mode(machine.RebootRequest_Mode_value[strings.ToUpper(in.Mode)])

				return jsonLine(c.RebootWithResponse(ctx, talosclient.WithRebootMode(mode)))
			})
		},
	}
}
