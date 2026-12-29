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

type talosLogsInput struct {
	Service   string `json:"service" jsonschema:"service ID, e.g. kubelet, etcd, apid, machined; or a container ID in the cri and taloscontainers namespaces, see talos_containers"`
	Namespace string `json:"namespace,omitempty" jsonschema:"containerd namespace: system (Talos services), cri (Kubernetes pods) or taloscontainers"`
	talosTarget
	TailLines int `json:"tail_lines,omitempty" jsonschema:"number of lines from the end"`
}

func talosLogs(b backends) tools.Tool[talosLogsInput] {
	return tools.Tool[talosLogsInput]{
		Def: &mcp.Tool{
			Name:        "talos_logs",
			Description: "Get logs of a service or container from each node, equivalent to `talosctl logs`.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosLogsInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				tailLines(props)
				containerNamespaces(props)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosLogsInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				namespace, driver := containerNamespace(in.Namespace)

				stream, err := c.Logs(ctx, namespace, driver, in.Service, false, int32(in.TailLines))
				if err != nil {
					return "", err
				}

				return readStream(stream.Recv)
			})
		},
	}
}
