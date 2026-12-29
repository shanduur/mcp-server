// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosStatsInput struct {
	Namespace string `json:"namespace,omitempty" jsonschema:"containerd namespace: system (Talos services), cri (Kubernetes pods) or taloscontainers"`
	talosTarget
}

func talosStats(b backends) tools.Tool[talosStatsInput] {
	return tools.Tool[talosStatsInput]{
		Def: &mcp.Tool{
			Name: "talos_stats",
			Description: "Get memory and cumulative CPU usage of containers on each node, highest memory first, " +
				"equivalent to `talosctl stats`.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosStatsInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				containerNamespaces(props)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosStatsInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				namespace, driver := containerNamespace(in.Namespace)

				resp, err := c.Stats(ctx, namespace, driver)
				if err != nil {
					return "", err
				}

				var stats []*machine.Stat

				for _, msg := range resp.GetMessages() {
					stats = append(stats, msg.GetStats()...)
				}

				slices.SortFunc(stats, func(a, b *machine.Stat) int {
					return cmp.Compare(b.GetMemoryUsage(), a.GetMemoryUsage())
				})

				var sb strings.Builder

				sb.WriteString("MEMORY_BYTES CPU_NANOSECONDS ID\n")

				for _, s := range stats {
					fmt.Fprintf(&sb, "%d %d %s\n", s.GetMemoryUsage(), s.GetCpuUsage(), s.GetId())
				}

				return sb.String(), nil
			})
		},
	}
}
