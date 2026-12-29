// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"maps"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/gopacket/gopacket/pcapgo"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/siderolabs/talos/pkg/machinery/api/cluster"
	"github.com/siderolabs/talos/pkg/machinery/api/common"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/siderolabs/mcp-server/pkg/policy"
	"github.com/siderolabs/mcp-server/pkg/tools/talos"
)

func connect(t *testing.T, routes talos.Backends) *mcp.ClientSession {
	t.Helper()

	server := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	talos.Register(server, routes)

	st, ct := mcp.NewInMemoryTransports()

	if _, err := server.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { cs.Close() }) //nolint:errcheck

	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()

	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}

	return res.Content[0].(*mcp.TextContent).Text, res.IsError //nolint:errcheck,forcetypeassert
}

func TestDisabledBackends(t *testing.T) {
	cs := connect(t, talos.Backends{})

	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{
			args: map[string]any{
				"nodes": []string{"10.5.0.2"},
			},
			want: "direct Talos access is disabled",
		},
		{
			args: map[string]any{
				"nodes":   []string{"10.5.0.2"},
				"cluster": "dev",
			},
			want: "Omni access is disabled",
		},
		{
			args: map[string]any{
				"nodes": []string{},
			},
			want: "nodes",
		},
	} {
		out, isErr := call(t, cs, "talos_version", tc.args)
		if !isErr || !strings.Contains(out, tc.want) {
			t.Errorf("talos_version(%v) = %q (error %v), want error containing %q", tc.args, out, isErr, tc.want)
		}
	}
}

// TestUnreachableNode checks that per-node failures are reported inline instead of failing the call.
func TestUnreachableNode(t *testing.T) {
	c, err := talosclient.New(t.Context(),
		talosclient.WithEndpoints("127.0.0.1:1"),
		talosclient.WithTLSConfig(&tls.Config{InsecureSkipVerify: true}), //nolint:gosec
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { c.Close() }) //nolint:errcheck

	cs := connect(t, talos.Backends{Direct: single(c)})
	nodes := []string{"10.5.0.2", "10.5.0.3"}

	for _, tc := range []struct {
		args map[string]any
		tool string
	}{
		{
			tool: "talos_version",
			args: map[string]any{
				"nodes": nodes,
			},
		},
		{
			tool: "talos_get",
			args: map[string]any{
				"nodes": nodes,
				"type":  "members",
			},
		},
		{
			tool: "talos_logs",
			args: map[string]any{
				"nodes":   nodes,
				"service": "kubelet",
			},
		},
		{
			tool: "talos_dmesg",
			args: map[string]any{
				"nodes": nodes,
			},
		},
		{
			tool: "talos_containers",
			args: map[string]any{
				"nodes": nodes,
			},
		},
		{
			tool: "talos_services",
			args: map[string]any{
				"nodes": nodes,
			},
		},
		{
			tool: "talos_etcd",
			args: map[string]any{
				"nodes": nodes,
			},
		},
		{
			tool: "talos_events",
			args: map[string]any{
				"nodes": nodes,
			},
		},
		{
			tool: "talos_processes",
			args: map[string]any{
				"nodes": nodes,
			},
		},
		{
			tool: "talos_netstat",
			args: map[string]any{
				"nodes": nodes,
			},
		},
		{
			tool: "talos_du",
			args: map[string]any{
				"nodes": nodes,
				"path":  "/",
			},
		},
		{
			tool: "talos_ls",
			args: map[string]any{
				"nodes": nodes,
				"path":  "/",
			},
		},
		{
			tool: "talos_stats",
			args: map[string]any{
				"nodes": nodes,
			},
		},
		{
			tool: "talos_images",
			args: map[string]any{
				"nodes": nodes,
			},
		},
		{
			tool: "talos_statfs",
			args: map[string]any{
				"nodes": nodes,
				"path":  "/",
			},
		},
		{
			tool: "talos_read",
			args: map[string]any{
				"nodes": nodes,
				"path":  "/etc/os-release",
			},
		},
		{
			tool: "talos_pcap",
			args: map[string]any{
				"nodes":     nodes,
				"interface": "eth0",
			},
		},
		{
			tool: "talos_service_control",
			args: map[string]any{
				"nodes":   nodes,
				"service": "kubelet",
				"action":  "restart",
			},
		},
		{
			tool: "talos_image_pull",
			args: map[string]any{
				"nodes": nodes,
				"image": "pause:3",
			},
		},
		{
			tool: "talos_apply_config",
			args: map[string]any{
				"nodes":   nodes,
				"config":  "a: b",
				"dry_run": true,
			},
		},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			out, isErr := call(t, cs, tc.tool, tc.args)
			if isErr {
				t.Fatalf("%s failed: %s", tc.tool, out)
			}

			for _, node := range nodes {
				if !strings.Contains(out, "--- node "+node+" ---\nerror: ") {
					t.Errorf("%s output lacks error for node %s: %q", tc.tool, node, out)
				}
			}
		})
	}
}

// single is the direct backend without a choice of contexts.
func single(c *talosclient.Client) map[string]*talosclient.Client {
	return map[string]*talosclient.Client{"": c}
}

func TestInstructions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "talosconfig")
	t.Setenv("TALOSCONFIG", path)

	if err := os.WriteFile(path, []byte(`context: prod
contexts:
  dev:
    endpoints: [10.5.0.2]
  prod:
    endpoints: [10.6.0.2, 10.6.0.3]
    nodes: [10.6.0.4]
  empty: {}
`), 0o600); err != nil {
		t.Fatal(err)
	}

	const (
		dev  = "- dev: endpoints 10.5.0.2\n"
		prod = "- prod: endpoints 10.6.0.2, 10.6.0.3; nodes 10.6.0.4\n"
	)

	for _, tc := range []struct {
		name     string
		want     string
		contexts []string
		wantErr  bool
	}{
		{
			name: "current",
			want: "They always use this context of it:\n" + prod,
		},
		{
			name:     "single",
			contexts: []string{"dev"},
			want:     "They always use this context of it:\n" + dev,
		},
		{
			name:     "several",
			contexts: []string{"prod", "dev"},
			want:     "Choose one of its contexts with `context`:\n" + dev + prod,
		},
		{
			name:     "unusable",
			contexts: []string{"empty"},
		},
		{
			name:     "one of several unusable",
			contexts: []string{"dev", "empty"},
			wantErr:  true,
		},
		{
			name:     "duplicate",
			contexts: []string{"dev", "dev"},
			wantErr:  true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clients, err := talos.NewClients(t.Context(), tc.contexts)
			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}

			for _, c := range clients {
				defer c.Close() //nolint:errcheck
			}

			if got := talos.Instructions(clients); !strings.HasSuffix(got, tc.want) || (got == "") != (tc.want == "") {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestContexts(t *testing.T) {
	broken, err := talosclient.New(t.Context(),
		talosclient.WithEndpoints("127.0.0.1:1"),
		talosclient.WithTLSConfig(&tls.Config{InsecureSkipVerify: true}), //nolint:gosec
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { broken.Close() }) //nolint:errcheck

	several := connect(t, talos.Backends{Direct: map[string]*talosclient.Client{"dev": fakeNode(t), "prod": broken}})
	one := connect(t, talos.Backends{Direct: single(fakeNode(t))})

	for _, tc := range []struct {
		cs      *mcp.ClientSession
		args    map[string]any
		name    string
		tool    string
		want    string
		wantErr bool
	}{
		{
			name: "chosen",
			cs:   several,
			tool: "talos_version",
			args: map[string]any{
				"context": "dev",
			},
			want: "v1.15.0",
		},
		{
			name: "other",
			cs:   several,
			tool: "talos_version",
			args: map[string]any{
				"context": "prod",
			},
			want: "error: ",
		},
		{
			name: "direct only tool",
			cs:   several,
			tool: "talos_rollback",
			args: map[string]any{
				"context": "dev",
			},
			want: "rolled back",
		},
		{
			name:    "missing",
			cs:      several,
			tool:    "talos_version",
			want:    `context must be one of ["dev" "prod"]`,
			wantErr: true,
		},
		{
			name: "unknown",
			cs:   several,
			tool: "talos_version",
			args: map[string]any{
				"context": "staging",
			},
			want:    "enum",
			wantErr: true,
		},
		{
			name: "with cluster",
			cs:   several,
			tool: "talos_version",
			args: map[string]any{
				"context": "prod",
				"cluster": "dev",
			},
			want:    "mutually exclusive",
			wantErr: true,
		},
		{
			name: "no choice",
			cs:   one,
			tool: "talos_version",
			args: map[string]any{
				"context": "dev",
			},
			want:    "context",
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := map[string]any{"nodes": []string{"a"}}
			maps.Copy(args, tc.args)

			if out, isErr := call(t, tc.cs, tc.tool, args); isErr != tc.wantErr || !strings.Contains(out, tc.want) {
				t.Errorf("got %q (error %v), want %q (error %v)", out, isErr, tc.want, tc.wantErr)
			}
		})
	}
}

func TestTailLinesBounds(t *testing.T) {
	cs := connect(t, talos.Backends{})

	for _, n := range []int{0, 10001} {
		if out, isErr := call(t, cs, "talos_dmesg", map[string]any{"nodes": []string{"a"}, "tail_lines": n}); !isErr {
			t.Errorf("tail_lines %d accepted: %q", n, out)
		}
	}
}

// TestDefaultPolicyReadOnly checks that the default policy does not allow tools which change nodes.
func TestDefaultPolicyReadOnly(t *testing.T) {
	pol, err := policy.Load("")
	if err != nil {
		t.Fatal(err)
	}

	list, err := connect(t, talos.Backends{}).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, tool := range list.Tools {
		if pol.Visible(tool.Name) && !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s is not read-only, but allowed by the default policy", tool.Name)
		}
	}
}

type fakeMachine struct {
	machine.UnimplementedMachineServiceServer
}

func (fakeMachine) Version(context.Context, *emptypb.Empty) (*machine.VersionResponse, error) {
	return &machine.VersionResponse{Messages: []*machine.Version{{Version: &machine.VersionInfo{Tag: "v1.15.0"}}}}, nil
}

// fakeNode serves a fake Talos API, which mostly echoes the requests, and returns a client for it.
func fakeNode(t *testing.T) *talosclient.Client {
	t.Helper()

	server := grpc.NewServer()
	machine.RegisterMachineServiceServer(server, fakeMachine{})
	cluster.RegisterClusterServiceServer(server, fakeCluster{})
	machine.RegisterImageServiceServer(server, fakeImages{})
	machine.RegisterStorageServiceServer(server, fakeStorage{})
	machine.RegisterLifecycleServiceServer(server, fakeLifecycle{})

	ts := httptest.NewUnstartedServer(server)
	ts.EnableHTTP2 = true
	ts.StartTLS()
	t.Cleanup(ts.Close)

	c, err := talosclient.New(t.Context(),
		talosclient.WithEndpoints(ts.Listener.Addr().String()),
		talosclient.WithTLSConfig(&tls.Config{InsecureSkipVerify: true}), //nolint:gosec
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { c.Close() }) //nolint:errcheck

	return c
}

func TestTools(t *testing.T) { //nolint:maintidx
	t.Parallel()

	cs := connect(t, talos.Backends{Direct: single(fakeNode(t))})

	for _, tc := range []struct {
		args map[string]any
		tool string
		want string
	}{
		{
			tool: "talos_version",
			want: "v1.15.0",
		},
		{
			tool: "talos_logs",
			args: map[string]any{
				"service": "kubelet",
			},
			want: `system CONTAINERD kubelet 200`,
		},
		{
			tool: "talos_logs",
			args: map[string]any{
				"service":    "kube-system/pod:app",
				"namespace":  "cri",
				"tail_lines": 5,
			},
			want: `k8s.io CRI kube-system/pod:app 5`,
		},
		{
			tool: "talos_logs",
			args: map[string]any{
				"service":   "app",
				"namespace": "taloscontainers",
			},
			want: `taloscontainers CONTAINERD app 200`,
		},
		{
			tool: "talos_containers",
			args: map[string]any{},
			want: `"id":"system/CONTAINERD"`,
		},
		{
			tool: "talos_containers",
			args: map[string]any{
				"namespace": "cri",
			},
			want: `"id":"k8s.io/CRI"`,
		},
		{
			tool: "talos_services",
			args: map[string]any{},
			want: `"id":"etcd"`,
		},
		{
			tool: "talos_etcd",
			args: map[string]any{},
			want: `"dbSize":"42"`,
		},
		{
			tool: "talos_etcd",
			args: map[string]any{
				"query": "members",
			},
			want: `"hostname":"cp-1"`,
		},
		{
			tool: "talos_etcd",
			args: map[string]any{
				"query": "alarms",
			},
			want: `"alarm":"NOSPACE"`,
		},
		{
			tool: "talos_health",
			args: map[string]any{},
			want: `waiting 1m0s
healthy
`,
		},
		{
			tool: "talos_health",
			args: map[string]any{
				"timeout_seconds": 2,
			},
			want: "desc = no\nstopped: ",
		},
		{
			tool: "talos_health",
			args: map[string]any{
				"timeout_seconds": 1,
			},
			want: `waiting 1s
error: `,
		},
		{
			tool: "talos_events",
			args: map[string]any{},
			want: `2026-12-29T00:00:00Z machine.ServiceStateEvent actor="me" {"service":"kubelet"`,
		},
		{
			tool: "talos_events",
			args: map[string]any{
				"tail_events": 1,
			},
			want: `service":"kubelet"`,
		},
		{
			tool: "talos_processes",
			args: map[string]any{},
			want: `COMMAND
2 0  0 1.00 200 /bin/big
1 0  0 9.00 100 init --flag
`,
		},
		{
			tool: "talos_processes",
			args: map[string]any{
				"sort":  "cpu",
				"limit": 1,
			},
			want: `COMMAND
1 0  0 9.00 100 init --flag
`,
		},
		{
			tool: "talos_netstat",
			args: map[string]any{},
			want: `tcp6 [::1]:50000 [::]:0 LISTEN 7/apid ALL-false
`,
		},
		{
			tool: "talos_netstat",
			args: map[string]any{
				"filter": "listening",
				"pods":   true,
			},
			want: `LISTENING-true
`,
		},
		{
			tool: "talos_du",
			args: map[string]any{
				"path": "/var",
			},
			want: `2 /var false
`,
		},
		{
			tool: "talos_du",
			args: map[string]any{
				"path":  "/var",
				"depth": 0,
				"all":   true,
			},
			want: `1 /var true
`,
		},
		{
			tool: "talos_ls",
			args: map[string]any{
				"path": "/var",
			},
			want: `-rw-r--r-- 0:0 1 1970-01-01T00:00:00Z /var false 1
`,
		},
		{
			tool: "talos_ls",
			args: map[string]any{
				"path":  "/var",
				"depth": 3,
			},
			want: `/var true 3
`,
		},
		{
			tool: "talos_ls",
			args: map[string]any{
				"path": "/many",
			},
			want: `... truncated at 1000 entries
`,
		},
		{
			tool: "talos_stats",
			args: map[string]any{},
			want: `ID
20 7 big
10 9 system/CONTAINERD
`,
		},
		{
			tool: "talos_stats",
			args: map[string]any{
				"namespace": "cri",
			},
			want: `k8s.io/CRI`,
		},
		{
			tool: "talos_images",
			args: map[string]any{},
			want: `CRI/NS_CRI sha256:abc size=5`,
		},
		{
			tool: "talos_images",
			args: map[string]any{
				"namespace": "system",
			},
			want: `CRI/NS_SYSTEM`,
		},
		{
			tool: "talos_images",
			args: map[string]any{
				"namespace": "inmem",
			},
			want: `CONTAINERD/NS_SYSTEM`,
		},
		{
			tool: "talos_images",
			args: map[string]any{
				"namespace": "taloscontainers",
			},
			want: `CONTAINERD/NS_TALOSCONTAINERS`,
		},
		{
			tool: "talos_statfs",
			args: map[string]any{
				"path": "/var",
			},
			want: `"size":"4"`,
		},
		{
			tool: "talos_read",
			args: map[string]any{
				"path": "/etc/os-release",
			},
			want: `contents of /etc/os-release`,
		},
		{
			tool: "talos_read",
			args: map[string]any{
				"path":      "/etc/os-release",
				"max_bytes": 8,
			},
			want: `contents
... truncated at 8 bytes
`,
		},
		{
			tool: "talos_read",
			args: map[string]any{
				"path": "/bin/\x00",
			},
			want: `error: not a text file`,
		},
		{
			tool: "talos_pcap",
			args: map[string]any{
				"interface":        "eth0",
				"duration_seconds": 1,
			},
			want: `len=60 10.0.0.1->10.0.0.2 ports 1234->443 flags=SYN Ethernet/IPv4/TCP
`,
		},
		{
			tool: "talos_pcap",
			args: map[string]any{
				"interface":        "api",
				"duration_seconds": 1,
			},
			want: `no packets captured
`,
		},
		{
			tool: "talos_pcap",
			args: map[string]any{
				"interface":   "api",
				"max_packets": 1,
				"bpf_filter":  "{ 0x6, 0, 0, 0x00040000 },\n",
			},
			want: `ports 1234->50000 flags=SYN`,
		},
		{
			tool: "talos_service_control",
			args: map[string]any{
				"service": "kubelet",
				"action":  "start",
			},
			want: `"resp":"start kubelet"`,
		},
		{
			tool: "talos_service_control",
			args: map[string]any{
				"service": "kubelet",
				"action":  "stop",
			},
			want: `"resp":"stop kubelet"`,
		},
		{
			tool: "talos_service_control",
			args: map[string]any{
				"service": "kubelet",
				"action":  "restart",
			},
			want: `"resp":"restart kubelet"`,
		},
		{
			tool: "talos_reboot",
			args: map[string]any{},
			want: `"actorId":"DEFAULT"`,
		},
		{
			tool: "talos_reboot",
			args: map[string]any{
				"mode": "powercycle",
			},
			want: `"actorId":"POWERCYCLE"`,
		},
		{
			tool: "talos_reboot",
			args: map[string]any{
				"mode": "force",
			},
			want: `"actorId":"FORCE"`,
		},
		{
			tool: "talos_etcd_defrag",
			args: map[string]any{},
			want: `defragmented
`,
		},
		{
			tool: "talos_etcd_alarm_disarm",
			args: map[string]any{},
			want: `"alarm":"NOSPACE"`,
		},
		{
			tool: "talos_image_pull",
			args: map[string]any{
				"image": "pause:3",
			},
			want: `pulled NS_CRI/pause:3
`,
		},
		{
			tool: "talos_image_pull",
			args: map[string]any{
				"image":     "pause:3",
				"namespace": "system",
			},
			want: `pulled NS_SYSTEM/pause:3
`,
		},
		{
			tool: "talos_image_pull",
			args: map[string]any{
				"image": "missing",
			},
			want: `error: the pull ended without an image name`,
		},
		{
			tool: "talos_apply_config",
			args: map[string]any{
				"config":  "a: b",
				"dry_run": true,
			},
			want: `warning: careful
a: b AUTO true 1m0s
`,
		},
		{
			tool: "talos_apply_config",
			args: map[string]any{
				"config":  "a: b",
				"dry_run": false,
				"mode":    "no-reboot",
			},
			want: `a: b NO_REBOOT false`,
		},
		{
			tool: "talos_apply_config",
			args: map[string]any{
				"config":              "a: b",
				"dry_run":             false,
				"mode":                "try",
				"try_timeout_seconds": 5,
			},
			want: `a: b TRY false 5s`,
		},
		{
			tool: "talos_upgrade",
			args: map[string]any{
				"image": "installer:v2",
			},
			want: `installing NS_SYSTEM/installer:v2
installed, reboot`,
		},
		{
			tool: "talos_upgrade",
			args: map[string]any{
				"image": "broken",
			},
			want: `installing NS_SYSTEM/broken
error: the installer failed with exit code 3
`,
		},
		{
			tool: "talos_rollback",
			args: map[string]any{},
			want: `rolled back, rebooting
`,
		},
	} {
		t.Run(tc.tool+"/"+tc.want, func(t *testing.T) {
			t.Parallel()

			args := map[string]any{"nodes": []string{"10.5.0.2"}}
			maps.Copy(args, tc.args)

			out, isErr := call(t, cs, tc.tool, args)
			// protojson randomizes the whitespace
			if isErr || !strings.Contains(strings.ReplaceAll(out, `", "`, `","`), tc.want) {
				t.Errorf("%s(%v) = %q (error %v), want %q", tc.tool, args, out, isErr, tc.want)
			}
		})
	}
}

func (fakeMachine) Logs(req *machine.LogsRequest, stream grpc.ServerStreamingServer[common.Data]) error {
	return stream.Send(&common.Data{Bytes: fmt.Appendf(nil, "%s %s %s %d", req.GetNamespace(), req.GetDriver(), req.GetId(), req.GetTailLines())})
}

func (fakeMachine) Containers(_ context.Context, req *machine.ContainersRequest) (*machine.ContainersResponse, error) {
	return &machine.ContainersResponse{Messages: []*machine.Container{{
		Containers: []*machine.ContainerInfo{{Id: req.GetNamespace() + "/" + req.GetDriver().String()}},
	}}}, nil
}

func (fakeMachine) ServiceList(context.Context, *emptypb.Empty) (*machine.ServiceListResponse, error) {
	return &machine.ServiceListResponse{Messages: []*machine.ServiceList{{Services: []*machine.ServiceInfo{{Id: "etcd"}}}}}, nil
}

func (fakeMachine) EtcdStatus(context.Context, *emptypb.Empty) (*machine.EtcdStatusResponse, error) {
	return &machine.EtcdStatusResponse{Messages: []*machine.EtcdStatus{{MemberStatus: &machine.EtcdMemberStatus{DbSize: 42}}}}, nil
}

func (fakeMachine) EtcdMemberList(context.Context, *machine.EtcdMemberListRequest) (*machine.EtcdMemberListResponse, error) {
	return &machine.EtcdMemberListResponse{Messages: []*machine.EtcdMembers{{Members: []*machine.EtcdMember{{Hostname: "cp-1"}}}}}, nil
}

func (fakeMachine) EtcdAlarmList(context.Context, *emptypb.Empty) (*machine.EtcdAlarmListResponse, error) {
	return &machine.EtcdAlarmListResponse{Messages: []*machine.EtcdAlarm{{
		MemberAlarms: []*machine.EtcdMemberAlarm{{Alarm: machine.EtcdMemberAlarm_NOSPACE}},
	}}}, nil
}

type fakeCluster struct {
	cluster.UnimplementedClusterServiceServer
}

// HealthCheck fails for a timeout of one second, and retries a denied check for a timeout of two seconds.
func (fakeCluster) HealthCheck(req *cluster.HealthCheckRequest, stream grpc.ServerStreamingServer[cluster.HealthCheckProgress]) error {
	timeout := req.GetWaitTimeout().AsDuration()

	if err := stream.Send(&cluster.HealthCheckProgress{Message: "waiting " + timeout.String()}); err != nil {
		return err
	}

	if timeout == 2*time.Second {
		if err := stream.Send(&cluster.HealthCheckProgress{Message: "waiting for nodes: " + status.Error(codes.PermissionDenied, "no").Error()}); err != nil {
			return err
		}

		<-stream.Context().Done()

		return stream.Context().Err()
	}

	if timeout == time.Second {
		return status.Error(codes.DeadlineExceeded, "etcd is not healthy")
	}

	return nil
}

func TestSingleNode(t *testing.T) {
	cs := connect(t, talos.Backends{Direct: single(fakeNode(t))})

	for _, tool := range []string{
		"talos_health",
		"talos_rollback",
		"talos_upgrade",
		"talos_etcd_alarm_disarm",
		"talos_etcd_defrag",
		"talos_reboot",
	} {
		if out, isErr := call(t, cs, tool, map[string]any{"nodes": []string{"a", "b"}}); !isErr || !strings.Contains(out, "maxItems") {
			t.Errorf("%s accepted two nodes: %q", tool, out)
		}
	}
}

func (fakeMachine) Events(_ *machine.EventsRequest, stream grpc.ServerStreamingServer[machine.Event]) error {
	payload, err := proto.Marshal(&machine.ServiceStateEvent{Service: "kubelet"})
	if err != nil {
		return err
	}

	id := binary.BigEndian.AppendUint32(nil, uint32(time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC).Unix()))
	id = append(id, make([]byte, 8)...)

	for _, ev := range []*machine.Event{
		{},
		{
			Id:      strings.ToLower(base32.HexEncoding.WithPadding(base32.NoPadding).EncodeToString(id)),
			ActorId: "me",
			Data:    &anypb.Any{TypeUrl: "talos/runtime/machine.ServiceStateEvent", Value: payload},
		},
	} {
		if err := stream.Send(ev); err != nil {
			return err
		}
	}

	// follow, as Talos does
	<-stream.Context().Done()

	return stream.Context().Err()
}

func (fakeMachine) Processes(context.Context, *emptypb.Empty) (*machine.ProcessesResponse, error) {
	return &machine.ProcessesResponse{Messages: []*machine.Process{{Processes: []*machine.ProcessInfo{
		{Pid: 1, CpuTime: 9, ResidentMemory: 100, Args: "init --flag"},
		{Pid: 2, CpuTime: 1, ResidentMemory: 200, Executable: "/bin/big"},
	}}}}, nil
}

func (fakeMachine) Netstat(_ context.Context, req *machine.NetstatRequest) (*machine.NetstatResponse, error) {
	return &machine.NetstatResponse{Messages: []*machine.Netstat{{Connectrecord: []*machine.ConnectRecord{{
		L4Proto: "tcp6", Localip: "::1", Localport: 50000, Remoteip: "::",
		State:   machine.ConnectRecord_LISTEN,
		Process: &machine.ConnectRecord_Process{Pid: 7, Name: "apid"},
		Netns:   fmt.Sprintf("%s-%v", req.GetFilter(), req.GetNetns().GetAllnetns()),
	}}}}}, nil
}

// DiskUsage returns the recursion depth as the size.
func (fakeMachine) DiskUsage(req *machine.DiskUsageRequest, stream grpc.ServerStreamingServer[machine.DiskUsageInfo]) error {
	return stream.Send(&machine.DiskUsageInfo{Name: fmt.Sprintf("%s %v", req.GetPaths()[0], req.GetAll()), Size: int64(req.GetRecursionDepth())})
}

func (fakeMachine) List(req *machine.ListRequest, stream grpc.ServerStreamingServer[machine.FileInfo]) error {
	count := 1
	if req.GetRoot() == "/many" {
		count = 1001
	}

	for range count {
		if err := stream.Send(&machine.FileInfo{
			Name: fmt.Sprintf("%s %v %d", req.GetRoot(), req.GetRecurse(), req.GetRecursionDepth()), Mode: 0o644, Size: 1,
		}); err != nil {
			return err
		}
	}

	return nil
}

func (fakeMachine) Stats(_ context.Context, req *machine.StatsRequest) (*machine.StatsResponse, error) {
	return &machine.StatsResponse{Messages: []*machine.Stats{{
		Stats: []*machine.Stat{
			{Id: req.GetNamespace() + "/" + req.GetDriver().String(), MemoryUsage: 10, CpuUsage: 9},
			{Id: "big", MemoryUsage: 20, CpuUsage: 7},
		},
	}}}, nil
}

type fakeImages struct {
	machine.UnimplementedImageServiceServer
}

func (fakeImages) List(req *machine.ImageServiceListRequest, stream grpc.ServerStreamingServer[machine.ImageServiceListResponse]) error {
	return stream.Send(&machine.ImageServiceListResponse{
		Name:   req.GetContainerd().GetDriver().String() + "/" + req.GetContainerd().GetNamespace().String(),
		Digest: "sha256:abc",
		Size:   5,
	})
}

type fakeStorage struct {
	machine.UnimplementedStorageServiceServer
}

// Statfs returns the length of the path as the size.
func (fakeStorage) Statfs(_ context.Context, req *machine.StorageServiceStatfsRequest) (*machine.StorageServiceStatfsResponse, error) {
	return &machine.StorageServiceStatfsResponse{Size: uint64(len(req.GetPath()))}, nil
}

func (fakeMachine) Read(req *machine.ReadRequest, stream grpc.ServerStreamingServer[common.Data]) error {
	return stream.Send(&common.Data{Bytes: []byte("contents of " + req.GetPath())})
}

// PacketCapture sends one TCP packet, to the Talos API port for the interface "api", and keeps capturing.
func (fakeMachine) PacketCapture(req *machine.PacketCaptureRequest, stream grpc.ServerStreamingServer[common.Data]) error {
	port := layers.TCPPort(443)
	if req.GetInterface() == "api" {
		port = 50000
	}

	packet := gopacket.NewSerializeBuffer()

	if err := gopacket.SerializeLayers(packet, gopacket.SerializeOptions{FixLengths: true},
		&layers.Ethernet{SrcMAC: make([]byte, 6), DstMAC: make([]byte, 6), EthernetType: layers.EthernetTypeIPv4},
		&layers.IPv4{Version: 4, Protocol: layers.IPProtocolTCP, SrcIP: net.IPv4(10, 0, 0, 1), DstIP: net.IPv4(10, 0, 0, 2)},
		&layers.TCP{SrcPort: 1234, DstPort: port, SYN: true},
	); err != nil {
		return err
	}

	var buf bytes.Buffer

	w := pcapgo.NewWriter(&buf)

	if err := w.WriteFileHeader(1500, layers.LinkTypeEthernet); err != nil {
		return err
	}

	data := packet.Bytes()

	if err := w.WritePacket(gopacket.CaptureInfo{CaptureLength: len(data), Length: len(data)}, data); err != nil {
		return err
	}

	if err := stream.Send(&common.Data{Bytes: buf.Bytes()}); err != nil {
		return err
	}

	<-stream.Context().Done()

	return stream.Context().Err()
}

func TestInvalidBPF(t *testing.T) {
	out, isErr := call(t, connect(t, talos.Backends{Direct: single(fakeNode(t))}), "talos_pcap",
		map[string]any{"nodes": []string{"a"}, "interface": "eth0", "bpf_filter": "tcp port 80"})
	if !isErr || !strings.Contains(out, "invalid BPF instruction") {
		t.Errorf("BPF expression accepted: %q", out)
	}
}

func (fakeMachine) ServiceStart(_ context.Context, req *machine.ServiceStartRequest) (*machine.ServiceStartResponse, error) {
	return &machine.ServiceStartResponse{Messages: []*machine.ServiceStart{{Resp: "start " + req.GetId()}}}, nil
}

func (fakeMachine) ServiceStop(_ context.Context, req *machine.ServiceStopRequest) (*machine.ServiceStopResponse, error) {
	return &machine.ServiceStopResponse{Messages: []*machine.ServiceStop{{Resp: "stop " + req.GetId()}}}, nil
}

func (fakeMachine) ServiceRestart(_ context.Context, req *machine.ServiceRestartRequest) (*machine.ServiceRestartResponse, error) {
	return &machine.ServiceRestartResponse{Messages: []*machine.ServiceRestart{{Resp: "restart " + req.GetId()}}}, nil
}

func (fakeMachine) Reboot(_ context.Context, req *machine.RebootRequest) (*machine.RebootResponse, error) {
	return &machine.RebootResponse{Messages: []*machine.Reboot{{ActorId: req.GetMode().String()}}}, nil
}

func (fakeMachine) EtcdDefragment(context.Context, *emptypb.Empty) (*machine.EtcdDefragmentResponse, error) {
	return &machine.EtcdDefragmentResponse{Messages: []*machine.EtcdDefragment{{}}}, nil
}

func (fakeMachine) EtcdAlarmDisarm(context.Context, *emptypb.Empty) (*machine.EtcdAlarmDisarmResponse, error) {
	return &machine.EtcdAlarmDisarmResponse{Messages: []*machine.EtcdAlarmDisarm{{
		MemberAlarms: []*machine.EtcdMemberAlarm{{Alarm: machine.EtcdMemberAlarm_NOSPACE}},
	}}}, nil
}

// Pull ends without a name for the image "missing".
func (fakeImages) Pull(req *machine.ImageServicePullRequest, stream grpc.ServerStreamingServer[machine.ImageServicePullResponse]) error {
	if err := stream.Send(&machine.ImageServicePullResponse{Response: &machine.ImageServicePullResponse_PullProgress{}}); err != nil {
		return err
	}

	if req.GetImageRef() == "missing" {
		return nil
	}

	return stream.Send(&machine.ImageServicePullResponse{
		Response: &machine.ImageServicePullResponse_Name{Name: req.GetContainerd().GetNamespace().String() + "/" + req.GetImageRef()},
	})
}

func (fakeMachine) ApplyConfiguration(_ context.Context, req *machine.ApplyConfigurationRequest) (*machine.ApplyConfigurationResponse, error) {
	return &machine.ApplyConfigurationResponse{Messages: []*machine.ApplyConfiguration{{
		Warnings:    []string{"careful"},
		ModeDetails: fmt.Sprintf("%s %s %v %s", req.GetData(), req.GetMode(), req.GetDryRun(), req.GetTryModeTimeout().AsDuration()),
	}}}, nil
}

// TestDirectOnly checks that tools which Omni does not proxy reject a cluster.
func TestDirectOnly(t *testing.T) {
	cs := connect(t, talos.Backends{Direct: single(fakeNode(t))})

	for tool, args := range map[string]map[string]any{
		"talos_apply_config": {
			"config":  "a: b",
			"dry_run": true,
		},
		"talos_rollback": {},
		"talos_upgrade": {
			"image": "installer:v2",
		},
	} {
		args["nodes"] = []string{"a"}
		args["cluster"] = "dev"

		if out, isErr := call(t, cs, tool, args); !isErr || !strings.Contains(out, "cluster") {
			t.Errorf("%s accepted a cluster: %q", tool, out)
		}
	}
}

type fakeLifecycle struct {
	machine.UnimplementedLifecycleServiceServer
}

// Upgrade fails for the image "broken".
func (fakeLifecycle) Upgrade(req *machine.LifecycleServiceUpgradeRequest, stream grpc.ServerStreamingServer[machine.LifecycleServiceUpgradeResponse]) error {
	image := req.GetSource().GetImageName()

	var exitCode int32

	if strings.HasSuffix(image, "broken") {
		exitCode = 3
	}

	if err := stream.Send(&machine.LifecycleServiceUpgradeResponse{Progress: &machine.LifecycleServiceInstallProgress{
		Response: &machine.LifecycleServiceInstallProgress_Message{Message: "installing " + image},
	}}); err != nil {
		return err
	}

	return stream.Send(&machine.LifecycleServiceUpgradeResponse{Progress: &machine.LifecycleServiceInstallProgress{
		Response: &machine.LifecycleServiceInstallProgress_ExitCode{ExitCode: exitCode},
	}})
}

func (fakeMachine) Rollback(context.Context, *machine.RollbackRequest) (*machine.RollbackResponse, error) {
	return &machine.RollbackResponse{Messages: []*machine.Rollback{{}}}, nil
}
