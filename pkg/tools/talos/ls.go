// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"
	"fmt"
	"io/fs"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosLsInput struct {
	Path string `json:"path" jsonschema:"absolute path of the directory, e.g. /var/log"`
	talosTarget
	Depth int `json:"depth,omitempty" jsonschema:"how many directory levels to list"`
}

func talosLs(b backends) tools.Tool[talosLsInput] {
	return tools.Tool[talosLsInput]{
		Def: &mcp.Tool{
			Name:        "talos_ls",
			Description: "List files of a directory on each node, equivalent to `talosctl list --long`.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosLsInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				bounds(props["depth"], 1, 1, 10)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosLsInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				stream, err := c.LS(ctx, &machine.ListRequest{
					Root:           in.Path,
					Recurse:        in.Depth > 1,
					RecursionDepth: int32(in.Depth),
				})
				if err != nil {
					return "", err
				}

				return readEntries(stream.Recv, fileLine)
			})
		},
	}
}

func fileLine(f *machine.FileInfo) string {
	if f.GetError() != "" {
		return fmt.Sprintf("%s: error: %s\n", f.GetName(), f.GetError())
	}

	name := f.GetName()
	if f.GetLink() != "" {
		name += " -> " + f.GetLink()
	}

	return fmt.Sprintf("%s %d:%d %d %s %s\n",
		fs.FileMode(f.GetMode()), f.GetUid(), f.GetGid(), f.GetSize(), time.Unix(f.GetModified(), 0).UTC().Format(time.RFC3339), name)
}
