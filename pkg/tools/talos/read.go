// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

type talosReadInput struct {
	Path string `json:"path" jsonschema:"absolute path of a regular file, e.g. /proc/meminfo"`
	talosTarget
	MaxBytes int `json:"max_bytes,omitempty" jsonschema:"read at most this many bytes from the start of the file"`
}

func talosRead(b backends) tools.Tool[talosReadInput] {
	return tools.Tool[talosReadInput]{
		Def: &mcp.Tool{
			Name:        "talos_read",
			Description: "Read a text file from each node, equivalent to `talosctl read`. Requires the os:admin role; files may contain secrets.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosReadInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				bounds(props["max_bytes"], 64<<10, 1, 1<<20)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosReadInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				r, err := c.Read(ctx, in.Path)
				if err != nil {
					return "", err
				}

				defer r.Close() //nolint:errcheck

				// one byte more, to tell whether the file was cut
				data, err := io.ReadAll(io.LimitReader(r, int64(in.MaxBytes)+1))
				if err != nil {
					return "", err
				}

				if bytes.IndexByte(data, 0) >= 0 {
					return "", errors.New("not a text file")
				}

				if len(data) > in.MaxBytes {
					return fmt.Sprintf("%s\n... truncated at %d bytes\n", data[:in.MaxBytes], in.MaxBytes), nil
				}

				return string(data), nil
			})
		},
	}
}
