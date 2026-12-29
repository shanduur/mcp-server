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

type talosProcessesInput struct {
	Sort string `json:"sort,omitempty" jsonschema:"sort by resident memory or by total CPU time, highest first"`
	talosTarget
	Limit int `json:"limit,omitempty" jsonschema:"number of processes to return"`
}

func talosProcesses(b backends) tools.Tool[talosProcessesInput] {
	return tools.Tool[talosProcessesInput]{
		Def: &mcp.Tool{
			Name:        "talos_processes",
			Description: "List the processes using most memory or CPU time on each node, equivalent to `talosctl processes`.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosProcessesInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				enum(props["sort"], "memory", "cpu")
				bounds(props["limit"], 50, 1, 1000)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosProcessesInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				resp, err := c.Processes(ctx)
				if err != nil {
					return "", err
				}

				var procs []*machine.ProcessInfo

				for _, msg := range resp.GetMessages() {
					procs = append(procs, msg.GetProcesses()...)
				}

				slices.SortFunc(procs, func(a, b *machine.ProcessInfo) int {
					if in.Sort == "cpu" {
						return cmp.Compare(b.GetCpuTime(), a.GetCpuTime())
					}

					return cmp.Compare(b.GetResidentMemory(), a.GetResidentMemory())
				})

				var sb strings.Builder

				sb.WriteString("PID PPID STATE THREADS CPU_SECONDS RSS_BYTES COMMAND\n")

				for _, p := range procs[:min(len(procs), in.Limit)] {
					// kernel threads have neither arguments nor an executable
					command := cmp.Or(p.GetArgs(), p.GetExecutable(), p.GetCommand())

					fmt.Fprintf(&sb, "%d %d %s %d %.2f %d %s\n",
						p.GetPid(), p.GetPpid(), p.GetState(), p.GetThreads(), p.GetCpuTime(), p.GetResidentMemory(), command)
				}

				return sb.String(), nil
			})
		},
	}
}
