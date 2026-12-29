// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosEtcdInput struct {
	Query string `json:"query,omitempty" jsonschema:"status (DB size, leader, raft indexes of the node's member), members or alarms"`
	talosTarget
}

func talosEtcd(b backends) tools.Tool[talosEtcdInput] {
	return tools.Tool[talosEtcdInput]{
		Def: &mcp.Tool{
			Name: "talos_etcd",
			Description: "Get etcd status, members or alarms from each control plane node, " +
				"equivalent to `talosctl etcd status`, `talosctl etcd members` and `talosctl etcd alarm list`.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosEtcdInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				enum(props["query"], "status", "members", "alarms")
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosEtcdInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				switch in.Query {
				case "members":
					return jsonLine(c.EtcdMemberList(ctx, &machine.EtcdMemberListRequest{}))
				case "alarms":
					return jsonLine(c.EtcdAlarmList(ctx))
				default:
					return jsonLine(c.EtcdStatus(ctx))
				}
			})
		},
	}
}
