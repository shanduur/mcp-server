// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosApplyConfigInput struct {
	Config string `json:"config" jsonschema:"complete machine configuration YAML, not a patch"`
	Mode   string `json:"mode,omitempty" jsonschema:"auto, no-reboot, staged (apply on next reboot) or try (revert automatically after a timeout)"`
	directTarget
	TryTimeoutSeconds int  `json:"try_timeout_seconds,omitempty" jsonschema:"when to revert in try mode"`
	DryRun            bool `json:"dry_run" jsonschema:"only show the changes"`
}

func talosApplyConfig(b backends) tools.Tool[talosApplyConfigInput] {
	return tools.Tool[talosApplyConfigInput]{
		Def: &mcp.Tool{
			Name: "talos_apply_config",
			Description: "Apply a machine configuration to each node, equivalent to `talosctl apply-config`. " +
				"Run with dry_run true first to preview the diff, which may contain secrets; dry_run false applies it. " +
				"Direct Talos access only: change clusters managed by Omni with omni_template_sync.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    false,
				DestructiveHint: new(true),
				IdempotentHint:  false,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosApplyConfigInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				enum(props["mode"], "auto", "no-reboot", "staged", "try")
				bounds(props["try_timeout_seconds"], 60, 1, 3600)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosApplyConfigInput) (*mcp.CallToolResult, any, error) {
			mode := strings.ToUpper(strings.ReplaceAll(in.Mode, "-", "_"))

			return b.eachNode(ctx, in.target(), func(ctx context.Context, c *talosclient.Client) (string, error) {
				resp, err := c.ApplyConfiguration(ctx, &machine.ApplyConfigurationRequest{
					Data:           []byte(in.Config),
					Mode:           machine.ApplyConfigurationRequest_Mode(machine.ApplyConfigurationRequest_Mode_value[mode]),
					DryRun:         in.DryRun,
					TryModeTimeout: durationpb.New(time.Duration(in.TryTimeoutSeconds) * time.Second),
				})
				if err != nil {
					return "", err
				}

				var sb strings.Builder

				for _, msg := range resp.GetMessages() {
					for _, warning := range msg.GetWarnings() {
						fmt.Fprintf(&sb, "warning: %s\n", warning)
					}

					fmt.Fprintln(&sb, msg.GetModeDetails())
				}

				return sb.String(), nil
			})
		},
	}
}
