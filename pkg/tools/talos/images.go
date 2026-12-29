// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"
	"fmt"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/common"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/constants"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosImagesInput struct {
	Namespace string `json:"namespace,omitempty" jsonschema:"containerd namespace: system (etcd, kubelet, installer), cri (Kubernetes pods), inmem or taloscontainers"`
	talosTarget
}

func talosImages(b backends) tools.Tool[talosImagesInput] {
	return tools.Tool[talosImagesInput]{
		Def: &mcp.Tool{
			Name:        "talos_images",
			Description: "List container images stored on each node, equivalent to `talosctl image list`.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosImagesInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				imageNamespaces(props)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosImagesInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				stream, err := c.ImageService().List(ctx, &machine.ImageServiceListRequest{Containerd: imageStore(in.Namespace)})
				if err != nil {
					return "", err
				}

				return readEntries(stream.Recv, func(img *machine.ImageServiceListResponse) string {
					return fmt.Sprintf("%s %s size=%d created=%s\n",
						img.GetName(), img.GetDigest(), img.GetSize(), img.GetCreatedAt().AsTime().Format(time.RFC3339))
				})
			})
		},
	}
}

func imageNamespaces(props map[string]*jsonschema.Schema) {
	enum(props["namespace"], "cri", "system", "inmem", constants.TalosContainersContainerdNamespace)
}

// imageStore maps a namespace of imageNamespaces to the containerd instance holding its images, as `talosctl image` does.
func imageStore(namespace string) *common.ContainerdInstance {
	switch namespace {
	case "system":
		return &common.ContainerdInstance{Driver: common.ContainerDriver_CRI, Namespace: common.ContainerdNamespace_NS_SYSTEM}
	case "inmem":
		return &common.ContainerdInstance{Driver: common.ContainerDriver_CONTAINERD, Namespace: common.ContainerdNamespace_NS_SYSTEM}
	case constants.TalosContainersContainerdNamespace:
		return &common.ContainerdInstance{Driver: common.ContainerDriver_CONTAINERD, Namespace: common.ContainerdNamespace_NS_TALOSCONTAINERS}
	default:
		return &common.ContainerdInstance{Driver: common.ContainerDriver_CRI, Namespace: common.ContainerdNamespace_NS_CRI}
	}
}
