# siderolabs-mcp-server

[MCP](https://modelcontextprotocol.io) server exposing Sidero Labs products ([Omni](https://github.com/siderolabs/omni), [Talos](https://github.com/siderolabs/talos), [Image Factory](https://github.com/siderolabs/image-factory)) to agents over stdio or HTTP.

## Backends

| Backend | Enabled when |
| ------- | ------------ |
| Omni | `OMNI_ENDPOINT` and `OMNI_SERVICE_ACCOUNT_KEY` set |
| Talos (direct) | usable talosconfig (`TALOSCONFIG` or `~/.talos/config`; `--talos-context` picks a context, repeat it to [let the agent choose](#choosing-a-cluster)) |
| Image Factory | always (`--image-factory-url`, default `https://factory.talos.dev`; `IMAGE_FACTORY_TOKEN` is sent as a bearer token if set) |
| Image Factory Enterprise | the factory identifies itself as Image Factory Enterprise at startup |

What an agent may actually call is decided by the [policy](#policy).

## Tools

| Tool | Description |
| ---- | ----------- |
| `omni_get` | Get/list any Omni COSI resource as YAML (like `omnictl get`) |
| `omni_talosconfig` | Cluster talosconfig |
| `omni_kubeconfig` | Service-account kubeconfig for a cluster |
| `omni_template_sync` | Apply a cluster template, with dry-run (like `omnictl cluster template sync`) |
| `talos_get` | Get/list Talos COSI resources (like `talosctl get`) |
| `talos_logs` | Service and container logs (like `talosctl logs`) |
| `talos_dmesg` | Kernel log (like `talosctl dmesg`) |
| `talos_version` | Talos version (like `talosctl version`) |
| `talos_containers` | Containers of Talos services or Kubernetes pods (like `talosctl containers`) |
| `talos_services` | Service state, health and recent events (like `talosctl services`) |
| `talos_etcd` | etcd status, members and alarms (like `talosctl etcd status`) |
| `talos_health` | Health of the whole cluster, requires `os:admin`, does not work through Omni (like `talosctl health`) |
| `talos_events` | Recent runtime events (like `talosctl events`) |
| `talos_processes` | Processes using most memory or CPU (like `talosctl processes`) |
| `talos_netstat` | Sockets and their processes (like `talosctl netstat`) |
| `talos_du` | Disk usage of a path (like `talosctl usage`) |
| `talos_ls` | Directory listing (like `talosctl list`) |
| `talos_stats` | Container memory and CPU usage (like `talosctl stats`) |
| `talos_images` | Container images stored on the node (like `talosctl image list`) |
| `talos_statfs` | Filesystem size, usage and inodes of a path (like `df`) |
| `talos_read` | File contents, requires `os:admin` (like `talosctl read`) |
| `talos_pcap` | Summary of captured packets, requires `os:operator` (like `talosctl pcap`) |
| `talos_service_control` | Start, stop or restart a service (like `talosctl service <id> restart`) |
| `talos_reboot` | Reboot a node (like `talosctl reboot`) |
| `talos_etcd_defrag` | Defragment the etcd database of a node (like `talosctl etcd defrag`) |
| `talos_etcd_alarm_disarm` | Disarm etcd alarms (like `talosctl etcd alarm disarm`) |
| `talos_image_pull` | Pull an image to the node (like `talosctl image pull`) |
| `talos_apply_config` | Apply a machine configuration, with dry-run; not through Omni (like `talosctl apply-config`) |
| `talos_upgrade` | Install a Talos version, without the reboot; not through Omni (like `talosctl upgrade --no-reboot`) |
| `talos_rollback` | Boot the previously installed Talos version; not through Omni (like `talosctl rollback`) |
| `factory_info` | Image Factory edition (standard or enterprise) and version |
| `factory_versions` | Talos versions available in Image Factory |
| `factory_extensions` | System extensions and overlays for a Talos version |
| `factory_schematic_get` | Get a schematic by ID |
| `factory_schematic_create` | Upload a schematic, returns ID and image references |
| `factory_spdx` | SPDX SBOM bundle for a schematic, Talos version and architecture (Enterprise) |
| `factory_scan_report` | Vulnerability scan report as table, JSON, SARIF or CycloneDX (Enterprise) |
| `factory_vex` | VEX document for a Talos version (Enterprise) |

Talos tools take `nodes` and an optional `cluster`: with `cluster` the request is routed through Omni, without it the local talosconfig is used.

`MCP_DISABLED_TOOLS` (comma-separated names, e.g. `omni_kubeconfig,omni_template_sync`) removes tools from the server entirely; unknown names are ignored.

### Choosing a cluster

By default direct Talos calls use one context of the talosconfig, and the agent cannot pick another one.
Repeat `--talos-context` to offer several:

```sh
siderolabs-mcp-server --talos-context dev --talos-context prod --policy policy.yaml
```

The Talos tools then have a `context` argument which lists these contexts.
Direct calls have to set it, there is no default; it cannot be combined with `cluster`.
Contexts of the talosconfig which are not passed to the server stay unreachable.

The server instructions tell the agent the name, endpoints and nodes of each context it can use, also if there is only one.
They are sent whatever the policy allows, and never contain credentials.
Set `nodes` in the talosconfig (`talosctl config node`) to let the agent know nodes other than the endpoints.

## Policy

`--policy <file>` restricts tool calls.
Rules are evaluated in order: the first rule whose `tools` glob matches and whose optional `when` [CEL](https://cel.dev) condition holds decides.
Calls matching no rule are denied, and tools no rule can ever allow are hidden from the tool list.
Conditions see `tool` (string) and `args` (the call arguments).
The arguments are those of the tool's input schema, e.g. `cluster`, `context`, `nodes`, `type`, `action` or `dry_run`;
the ones the agent leaves out are missing from `args`.
A condition that fails to evaluate, like one reading a missing argument (guard with `has(args.x)`), never allows a call, and denies it for a `deny` rule.
A `deny` rule may have a `reason`, which the agent gets with the denial.

```yaml
rules:
  - tools: [omni_kubeconfig]
    action: deny
  - tools: [omni_get]
    when: has(args.type) && args.type in ["secrets", "identities"]
    action: deny
  - tools: [omni_template_sync]
    when: has(args.dry_run) && args.dry_run
    action: allow
  # Talos only through Omni, and only for these clusters
  - tools: [talos_get, talos_logs, talos_dmesg, talos_version]
    when: has(args.cluster) && args.cluster in ["dev", "staging"]
    action: allow
  - tools: [omni_get, omni_talosconfig, "factory_*"]
    action: allow
```

Without `--policy` the built-in [read-only policy](pkg/policy/default.yaml) applies:
it leaves out `omni_kubeconfig` (which mints cluster-admin credentials), allows `omni_template_sync` only as a dry run,
and lists the allowed Talos tools by name.

> [!WARNING]
> A `talos_*` glob in a custom policy also allows the tools which change nodes, including ones added in later versions.
> List the tools by name to keep a policy read-only.

### Different rules per cluster

Conditions on `context` (direct access) and `cluster` (through Omni) give each cluster its own rules.
This policy allows everything on dev, and only reads on prod:

```yaml
rules:
  - tools: ["talos_*"]
    when: has(args.context) && args.context == "dev"
    action: allow
  - tools: ["talos_*"]
    when: has(args.cluster) && args.cluster == "dev"
    action: allow
  - tools: [talos_get, talos_logs, talos_dmesg, talos_version, talos_services, talos_health]
    when: >-
      (has(args.context) && args.context == "prod") ||
      (has(args.cluster) && args.cluster == "prod")
    action: allow
  - tools: ["talos_*"]
    action: deny
    reason: dev allows all Talos tools, prod only reads; ask the user to make changes in prod
```

The agent does not see the policy, only the tools it may be able to call and the denials,
so use `reason` to tell it what is allowed instead.

> [!WARNING]
> A rule without a condition on `context` or `cluster` applies to every cluster the server can reach.
> That includes the built-in policy, which allows its Talos tools on all contexts passed with `--talos-context`.

The policy is enforced by the server, which still holds the credentials of all its contexts.
For a stronger separation use a talosconfig with the `os:reader` role for prod,
or run one server per environment, each with its own `--talos-context` and `--policy`.

## Usage

Create an Omni service account (`omnictl serviceaccount create --role=Reader mcp`) and pass its credentials to the server
through `OMNI_ENDPOINT` and `OMNI_SERVICE_ACCOUNT_KEY`.
The role of the service account is the upper limit of what the server can do in Omni, whatever the policy allows.
Template file references (like patch files) are resolved relative to, and confined to, the server's working directory.

> [!IMPORTANT]
> One server instance talks to exactly one Omni instance.
> To reach several Omni instances, run one server per instance, each with its own `OMNI_ENDPOINT` and `OMNI_SERVICE_ACCOUNT_KEY`,
> and register each under a distinct name in your MCP client (e.g. `siderolabs-prod`, `siderolabs-staging`),
> so the agent can tell their identically named tools apart.

### stdio

Without a subcommand the server speaks MCP over stdio; register it with your MCP client:

```json
{
  "mcpServers": {
    "siderolabs": {
      "command": "siderolabs-mcp-server",
      "args": ["--policy", "/path/to/policy.yaml"],
      "env": {
        "OMNI_ENDPOINT": "https://<account>.omni.siderolabs.io",
        "OMNI_SERVICE_ACCOUNT_KEY": "<key>"
      }
    }
  }
}
```

### HTTP

`siderolabs-mcp-server serve` exposes the same tools, under the same policy, over the MCP streamable HTTP transport at `/mcp`:

```sh
export OMNI_ENDPOINT=https://<account>.omni.siderolabs.io OMNI_SERVICE_ACCOUNT_KEY=<key>
export MCP_AUTH_TOKEN=$(openssl rand -hex 32)

siderolabs-mcp-server serve --listen 0.0.0.0:8080 --policy policy.yaml
```

Clients authenticate with `Authorization: Bearer $MCP_AUTH_TOKEN`:

```json
{
  "mcpServers": {
    "siderolabs": {
      "type": "http",
      "url": "http://<host>:8080/mcp",
      "headers": {
        "Authorization": "Bearer <token>"
      }
    }
  }
}
```

The server refuses non-loopback listen addresses without a token (it acts with your Omni and Talos credentials);
the default is `127.0.0.1:8080`, where the token is optional.
