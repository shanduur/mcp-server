// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration

// Package integration_test runs the siderolabs-mcp-server binary over stdio against real Talos machines,
// with or without a throwaway Omni, see hack/test/e2e-qemu.sh.
package integration_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	yaml "go.yaml.in/yaml/v4"
)

const (
	clusterName  = "mcp-e2e"
	readyTimeout = 20 * time.Minute
)

type server struct {
	session *mcp.ClientSession
}

// startServer runs the server binary with the given args and extra environment.
func startServer(t *testing.T, env []string, args ...string) *server {
	t.Helper()

	bin := os.Getenv("E2E_SERVER_BINARY")
	if bin == "" {
		t.Fatal("E2E_SERVER_BINARY is not set")
	}

	cmd := exec.Command(bin, args...)
	// no talosconfig unless the test provides one
	cmd.Env = append(os.Environ(), "HOME="+t.TempDir(), "TALOSCONFIG="+filepath.Join(t.TempDir(), "none"))
	cmd.Env = append(cmd.Env, env...)
	cmd.Stderr = os.Stderr

	client := mcp.NewClient(&mcp.Implementation{Name: "e2e", Version: "0"}, nil)

	session, err := client.Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("failed to connect to server: %v", err)
	}

	t.Cleanup(func() { session.Close() }) //nolint:errcheck

	return &server{session: session}
}

// bearer adds a bearer token to requests.
type bearer struct {
	next  http.RoundTripper
	token string
}

func (b bearer) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+b.token)

	return b.next.RoundTrip(req)
}

// startHTTPServer runs `serve` on a free loopback port with the token and returns a connected client and the endpoint.
func startHTTPServer(t *testing.T, token string, args ...string) (*server, string) {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	addr := l.Addr().String()
	l.Close() //nolint:errcheck

	cmd := exec.Command(os.Getenv("E2E_SERVER_BINARY"), append([]string{"serve", "--listen", addr}, args...)...)
	cmd.Env = append(os.Environ(), "HOME="+t.TempDir(), "TALOSCONFIG="+filepath.Join(t.TempDir(), "none"), "MCP_AUTH_TOKEN="+token)
	cmd.Stderr = os.Stderr

	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		cmd.Process.Signal(os.Interrupt) //nolint:errcheck
		cmd.Wait()                       //nolint:errcheck
	})

	endpoint := "http://" + addr + "/mcp"
	client := mcp.NewClient(&mcp.Implementation{Name: "e2e", Version: "0"}, nil)

	var session *mcp.ClientSession

	eventually(t, 30*time.Second, func() error {
		session, err = client.Connect(t.Context(), &mcp.StreamableClientTransport{
			Endpoint:   endpoint,
			HTTPClient: &http.Client{Transport: bearer{next: http.DefaultTransport, token: token}},
		}, nil)

		return err
	})

	t.Cleanup(func() { session.Close() }) //nolint:errcheck

	return &server{session: session}, endpoint
}

// policyArgs writes a policy file and returns the server args using it.
func policyArgs(t *testing.T, policy string) []string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "policy.yaml")
	if err := os.WriteFile(path, []byte(policy), 0o600); err != nil {
		t.Fatal(err)
	}

	return []string{"--policy", path}
}

func (s *server) tools(t *testing.T) []string {
	t.Helper()

	list, err := s.session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(list.Tools))
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}

	slices.Sort(names)

	return names
}

func (s *server) call(ctx context.Context, name string, args map[string]any) (string, error) {
	res, err := s.session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return "", err
	}

	var sb strings.Builder

	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}

	if res.IsError {
		return "", errors.New(sb.String())
	}

	return sb.String(), nil
}

// mustCall calls a tool, failing the test on error. Talos tools report per-node errors inline.
func (s *server) mustCall(t *testing.T, name string, args map[string]any) string {
	t.Helper()

	out, err := s.call(t.Context(), name, args)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	if strings.HasPrefix(name, "talos_") && strings.Contains(out, "\nerror: ") {
		t.Fatalf("%s: node error:\n%s", name, out)
	}

	return out
}

type res struct {
	Metadata struct {
		ID string `yaml:"id"`
	} `yaml:"metadata"`
	Spec map[string]any `yaml:"spec"`
}

func decode(t *testing.T, out string) []res {
	t.Helper()

	var items []res

	dec := yaml.NewDecoder(strings.NewReader(out))

	for {
		var r res

		if err := dec.Decode(&r); errors.Is(err, io.EOF) {
			return items
		} else if err != nil {
			t.Fatalf("failed to decode %q: %v", out, err)
		}

		items = append(items, r)
	}
}

// eventually polls fn until it returns nil or the timeout expires.
func eventually(t *testing.T, timeout time.Duration, fn func() error) {
	t.Helper()

	deadline := time.Now().Add(timeout)

	for {
		err := fn()
		if err == nil {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s: %v", timeout, err)
		}

		time.Sleep(5 * time.Second)
	}
}

func withOmni() bool {
	return os.Getenv("OMNI_ENDPOINT") != ""
}

func requireOmni(t *testing.T) {
	t.Helper()

	if !withOmni() {
		t.Skip("requires Omni")
	}
}

func TestE2E(t *testing.T) {
	talosVersion := os.Getenv("E2E_TALOS_VERSION")

	machineCount, err := strconv.Atoi(os.Getenv("E2E_MACHINE_COUNT"))
	if err != nil || machineCount < 1 {
		t.Fatalf("invalid E2E_MACHINE_COUNT: %v", err)
	}

	s := startServer(t, nil, policyArgs(t, "rules:\n  - tools: [\"*\"]\n    action: allow\n")...)

	t.Run("factory", func(t *testing.T) {
		versions := s.mustCall(t, "factory_versions", map[string]any{})
		if !strings.Contains(versions, `"`+talosVersion+`"`) {
			t.Fatalf("%s not in versions: %s", talosVersion, versions)
		}

		ext := s.mustCall(t, "factory_extensions", map[string]any{"talos_version": talosVersion})
		if !strings.Contains(ext, "siderolabs/qemu-guest-agent") {
			t.Fatalf("qemu-guest-agent extension not listed: %s", ext)
		}

		created := s.mustCall(t, "factory_schematic_create", map[string]any{
			"schematic": "customization:\n  extraKernelArgs:\n    - mcp.e2e=1\n",
		})

		id, _, _ := strings.Cut(strings.TrimPrefix(created, "id: "), "\n")

		got := s.mustCall(t, "factory_schematic_get", map[string]any{"id": id})
		if !strings.Contains(got, "mcp.e2e=1") {
			t.Fatalf("unexpected schematic %s: %s", id, got)
		}
	})

	var machines []string

	if !withOmni() {
		machines = []string{os.Getenv("E2E_NODE")}
	}

	t.Run("machines", func(t *testing.T) {
		requireOmni(t)

		eventually(t, 10*time.Minute, func() error {
			machines = nil

			out, err := s.call(t.Context(), "omni_get", map[string]any{"type": "machinestatus"})
			if err != nil {
				return err
			}

			for _, m := range decode(t, out) {
				if m.Spec["connected"] == true {
					machines = append(machines, m.Metadata.ID)
				}
			}

			if len(machines) < machineCount {
				return fmt.Errorf("%d/%d machines connected", len(machines), machineCount)
			}

			return nil
		})
	})

	if len(machines) == 0 {
		t.FailNow()
	}

	var tmpl string

	if withOmni() {
		tmpl = s.clusterTemplate(t, talosVersion, machines[0])
	}

	t.Run("template-dry-run", func(t *testing.T) {
		requireOmni(t)

		out := s.mustCall(t, "omni_template_sync", map[string]any{"template": tmpl, "dry_run": true})
		if !strings.Contains(out, clusterName) {
			t.Fatalf("dry run did not report the cluster: %s", out)
		}

		if _, err := s.call(t.Context(), "omni_get", map[string]any{"type": "cluster", "id": clusterName}); err == nil {
			t.Fatal("dry run created the cluster")
		}
	})

	t.Run("template-sync", func(t *testing.T) {
		requireOmni(t)

		s.mustCall(t, "omni_template_sync", map[string]any{"template": tmpl, "dry_run": false})

		eventually(t, readyTimeout, func() error {
			out, err := s.call(t.Context(), "omni_get", map[string]any{"type": "clusterstatus", "id": clusterName})
			if err != nil {
				return err
			}

			if items := decode(t, out); len(items) != 1 || items[0].Spec["ready"] != true || items[0].Spec["kubernetesapiready"] != true {
				return fmt.Errorf("cluster not ready: %s", out)
			}

			return nil
		})
	})

	if t.Failed() {
		t.FailNow()
	}

	talosconfig, configDir := os.Getenv("E2E_TALOSCONFIG"), t.TempDir()

	t.Run("configs", func(t *testing.T) {
		requireOmni(t)

		config := s.mustCall(t, "omni_talosconfig", map[string]any{"cluster": clusterName})
		if !strings.Contains(config, "contexts:") {
			t.Fatalf("unexpected talosconfig: %s", config)
		}

		kubeconfig := s.mustCall(t, "omni_kubeconfig", map[string]any{"cluster": clusterName, "ttl": "10m"})
		if !strings.Contains(kubeconfig, "clusters:") || !strings.Contains(kubeconfig, "token:") {
			t.Fatalf("unexpected kubeconfig: %s", kubeconfig)
		}

		talosconfig = filepath.Join(configDir, "talosconfig")
		if err := os.WriteFile(talosconfig, []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
	})

	target := map[string]any{"cluster": clusterName, "nodes": machines[:1]}

	health := `\nhealthy\n$`

	// Omni does not grant the os:admin role, its talosconfig goes through it as well
	if withOmni() {
		health = `\nstopped: the checks require the os:admin role`
	}

	t.Run("talos-via-omni", func(t *testing.T) {
		requireOmni(t)

		testTalosTools(t, s, target, talosVersion, health)
	})

	t.Run("talos-contexts", func(t *testing.T) {
		second := os.Getenv("E2E_SECOND_CONTEXT")
		if second == "" {
			t.Skip("requires a second Talos cluster")
		}

		testContexts(t, talosconfig, second, machines[0], os.Getenv("E2E_SECOND_NODE"), talosVersion)
	})

	t.Run("talos-direct", func(t *testing.T) {
		if talosconfig == "" {
			t.Skip("no talosconfig")
		}

		// an Omni-issued talosconfig authenticates with OMNI_SERVICE_ACCOUNT_KEY from the environment;
		// the policy only allows direct Talos access
		direct := startServer(t, []string{"TALOSCONFIG=" + talosconfig}, policyArgs(t, `
rules:
  - tools: ["talos_*"]
    when: "!has(args.cluster)"
    action: allow
`)...)

		if tools := direct.tools(t); !slices.Equal(tools, []string{
			"talos_apply_config", "talos_containers", "talos_dmesg", "talos_du", "talos_etcd", "talos_etcd_alarm_disarm", "talos_etcd_defrag", "talos_events", "talos_get",
			"talos_health", "talos_image_pull", "talos_images", "talos_logs", "talos_ls", "talos_netstat", "talos_pcap", "talos_processes", "talos_read",
			"talos_reboot", "talos_rollback", "talos_service_control", "talos_services", "talos_statfs", "talos_stats", "talos_upgrade", "talos_version",
		}) {
			t.Fatalf("unexpected tools: %v", tools)
		}

		node := map[string]any{"nodes": machines[:1]}

		testTalosTools(t, direct, node, talosVersion, health)

		if !withOmni() {
			testLifecycle(t, direct, node, talosVersion)

			return
		}

		// this talosconfig goes through Omni, which manages these operations itself and does not grant os:admin for them
		for _, tc := range []struct {
			args map[string]any
			tool string
		}{
			{
				tool: "talos_apply_config",
				args: map[string]any{
					"nodes":   machines[:1],
					"config":  "machine: {}",
					"dry_run": true,
				},
			},
			{
				tool: "talos_rollback",
				args: map[string]any{
					"nodes": machines[:1],
				},
			},
			// not an installer, so that nothing is installed if the call gets through
			{
				tool: "talos_upgrade",
				args: map[string]any{
					"nodes": machines[:1],
					"image": "registry.k8s.io/pause:3.10",
				},
			},
		} {
			t.Run(tc.tool, func(t *testing.T) {
				out, err := direct.call(t.Context(), tc.tool, tc.args)
				if err != nil {
					t.Fatal(err)
				}

				if !strings.Contains(out, "\nerror: rpc error: code = PermissionDenied") {
					t.Fatalf("%s was not denied: %s", tc.tool, out)
				}
			})
		}

		for tool, args := range map[string]map[string]any{
			"talos_version": target,
			"omni_get": {
				"type": "cluster",
			},
		} {
			if _, err := direct.call(t.Context(), tool, args); err == nil || !strings.Contains(err.Error(), "denied by policy") {
				t.Fatalf("%s: expected policy denial, got %v", tool, err)
			}
		}
	})

	t.Run("serve", func(t *testing.T) {
		requireOmni(t)

		s, endpoint := startHTTPServer(t, "e2e-token")

		resp, err := http.Post(endpoint, "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)) //nolint:noctx
		if err != nil {
			t.Fatal(err)
		}

		resp.Body.Close() //nolint:errcheck

		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("unauthenticated request: got %s, want 401", resp.Status)
		}

		if out := s.mustCall(t, "omni_get", map[string]any{"type": "cluster", "id": clusterName}); !strings.Contains(out, clusterName) {
			t.Fatalf("unexpected omni_get output: %s", out)
		}

		// default policy applies over HTTP as well
		if _, err := s.call(t.Context(), "omni_kubeconfig", map[string]any{"cluster": clusterName}); err == nil || !strings.Contains(err.Error(), "denied by policy") {
			t.Fatalf("expected policy denial, got %v", err)
		}
	})

	t.Run("default-policy", func(t *testing.T) {
		requireOmni(t)

		def := startServer(t, nil)

		visible := def.tools(t)

		for _, tool := range []string{
			"omni_kubeconfig", "talos_pcap",
			"talos_etcd_alarm_disarm", "talos_etcd_defrag", "talos_image_pull", "talos_reboot", "talos_service_control",
			"talos_apply_config", "talos_rollback", "talos_upgrade",
		} {
			if slices.Contains(visible, tool) {
				t.Fatalf("%s must be hidden by the default policy", tool)
			}
		}

		def.mustCall(t, "omni_get", map[string]any{"type": "cluster", "id": clusterName})
		def.mustCall(t, "omni_template_sync", map[string]any{"template": tmpl, "dry_run": true})

		for tool, args := range map[string]map[string]any{
			"omni_template_sync": {
				"template": tmpl,
				"dry_run":  false,
			},
			"omni_kubeconfig": {
				"cluster": clusterName,
			},
		} {
			if _, err := def.call(t.Context(), tool, args); err == nil || !strings.Contains(err.Error(), "denied by policy") {
				t.Fatalf("%s: expected policy denial, got %v", tool, err)
			}
		}
	})

	// last, as it takes down the only control plane node; without Omni, testLifecycle covers it
	t.Run("reboot", func(t *testing.T) {
		requireOmni(t)

		testReboot(t, s, target, "talos_reboot", `"actorId":"`)
	})
}

// testContexts lets the agent choose between two talosconfig contexts, the second one being read-only by policy.
func testContexts(t *testing.T, talosconfig, second, firstNode, secondNode, talosVersion string) {
	const reason = "this context is read-only"

	args := policyArgs(t, fmt.Sprintf(`
rules:
  - tools: ["talos_*"]
    when: has(args.context) && args.context == %q
    action: allow
  - tools: [talos_version]
    action: allow
  - tools: ["talos_*"]
    action: deny
    reason: %s
`, clusterName, reason))

	s := startServer(t, []string{"TALOSCONFIG=" + talosconfig}, append(args, "--talos-context", clusterName, "--talos-context", second)...)

	instructions := s.session.InitializeResult().Instructions
	for _, want := range []string{"- " + clusterName + ": endpoints ", "- " + second + ": endpoints "} {
		if !strings.Contains(instructions, want) {
			t.Fatalf("%q is not in the instructions: %s", want, instructions)
		}
	}

	first := map[string]any{"context": clusterName, "nodes": []string{firstNode}}
	other := map[string]any{"context": second, "nodes": []string{secondNode}}

	// the clusters have different CAs, so only the right context gets an answer
	for _, target := range []map[string]any{first, other} {
		// nothing has waited for the second cluster yet
		eventually(t, 10*time.Minute, func() error {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()

			out, err := s.call(ctx, "talos_version", target)
			if err != nil {
				return err
			}

			if !strings.Contains(out, talosVersion) {
				return fmt.Errorf("unexpected talos_version output for %v: %s", target, out)
			}

			return nil
		})
	}

	restart := map[string]any{"service": "kubelet", "action": "restart"}
	maps.Copy(first, restart)
	maps.Copy(other, restart)

	if out := s.mustCall(t, "talos_service_control", first); !strings.Contains(out, "restarted") {
		t.Fatalf("unexpected talos_service_control output: %s", out)
	}

	if _, err := s.call(t.Context(), "talos_service_control", other); err == nil || !strings.Contains(err.Error(), reason) {
		t.Fatalf("expected policy denial, got %v", err)
	}

	if _, err := s.call(t.Context(), "talos_version", map[string]any{"nodes": []string{firstNode}}); err == nil || !strings.Contains(err.Error(), "context must be one of") {
		t.Fatalf("expected an error without a context, got %v", err)
	}
}

// testReboot calls a tool which reboots the target node and waits for the node to come back with another boot ID.
func testReboot(t *testing.T, s *server, target map[string]any, tool, want string) {
	bootID := func() (string, error) {
		// requests to a node which is going down may hang
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()

		args := maps.Clone(target)
		args["path"] = "/proc/sys/kernel/random/boot_id"

		out, err := s.call(ctx, "talos_read", args)
		if err != nil {
			return "", err
		}

		id := regexp.MustCompile(`(?m)^[0-9a-f-]{36}$`).FindString(out)
		if id == "" {
			return "", fmt.Errorf("no boot ID: %s", out)
		}

		return id, nil
	}

	before, err := bootID()
	if err != nil {
		t.Fatal(err)
	}

	if out := s.mustCall(t, tool, target); !strings.Contains(out, want) {
		t.Fatalf("unexpected %s output: %s", tool, out)
	}

	eventually(t, 10*time.Minute, func() error {
		after, err := bootID()
		if err != nil {
			return err
		}

		if after == before {
			return errors.New("node has not rebooted yet")
		}

		return nil
	})
}

// testTalosTools calls the tools which work with and without Omni; health is the expected output of talos_health.
func testTalosTools(t *testing.T, s *server, target map[string]any, talosVersion, health string) {
	with := func(extra map[string]any) map[string]any {
		args := maps.Clone(target)
		maps.Copy(args, extra)

		return args
	}

	check := func(t *testing.T, tool string, extra map[string]any, want string) string {
		t.Helper()

		out := s.mustCall(t, tool, with(extra))

		// errors of a node are part of the output
		if strings.Contains(out, "\nerror: ") || !regexp.MustCompile(want).MatchString(out) {
			t.Fatalf("%s %v failed or does not match %q: %s", tool, extra, want, out)
		}

		return out
	}

	// a line after the one naming the node
	const anyLine = `\n.+`

	for _, tc := range []struct {
		args map[string]any
		tool string
		want string
	}{
		{
			tool: "talos_version",
			want: regexp.QuoteMeta(talosVersion),
		},
		{
			tool: "talos_get",
			args: map[string]any{
				"type": "members",
			},
			want: `Members\.cluster\.talos\.dev`,
		},
		{
			tool: "talos_get",
			args: map[string]any{
				"type": "service",
				"id":   "etcd",
			},
			want: `running: true`,
		},
		{
			tool: "talos_logs",
			args: map[string]any{
				"service":    "etcd",
				"tail_lines": 10,
			},
			want: anyLine,
		},
		{
			tool: "talos_dmesg",
			args: map[string]any{
				"tail_lines": 10,
			},
			want: anyLine,
		},
		{
			tool: "talos_du",
			args: map[string]any{
				"path":  "/var/log",
				"depth": 0,
			},
			want: `\n[1-9]\d* /var/log\n$`,
		},
		// protojson leaves out zero values
		{
			tool: "talos_statfs",
			args: map[string]any{
				"path": "/var",
			},
			want: `"size":`,
		},
		{
			tool: "talos_read",
			args: map[string]any{
				"path": "/etc/os-release",
			},
			want: `ID=talos`,
		},
		{
			tool: "talos_containers",
			want: `"id":"apid"`,
		},
		{
			tool: "talos_services",
			want: `"id":"etcd"`,
		},
		{
			tool: "talos_etcd",
			want: `"dbSize":"[1-9]`,
		},
		{
			tool: "talos_etcd",
			args: map[string]any{
				"query": "members",
			},
			want: `"hostname":"[^"]`,
		},
		{
			tool: "talos_etcd",
			args: map[string]any{
				"query": "alarms",
			},
			want: `"messages":`,
		},
		{
			tool: "talos_events",
			want: `(?m)^\d{4}-\d\d-\d\dT\S+Z machine\.\w+Event `,
		},
		{
			tool: "talos_images",
			want: `/kube-apiserver:v\S+ sha256:`,
		},
		{
			tool: "talos_netstat",
			args: map[string]any{
				"filter": "listening",
			},
			want: `:50000 \S+ LISTEN [1-9]\d*/`,
		},
		{
			tool: "talos_processes",
			want: `kube-apiserver`,
		},
		{
			tool: "talos_stats",
			args: map[string]any{
				"namespace": "cri",
			},
			want: `(?m)^[1-9]\d* [1-9]\d* kube-system/kube-apiserver-`,
		},
		// control plane components talk to each other over the loopback interface
		{
			tool: "talos_pcap",
			args: map[string]any{
				"interface":   "lo",
				"max_packets": 10,
			},
			want: `(?m)^\S+Z len=[1-9]\d* \S+->\S+ ports \d+->\d+ flags=[A-Z,]+ Ethernet/IPv[46]/TCP`,
		},
		// the filter drops every packet
		{
			tool: "talos_pcap",
			args: map[string]any{
				"interface":        "lo",
				"duration_seconds": 1,
				"bpf_filter":       "{ 0x6, 0, 0, 0x00000000 },",
			},
			want: `\nno packets captured\n$`,
		},
		{
			tool: "talos_health",
			want: health,
		},
		{
			tool: "talos_etcd_defrag",
			want: `\ndefragmented\n$`,
		},
		{
			tool: "talos_etcd_alarm_disarm",
			want: `"messages":`,
		},
		// Talos may report the digest in place of the tag
		{
			tool: "talos_image_pull",
			args: map[string]any{
				"image": "registry.k8s.io/pause:3.10",
			},
			want: `\npulled registry\.k8s\.io/pause(:3\.10|@sha256:[0-9a-f]{64})\n$`,
		},
		{
			tool: "talos_service_control",
			args: map[string]any{
				"service": "kubelet",
				"action":  "restart",
			},
			want: `Service \\"kubelet\\" restarted`,
		},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			check(t, tc.tool, tc.args, tc.want)
		})
	}

	// talos_logs takes the kube-apiserver container as found by other tools
	for _, tc := range []struct {
		args map[string]any
		tool string
		find string
		id   string
	}{
		{
			// the kubelet links container logs as <pod>_<namespace>_<container>-<ID>.log
			tool: "talos_ls",
			args: map[string]any{
				"path": "/var/log/containers",
			},
			find: `/(kube-apiserver-[^_/\s]+)_kube-system_kube-apiserver-`,
			id:   "kube-system/%s:kube-apiserver",
		},
		{
			tool: "talos_containers",
			args: map[string]any{
				"namespace": "cri",
			},
			find: `"id":"(kube-system/kube-apiserver-[^":]+:kube-apiserver:[^"]+)"`,
			id:   "%s",
		},
	} {
		t.Run("talos_logs from "+tc.tool, func(t *testing.T) {
			out := check(t, tc.tool, tc.args, tc.find)
			id := fmt.Sprintf(tc.id, regexp.MustCompile(tc.find).FindStringSubmatch(out)[1])

			check(t, "talos_logs", map[string]any{
				"namespace":  "cri",
				"service":    id,
				"tail_lines": 10,
			}, anyLine)
		})
	}
}

func (s *server) clusterTemplate(t *testing.T, talosVersion, machine string) string {
	t.Helper()

	items := decode(t, s.mustCall(t, "omni_get", map[string]any{"type": "talosversion", "id": strings.TrimPrefix(talosVersion, "v")}))
	if len(items) != 1 {
		t.Fatalf("Talos version %s not known to Omni", talosVersion)
	}

	k8s, _ := items[0].Spec["compatiblekubernetesversions"].([]any)
	if len(k8s) == 0 {
		t.Fatalf("no compatible Kubernetes versions for %s", talosVersion)
	}

	return fmt.Sprintf(`kind: Cluster
name: %s
kubernetes:
  version: v%s
talos:
  version: %s
---
kind: ControlPlane
machines:
  - %s
`, clusterName, k8s[len(k8s)-1], talosVersion, machine)
}
