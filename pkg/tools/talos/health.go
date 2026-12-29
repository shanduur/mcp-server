// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/cluster"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"
	"google.golang.org/grpc/codes"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosHealthInput struct {
	talosTarget
	TimeoutSeconds int `json:"timeout_seconds,omitempty" jsonschema:"how long to wait for the cluster to become healthy"`
}

func talosHealth(b backends) tools.Tool[talosHealthInput] {
	return tools.Tool[talosHealthInput]{
		Def: &mcp.Tool{
			Name: "talos_health",
			Description: "Check the health of the whole cluster (etcd, Kubernetes, nodes), equivalent to `talosctl health`. " +
				"Pass a single control plane node, which runs the checks for all nodes. " +
				"Requires the os:admin role, which Omni does not grant: for clusters managed by Omni get ClusterStatuses with omni_get instead.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosHealthInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				singleNode(props)
				bounds(props["timeout_seconds"], 60, 1, 600)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosHealthInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				// empty cluster info: the node discovers the members
				stream, err := c.ClusterHealthCheck(ctx, time.Duration(in.TimeoutSeconds)*time.Second, &cluster.ClusterInfo{})
				if err != nil {
					return "", err
				}

				var sb strings.Builder

				for {
					msg, err := stream.Recv()
					if errors.Is(err, io.EOF) {
						return sb.String() + "healthy\n", nil
					}

					if err != nil {
						return sb.String(), err
					}

					fmt.Fprintln(&sb, msg.GetMessage())

					// the node runs the checks with the roles of the caller and retries a denied one until the timeout
					if strings.Contains(msg.GetMessage(), codes.PermissionDenied.String()) {
						sb.WriteString("stopped: the checks require the os:admin role, which Omni does not grant\n")

						return sb.String(), nil
					}
				}
			})
		},
	}
}
