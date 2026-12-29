// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosNetstatInput struct {
	Filter string `json:"filter,omitempty" jsonschema:"which sockets to list"`
	talosTarget
	Pods bool `json:"pods,omitempty" jsonschema:"include sockets of Kubernetes pods, not only of the host network"`
}

func talosNetstat(b backends) tools.Tool[talosNetstatInput] {
	return tools.Tool[talosNetstatInput]{
		Def: &mcp.Tool{
			Name:        "talos_netstat",
			Description: "List TCP and UDP sockets with their processes on each node, equivalent to `talosctl netstat`.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosNetstatInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				enum(props["filter"], "all", "connected", "listening")
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosNetstatInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				resp, err := c.Netstat(ctx, &machine.NetstatRequest{
					Filter:  machine.NetstatRequest_Filter(machine.NetstatRequest_Filter_value[strings.ToUpper(in.Filter)]),
					Feature: &machine.NetstatRequest_Feature{Pid: true},
					L4Proto: &machine.NetstatRequest_L4Proto{Tcp: true, Tcp6: true, Udp: true, Udp6: true},
					Netns:   &machine.NetstatRequest_NetNS{Hostnetwork: true, Allnetns: in.Pods},
				})
				if err != nil {
					return "", err
				}

				var records []*machine.ConnectRecord

				for _, msg := range resp.GetMessages() {
					records = append(records, msg.GetConnectrecord()...)
				}

				var sb strings.Builder

				sb.WriteString("PROTO LOCAL REMOTE STATE PID/PROCESS NETNS\n")

				for _, r := range records[:min(len(records), maxEntries)] {
					fmt.Fprintf(&sb, "%s %s %s %s %d/%s %s\n",
						r.GetL4Proto(), hostPort(r.GetLocalip(), r.GetLocalport()), hostPort(r.GetRemoteip(), r.GetRemoteport()),
						r.GetState(), r.GetProcess().GetPid(), r.GetProcess().GetName(), cmp.Or(r.GetNetns(), "host"))
				}

				if len(records) > maxEntries {
					sb.WriteString(truncated)
				}

				return sb.String(), nil
			})
		},
	}
}

func hostPort(ip string, port uint32) string {
	return net.JoinHostPort(ip, strconv.FormatUint(uint64(port), 10))
}
