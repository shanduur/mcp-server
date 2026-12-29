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

type talosContainersInput struct {
	Namespace string `json:"namespace,omitempty" jsonschema:"containerd namespace: system (Talos services), cri (Kubernetes pods) or taloscontainers"`
	talosTarget
}

func talosContainers(b backends) tools.Tool[talosContainersInput] {
	return tools.Tool[talosContainersInput]{
		Def: &mcp.Tool{
			Name: "talos_containers",
			Description: "List containers on each node, equivalent to `talosctl containers`. " +
				"Container IDs from the cri namespace can be passed to talos_logs.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosContainersInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				containerNamespaces(props)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosContainersInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				namespace, driver := containerNamespace(in.Namespace)

				return jsonLine(c.Containers(ctx, namespace, driver))
			})
		},
	}
}
