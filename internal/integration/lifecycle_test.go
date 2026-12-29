// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	yaml "go.yaml.in/yaml/v4"
)

// testLifecycle covers the tools which Omni does not allow, as they require os:admin.
func testLifecycle(t *testing.T, s *server, target map[string]any, talosVersion string) {
	t.Run("talos_apply_config", func(t *testing.T) {
		testApplyConfig(t, s, target)
	})

	// the same version with another kernel argument, which tells the two installations apart
	const kernelArg = "mcp.e2e=1"

	upgraded := t.Run("talos_upgrade", func(t *testing.T) {
		factory := startServer(t, nil, policyArgs(t, "rules:\n  - tools: [\"factory_*\"]\n    action: allow\n")...)

		created := factory.mustCall(t, "factory_schematic_create", map[string]any{
			"schematic": "customization:\n  extraKernelArgs:\n    - " + kernelArg + "\n",
		})

		id, _, _ := strings.Cut(strings.TrimPrefix(created, "id: "), "\n")

		args := maps.Clone(target)
		args["image"] = "factory.talos.dev/metal-installer/" + id + ":" + talosVersion

		if out := s.mustCall(t, "talos_upgrade", args); !strings.Contains(out, "\ninstalled, reboot") {
			t.Fatalf("unexpected talos_upgrade output: %s", out)
		}

		if cmdline := s.readFile(t, target, "/proc/cmdline"); strings.Contains(cmdline, kernelArg) {
			t.Fatalf("the upgrade is active before the reboot: %s", cmdline)
		}

		testReboot(t, s, target, "talos_reboot", `"actorId":"`)
		s.waitHealthy(t, target)

		if cmdline := s.readFile(t, target, "/proc/cmdline"); !strings.Contains(cmdline, kernelArg) {
			t.Fatalf("the upgrade is not active after the reboot: %s", cmdline)
		}
	})

	t.Run("talos_rollback", func(t *testing.T) {
		if !upgraded {
			t.Skip("nothing to roll back")
		}

		testReboot(t, s, target, "talos_rollback", "\nrolled back, rebooting\n")
		s.waitHealthy(t, target)

		if cmdline := s.readFile(t, target, "/proc/cmdline"); strings.Contains(cmdline, kernelArg) {
			t.Fatalf("the upgrade is still active after the rollback: %s", cmdline)
		}
	})
}

// testApplyConfig adds a static host to the machine configuration and looks for it in /etc/hosts.
func testApplyConfig(t *testing.T, s *server, target map[string]any) {
	const host = "mcp-e2e.example.org"

	args := maps.Clone(target)
	args["type"] = "machineconfig"
	args["id"] = "v1alpha1"

	_, out, _ := strings.Cut(s.mustCall(t, "talos_get", args), "\n")

	var current struct {
		Spec string `yaml:"spec"`
	}

	if err := yaml.Unmarshal([]byte(out), &current); err != nil || current.Spec == "" {
		// the output holds secrets
		t.Fatalf("no machine configuration in the talos_get output: %v", err)
	}

	args = maps.Clone(target)
	args["config"] = strings.TrimSuffix(current.Spec, "\n") +
		"\n---\napiVersion: v1alpha1\nkind: StaticHostConfig\nname: 192.0.2.1\nhostnames:\n  - " + host + "\n"
	args["dry_run"] = true

	if out := s.mustCall(t, "talos_apply_config", args); !strings.Contains(out, "Dry run summary:") || !strings.Contains(out, host) {
		t.Fatal("the dry run does not show the change")
	}

	if hosts := s.readFile(t, target, "/etc/hosts"); strings.Contains(hosts, host) {
		t.Fatalf("the dry run applied the change: %s", hosts)
	}

	args["dry_run"] = false

	if out := s.mustCall(t, "talos_apply_config", args); !strings.Contains(out, "Applied configuration without a reboot") {
		t.Fatalf("unexpected talos_apply_config output: %s", out)
	}

	eventually(t, time.Minute, func() error {
		if hosts := s.readFile(t, target, "/etc/hosts"); !strings.Contains(hosts, host) {
			return fmt.Errorf("%s is not in /etc/hosts: %s", host, hosts)
		}

		return nil
	})
}

func (s *server) readFile(t *testing.T, target map[string]any, path string) string {
	t.Helper()

	args := maps.Clone(target)
	args["path"] = path

	return s.mustCall(t, "talos_read", args)
}

// waitHealthy waits for the cluster to recover from a reboot.
func (s *server) waitHealthy(t *testing.T, target map[string]any) {
	t.Helper()

	eventually(t, 10*time.Minute, func() error {
		// longer than the default timeout of talos_health
		ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
		defer cancel()

		out, err := s.call(ctx, "talos_health", target)
		if err != nil {
			return err
		}

		if !strings.HasSuffix(out, "\nhealthy\n") {
			return errors.New(out)
		}

		return nil
	})
}
