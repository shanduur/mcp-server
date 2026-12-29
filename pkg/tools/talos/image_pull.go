// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"cmp"
	"context"
	"errors"
	"io"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosImagePullInput struct {
	Image     string `json:"image" jsonschema:"image reference, e.g. registry.k8s.io/pause:3.10"`
	Namespace string `json:"namespace,omitempty" jsonschema:"containerd namespace: system (etcd, kubelet, installer), cri (Kubernetes pods), inmem or taloscontainers"`
	talosTarget
}

func talosImagePull(b backends) tools.Tool[talosImagePullInput] {
	return tools.Tool[talosImagePullInput]{
		Def: &mcp.Tool{
			Name:        "talos_image_pull",
			Description: "Pull a container image to each node, equivalent to `talosctl image pull`.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    false,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(true),
			},
			InputSchema: tools.InputSchema[talosImagePullInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				imageNamespaces(props)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosImagePullInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				name, err := pullImage(ctx, c, in.Namespace, in.Image)
				if err != nil {
					return "", err
				}

				return "pulled " + name + "\n", nil
			})
		},
	}
}

// pullImage waits for the pull to complete and returns the name the image is stored under.
func pullImage(ctx context.Context, c *talosclient.Client, namespace, ref string) (string, error) {
	stream, err := c.ImageService().Pull(ctx, &machine.ImageServicePullRequest{Containerd: imageStore(namespace), ImageRef: ref})
	if err != nil {
		return "", err
	}

	var name string

	for {
		resp, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			if name == "" {
				return "", errors.New("the pull ended without an image name")
			}

			return name, nil
		}

		if err != nil {
			return "", err
		}

		// progress updates have no name
		name = cmp.Or(resp.GetName(), name)
	}
}
