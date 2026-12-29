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
	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/gopacket/gopacket/pcapgo"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"google.golang.org/grpc/codes"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

// maxPacketSize is the snap length talosctl uses, as captured packets may exceed the one in the pcap header.
const maxPacketSize = 262144

type talosPcapInput struct {
	Interface string `json:"interface" jsonschema:"network interface, e.g. eth0; list them with talos_get type links"`
	BPFFilter string `json:"bpf_filter,omitempty" jsonschema:"compiled BPF filter as printed by tcpdump -dd; when omitted, Talos API traffic (TCP port 50000) is left out"`
	talosTarget
	DurationSeconds int  `json:"duration_seconds,omitempty" jsonschema:"how long to capture"`
	MaxPackets      int  `json:"max_packets,omitempty" jsonschema:"stop after this many packets"`
	Promiscuous     bool `json:"promiscuous,omitempty" jsonschema:"put the interface into promiscuous mode"`
}

func talosPcap(b backends) tools.Tool[talosPcapInput] {
	return tools.Tool[talosPcapInput]{
		Def: &mcp.Tool{
			Name: "talos_pcap",
			Description: "Capture packets on each node and summarize them, one line per packet without payloads, " +
				"equivalent to `talosctl pcap`. Requires the os:operator role.",
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(false),
			},
			InputSchema: tools.InputSchema[talosPcapInput](func(props map[string]*jsonschema.Schema) {
				b.targetSchema(props)
				bounds(props["duration_seconds"], 5, 1, 60)
				bounds(props["max_packets"], 100, 1, 1000)
			}),
		},
		Handler: func(ctx context.Context, _ *mcp.CallToolRequest, in talosPcapInput) (*mcp.CallToolResult, any, error) {
			filter, err := parseBPF(in.BPFFilter)
			if err != nil {
				return nil, nil, err
			}

			return b.eachNode(ctx, in.talosTarget, func(ctx context.Context, c *talosclient.Client) (string, error) {
				return capture(ctx, c, in, filter)
			})
		},
	}
}

func capture(ctx context.Context, c *talosclient.Client, in talosPcapInput, filter []*machine.BPFInstruction) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(in.DurationSeconds)*time.Second)
	defer cancel()

	r, err := c.PacketCapture(ctx, &machine.PacketCaptureRequest{Interface: in.Interface, Promiscuous: in.Promiscuous, BpfFilter: filter})
	if err != nil {
		return "", err
	}

	defer r.Close() //nolint:errcheck

	src, err := pcapgo.NewReader(r)
	if err != nil {
		return "", err
	}

	src.SetSnaplen(maxPacketSize)

	var sb strings.Builder

	for n := 0; n < in.MaxPackets; {
		data, info, err := src.ReadPacketData()
		if errors.Is(err, io.EOF) || talosclient.StatusCode(err) == codes.DeadlineExceeded {
			break
		}

		if err != nil {
			return sb.String(), err
		}

		packet := gopacket.NewPacket(data, src.LinkType(), gopacket.NoCopy)

		// ponytail: dropped here and not on the node, a default BPF program would need a variant per link type
		if len(filter) == 0 && isTalosAPI(packet) {
			continue
		}

		sb.WriteString(packetLine(packet, info))

		n++
	}

	if sb.Len() == 0 {
		return "no packets captured\n", nil
	}

	return sb.String(), nil
}

// isTalosAPI reports whether the packet belongs to the Talos API, which carries the capture itself.
func isTalosAPI(packet gopacket.Packet) bool {
	tcp, ok := packet.Layer(layers.LayerTypeTCP).(*layers.TCP)

	return ok && (tcp.SrcPort == constants.ApidPort || tcp.DstPort == constants.ApidPort)
}

// packetLine renders the time, length, addresses, ports, TCP flags and protocols of a packet.
func packetLine(packet gopacket.Packet, info gopacket.CaptureInfo) string {
	line := fmt.Sprintf("%s len=%d", info.Timestamp.UTC().Format(time.RFC3339Nano), info.Length)

	if l := packet.NetworkLayer(); l != nil {
		line += " " + l.NetworkFlow().String()
	} else if l := packet.LinkLayer(); l != nil {
		line += " " + l.LinkFlow().String()
	}

	if l := packet.TransportLayer(); l != nil {
		line += " ports " + l.TransportFlow().String()
	}

	if tcp, ok := packet.Layer(layers.LayerTypeTCP).(*layers.TCP); ok {
		line += " flags=" + tcpFlags(tcp)
	}

	names := make([]string, 0, len(packet.Layers()))
	for _, l := range packet.Layers() {
		names = append(names, l.LayerType().String())
	}

	return line + " " + strings.Join(names, "/") + "\n"
}

func tcpFlags(tcp *layers.TCP) string {
	var set []string

	for _, f := range []struct {
		name string
		on   bool
	}{{"SYN", tcp.SYN}, {"ACK", tcp.ACK}, {"FIN", tcp.FIN}, {"RST", tcp.RST}, {"PSH", tcp.PSH}} {
		if f.on {
			set = append(set, f.name)
		}
	}

	return strings.Join(set, ",")
}

// parseBPF parses the output of `tcpdump -dd`, lines like `{ 0x15, 0, 8, 0x00000060 },`.
func parseBPF(in string) ([]*machine.BPFInstruction, error) {
	var filter []*machine.BPFInstruction

	for line := range strings.Lines(in) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		ins := &machine.BPFInstruction{}

		if _, err := fmt.Sscanf(line, "{ 0x%x, %d, %d, 0x%x },", &ins.Op, &ins.Jt, &ins.Jf, &ins.K); err != nil {
			return nil, fmt.Errorf("invalid BPF instruction %q: %w", line, err)
		}

		filter = append(filter, ins)
	}

	return filter, nil
}
