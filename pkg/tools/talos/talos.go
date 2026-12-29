// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package talos implements Talos tools, reaching nodes either directly or through Omni.
package talos

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/omni/client/pkg/client"
	"github.com/siderolabs/talos/pkg/machinery/api/common"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"
	clientconfig "github.com/siderolabs/talos/pkg/machinery/client/config"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/siderolabs/mcp-server/pkg/tools"
)

// NewClients creates Talos clients for contexts of the default talosconfig, by context name.
//
// No names select the current context. It returns no clients when a single context is not usable; with several
// contexts that is an error, as the remaining ones would be used without the agent choosing them.
func NewClients(ctx context.Context, contexts []string) (map[string]*talosclient.Client, error) {
	clients := map[string]*talosclient.Client{}

	cfg, err := clientconfig.Open("")
	if err != nil {
		if len(contexts) > 1 {
			return nil, fmt.Errorf("failed to read talosconfig: %w", err)
		}

		log.Printf("no usable talosconfig (%v), direct Talos access disabled", err)

		return clients, nil
	}

	if len(contexts) == 0 {
		contexts = []string{cfg.Context}
	}

	for _, name := range contexts {
		if clients[name] != nil {
			return nil, fmt.Errorf("duplicate Talos context %q", name)
		}

		c, err := talosclient.New(ctx, talosclient.WithConfig(cfg), talosclient.WithContextName(name))
		if err != nil {
			if len(contexts) > 1 {
				return nil, fmt.Errorf("Talos context %q: %w", name, err) //nolint:staticcheck
			}

			log.Printf("no usable talosconfig (%v), direct Talos access disabled", err)

			return clients, nil
		}

		clients[name] = c
	}

	return clients, nil
}

// Instructions tells the agent which clusters and nodes the talosconfig contexts lead to.
func Instructions(direct map[string]*talosclient.Client) string {
	if len(direct) == 0 {
		return ""
	}

	var sb strings.Builder

	sb.WriteString("Talos tools called without `cluster` use the local talosconfig. ")

	if len(direct) > 1 {
		sb.WriteString("Choose one of its contexts with `context`:\n")
	} else {
		sb.WriteString("They always use this context of it:\n")
	}

	for _, name := range slices.Sorted(maps.Keys(direct)) {
		cfg := direct[name].GetConfigContext()

		fmt.Fprintf(&sb, "- %s: endpoints %s", name, strings.Join(cfg.Endpoints, ", "))

		if len(cfg.Nodes) > 0 {
			fmt.Fprintf(&sb, "; nodes %s", strings.Join(cfg.Nodes, ", "))
		}

		sb.WriteString("\n")
	}

	return sb.String()
}

// Backends holds the available routes to Talos API; nil means disabled.
type Backends struct {
	// Omni routes requests through the Omni Talos API proxy.
	Omni *client.Client
	// Direct uses the local talosconfig: clients by context name. Calls have to give the name if there are several.
	Direct map[string]*talosclient.Client
}

type backends struct {
	omni   *omniTalos
	direct map[string]*talosclient.Client
}

// omniTalos reaches Talos nodes through the Omni Talos API proxy.
type omniTalos struct {
	c   *client.Client
	cfg *clientconfig.Config
	key string
	mu  sync.Mutex
}

// config fetches the instance talosconfig from Omni once; failures are retried on the next call.
func (o *omniTalos) config(ctx context.Context) (*clientconfig.Config, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.cfg != nil {
		return o.cfg, nil
	}

	raw, err := o.c.Management().Talosconfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get talosconfig from Omni: %w", err)
	}

	if o.cfg, err = clientconfig.FromBytes(raw); err != nil {
		return nil, err
	}

	return o.cfg, nil
}

// client returns a Talos client for the target and a func to release it.
func (b backends) client(ctx context.Context, t talosTarget) (*talosclient.Client, func(), error) {
	if t.Cluster == "" {
		if len(b.direct) == 0 {
			return nil, nil, errors.New("direct Talos access is disabled; set cluster to route through Omni")
		}

		// the tools have no context argument without a choice
		if len(b.direct) == 1 {
			t.Context = b.contexts()[0]
		}

		c, ok := b.direct[t.Context]
		if !ok {
			return nil, nil, fmt.Errorf("context must be one of %q", b.contexts())
		}

		return c, func() {}, nil
	}

	// a policy may have allowed the call because of either of them
	if t.Context != "" {
		return nil, nil, errors.New("cluster and context are mutually exclusive")
	}

	if b.omni == nil {
		return nil, nil, errors.New("Omni access is disabled; omit cluster to use talosconfig directly") //nolint:staticcheck
	}

	cfg, err := b.omni.config(ctx)
	if err != nil {
		return nil, nil, err
	}

	c, err := talosclient.New(ctx,
		talosclient.WithConfig(cfg),
		talosclient.WithServiceAccount(b.omni.key),
		talosclient.WithCluster(t.Cluster),
	)
	if err != nil {
		return nil, nil, err
	}

	return c, func() { c.Close() }, nil //nolint:errcheck
}

// contexts returns the talosconfig contexts to choose from.
func (b backends) contexts() []string {
	return slices.Sorted(maps.Keys(b.direct))
}

type talosTarget struct {
	Cluster string   `json:"cluster,omitempty" jsonschema:"Omni cluster name: routes the request through Omni; omit to use the local talosconfig directly"`
	Context string   `json:"context,omitempty" jsonschema:"talosconfig context to use; required unless the request is routed through Omni"`
	Nodes   []string `json:"nodes" jsonschema:"target nodes: IPs/hostnames, or Omni machine IDs/node names when routed through Omni"`
}

const maxTailLines = 10000

// tailLines bounds tail_lines to a meaningful range; the default is applied by the SDK.
func tailLines(props map[string]*jsonschema.Schema) {
	p := props["tail_lines"]
	p.Default = json.RawMessage("200")
	p.Minimum = new(1.0)
	p.Maximum = new(float64(maxTailLines))
}

// targetSchema fixes the inferred schema of talosTarget and directTarget.
func (b backends) targetSchema(props map[string]*jsonschema.Schema) {
	if len(b.direct) > 1 {
		for _, name := range b.contexts() {
			props["context"].Enum = append(props["context"].Enum, name)
		}
	} else {
		delete(props, "context")
	}

	// a nil slice infers as ["null", "array"]
	props["nodes"].Types = nil
	props["nodes"].Type = "array"
	props["nodes"].MinItems = new(1)
	props["nodes"].Items.MinLength = new(1)
}

// eachNode runs fn against every target node and concatenates the per-node output; node errors are reported inline.
func (b backends) eachNode(
	ctx context.Context, t talosTarget,
	fn func(ctx context.Context, c *talosclient.Client) (string, error),
) (*mcp.CallToolResult, any, error) {
	if len(t.Nodes) == 0 {
		return nil, nil, errors.New("at least one node is required")
	}

	c, release, err := b.client(ctx, t)
	if err != nil {
		return nil, nil, err
	}

	defer release()

	var sb strings.Builder

	for _, node := range t.Nodes {
		fmt.Fprintf(&sb, "--- node %s ---\n%s", node, onNode(ctx, c, node, fn))
	}

	return tools.Text(sb.String()), nil, nil
}

// onNode runs fn against a node; an error follows the output produced before it.
func onNode(ctx context.Context, c *talosclient.Client, node string, fn func(ctx context.Context, c *talosclient.Client) (string, error)) string {
	// ends the streams fn has not read to the end
	ctx, cancel := context.WithCancel(talosclient.WithNode(ctx, node))
	defer cancel()

	out, err := fn(ctx, c)
	if err == nil {
		return out
	}

	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}

	return out + "error: " + err.Error() + "\n"
}

// jsonLine renders the result of a unary Talos API call as a line of JSON.
func jsonLine(resp proto.Message, err error) (string, error) {
	if err != nil {
		return "", err
	}

	out, err := protojson.Marshal(resp)

	return string(out) + "\n", err
}

// Register adds the Talos tools to the server.
func Register(server *mcp.Server, routes Backends) {
	b := backends{direct: routes.Direct}

	if routes.Omni != nil {
		// same service account as the Omni client, see omni.NewClient
		b.omni = &omniTalos{c: routes.Omni, key: os.Getenv("OMNI_SERVICE_ACCOUNT_KEY")}
	}

	tools.Add(server, talosGet(b))
	tools.Add(server, talosLogs(b))
	tools.Add(server, talosDmesg(b))
	tools.Add(server, talosVersion(b))
	tools.Add(server, talosContainers(b))
	tools.Add(server, talosServices(b))
	tools.Add(server, talosEtcd(b))
	tools.Add(server, talosHealth(b))
	tools.Add(server, talosEvents(b))
	tools.Add(server, talosProcesses(b))
	tools.Add(server, talosNetstat(b))
	tools.Add(server, talosDu(b))
	tools.Add(server, talosLs(b))
	tools.Add(server, talosStats(b))
	tools.Add(server, talosImages(b))
	tools.Add(server, talosStatfs(b))
	tools.Add(server, talosRead(b))
	tools.Add(server, talosPcap(b))
	tools.Add(server, talosServiceControl(b))
	tools.Add(server, talosReboot(b))
	tools.Add(server, talosEtcdDefrag(b))
	tools.Add(server, talosEtcdAlarmDisarm(b))
	tools.Add(server, talosImagePull(b))
	tools.Add(server, talosApplyConfig(b))
	tools.Add(server, talosUpgrade(b))
	tools.Add(server, talosRollback(b))
}

// readStream drains a Talos data stream into a string.
func readStream(recv func() (*common.Data, error)) (string, error) {
	var buf bytes.Buffer

	for {
		msg, err := recv()
		if errors.Is(err, io.EOF) {
			return buf.String(), nil
		}

		if err != nil {
			return buf.String(), err
		}

		buf.Write(msg.GetBytes())
	}
}

// enum restricts an optional property to the values; the first one is the default, applied by the SDK.
func enum(p *jsonschema.Schema, values ...string) {
	p.Default = json.RawMessage(strconv.Quote(values[0]))

	for _, v := range values {
		p.Enum = append(p.Enum, v)
	}
}

func containerNamespaces(props map[string]*jsonschema.Schema) {
	enum(props["namespace"], constants.SystemContainerdNamespace, "cri", constants.TalosContainersContainerdNamespace)
}

// containerNamespace maps a namespace of containerNamespaces to the containerd namespace and the driver to query it with.
func containerNamespace(namespace string) (string, common.ContainerDriver) {
	if namespace == "cri" {
		return constants.K8sContainerdNamespace, common.ContainerDriver_CRI
	}

	return namespace, common.ContainerDriver_CONTAINERD
}

// bounds restricts an optional integer property to a range and sets its default, applied by the SDK.
func bounds(p *jsonschema.Schema, def, lowest, highest int) {
	p.Default = json.RawMessage(strconv.Itoa(def))
	p.Minimum = new(float64(lowest))
	p.Maximum = new(float64(highest))
}

// singleNode allows only one target node per call.
func singleNode(props map[string]*jsonschema.Schema) {
	props["nodes"].MaxItems = new(1)
}

// maxEntries limits the output of tools returning lists of unknown length.
const maxEntries = 1000

var truncated = fmt.Sprintf("... truncated at %d entries\n", maxEntries)

// readEntries drains a stream, rendering up to maxEntries of its messages.
func readEntries[T any](recv func() (T, error), render func(T) string) (string, error) {
	var sb strings.Builder

	for n := 0; ; n++ {
		msg, err := recv()
		if errors.Is(err, io.EOF) {
			return sb.String(), nil
		}

		if err != nil {
			return sb.String(), err
		}

		if n == maxEntries {
			return sb.String() + truncated, nil
		}

		sb.WriteString(render(msg))
	}
}

// directTarget is the target of tools which Omni does not proxy, as it manages these operations itself.
type directTarget struct {
	Context string   `json:"context,omitempty" jsonschema:"talosconfig context to use; required"`
	Nodes   []string `json:"nodes" jsonschema:"target nodes: IPs or hostnames"`
}

func (t directTarget) target() talosTarget {
	return talosTarget{Context: t.Context, Nodes: t.Nodes}
}
