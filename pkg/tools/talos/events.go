// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

// eventsWindow is how long to wait for the past events, as the stream does not tell where they end.
const eventsWindow = 3 * time.Second

type talosEventsInput struct {
	talosTarget
	TailEvents int `json:"tail_events,omitempty" jsonschema:"number of most recent events"`
}

func talosEvents(b backends) tools.Tool[talosEventsInput] {
	return tools.Tool[talosEventsInput]{
		Def: &mcp.Tool{
			Name: "talos_events",
			Description: "Get recent runtime events (boot sequences, service state changes, config errors) from each node, " +
				"equivalent to `talosctl events --tail`.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosEventsInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				bounds(props["tail_events"], 50, 1, 1000)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosEventsInput) (*mcp.CallToolResult, any, error) {
			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				return tailEvents(ctx, c, in.TailEvents)
			})
		},
	}
}

func tailEvents(ctx context.Context, c *talosclient.Client, count int) (string, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	stream, err := c.Events(streamCtx, talosclient.WithTailEvents(int32(count)))
	if err != nil {
		return "", err
	}

	// the stream starts with an empty event
	if _, err = stream.Recv(); err != nil {
		return "", err
	}

	defer time.AfterFunc(eventsWindow, cancel).Stop()

	var sb strings.Builder

	for range count {
		ev, err := stream.Recv()
		if err != nil {
			// the window has closed, unless the call itself was canceled
			if streamCtx.Err() != nil && ctx.Err() == nil {
				break
			}

			return sb.String(), err
		}

		sb.WriteString(eventLine(ev))
	}

	return sb.String(), nil
}

// eventLine renders an event as time, type, actor ID and payload.
func eventLine(ev *machine.Event) string {
	payload := "{}"

	// events unknown to the client are listed by type only
	if decoded, err := talosclient.UnmarshalEvent(ev); err == nil {
		if out, err := protojson.Marshal(decoded.Payload); err == nil {
			payload = string(out)
		}
	}

	return fmt.Sprintf("%s %s actor=%q %s\n", eventTime(ev.GetId()), path.Base(ev.GetData().GetTypeUrl()), ev.GetActorId(), payload)
}

// eventTime extracts the timestamp from an event ID, which is an xid: base32hex with the Unix time in the first 4 bytes.
func eventTime(id string) string {
	raw, err := base32.HexEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(id))
	if err != nil || len(raw) != 12 {
		return "-"
	}

	return time.Unix(int64(binary.BigEndian.Uint32(raw)), 0).UTC().Format(time.RFC3339)
}
