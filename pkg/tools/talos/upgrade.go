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

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosUpgradeInput struct {
	Image string `json:"image" jsonschema:"installer image, e.g. factory.talos.dev/metal-installer/<schematic ID>:v1.15.0"`
	directTarget
}

func talosUpgrade(b backends) tools.Tool[talosUpgradeInput] {
	return tools.Tool[talosUpgradeInput]{
		Def: &mcp.Tool{
			Name: "talos_upgrade",
			Description: "Install a Talos version on a node, equivalent to `talosctl upgrade --no-reboot`. Requires Talos 1.14 or later. " +
				"The node runs the new version after a reboot, see talos_reboot. " +
				"Direct Talos access only: upgrade clusters managed by Omni with omni_template_sync.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    false,
				DestructiveHint: new(true),
				IdempotentHint:  false,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosUpgradeInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				singleNode(props)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosUpgradeInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.target(), func(ctx context.Context, c *talosclient.Client) (string, error) {
				return upgrade(ctx, c, in.Image)
			})
		},
	}
}

func upgrade(ctx context.Context, c *talosclient.Client, image string) (string, error) {
	const namespace = "system"

	name, err := pullImage(ctx, c, namespace, image)
	if err != nil {
		return "", fmt.Errorf("failed to pull the installer: %w", err)
	}

	stream, err := c.LifecycleService().Upgrade(ctx, &machine.LifecycleServiceUpgradeRequest{
		Containerd: imageStore(namespace),
		Source:     &machine.InstallArtifactsSource{ImageName: name},
	})
	if err != nil {
		return "", err
	}

	var sb strings.Builder

	finished := false

	for {
		resp, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			if !finished {
				return sb.String(), errors.New("the installer ended without an exit code")
			}

			return sb.String() + "installed, reboot the node to run the new version\n", nil
		}

		if err != nil {
			return sb.String(), err
		}

		switch progress := resp.GetProgress().GetResponse().(type) {
		case *machine.LifecycleServiceInstallProgress_Message:
			fmt.Fprintln(&sb, strings.TrimSuffix(progress.Message, "\n"))
		case *machine.LifecycleServiceInstallProgress_ExitCode:
			// the API reports installer failures only through the exit code
			if progress.ExitCode != 0 {
				return sb.String(), fmt.Errorf("the installer failed with exit code %d", progress.ExitCode)
			}

			finished = true
		}
	}
}
