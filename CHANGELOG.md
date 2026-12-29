## [siderolabs-mcp-server 0.3.0](https://github.com/siderolabs/mcp-server/releases/tag/v0.3.0) (2026-12-29)

Welcome to the v0.3.0 release of siderolabs-mcp-server!



Please try out the release binaries and report any issues at
https://github.com/siderolabs/mcp-server/issues.

### Contributors

* Mateusz Urbanek
* Edward Sammut Alessi
* Mateusz Urbanek
* Utku Ozdemir
* Andrey Smirnov
* Kendall Tauser
* Федор Батоногов

### Changes
<details><summary>12 commits</summary>
<p>

* [`065e588`](https://github.com/siderolabs/mcp-server/commit/065e5888ee0a1542eef0e567ed1f08694241a534) feat(talos): list talosconfig contexts in instructions
* [`0d423b3`](https://github.com/siderolabs/mcp-server/commit/0d423b3475e10913953d52d08439108f61f9460a) feat(talos): choose between talosconfig contexts
* [`f92ccc9`](https://github.com/siderolabs/mcp-server/commit/f92ccc93001e9521989082223420d223b51af8b1) feat(talos): add node lifecycle tools
* [`c33132f`](https://github.com/siderolabs/mcp-server/commit/c33132f66072d0f050c2352d7e410b78b60fd3e4) feat(talos): add node operation tools
* [`2f897cf`](https://github.com/siderolabs/mcp-server/commit/2f897cf1b07fd4ccef3df21dbc1f8bb0ab9cf68a) feat(talos): add talos_pcap tool
* [`fc90cde`](https://github.com/siderolabs/mcp-server/commit/fc90cdeea4283ad4fbf8d8881c1531de966eccb4) feat(talos): add diagnostic tools
* [`eb93956`](https://github.com/siderolabs/mcp-server/commit/eb9395625b228962b3101980b248b3e7be83f70e) feat(talos): add filesystem tools
* [`ddeb771`](https://github.com/siderolabs/mcp-server/commit/ddeb7713f46ec3103259968329444b188752bd3a) refactor(talos): prepare for more tools
* [`5f834b6`](https://github.com/siderolabs/mcp-server/commit/5f834b62d9d06104baf48176e6d6fa31201f2aa8) chore(deps): bump omni client, talos machinery
* [`5752875`](https://github.com/siderolabs/mcp-server/commit/5752875318060dffe200dcfcabf62210f70df256) docs: pass a role when creating the service account
* [`cd43aab`](https://github.com/siderolabs/mcp-server/commit/cd43aaba0dd9387621b520a1139e4a7bf764491f) chore: bump deps, rekres
* [`8f429aa`](https://github.com/siderolabs/mcp-server/commit/8f429aa758d574aa1bf17c3cbd9e66237f473a5c) chore(deps): bump omni client and mcp go-sdk
</p>
</details>

### Changes from siderolabs/image-factory
<details><summary>15 commits</summary>
<p>

* [`3877f98`](https://github.com/siderolabs/image-factory/commit/3877f98c9b4f8bb613f6d6071ddbc33afe38eb54) release(v1.9.0): prepare release
* [`e8f744d`](https://github.com/siderolabs/image-factory/commit/e8f744d590c2cc23d4b5e48107b2e59054e3ef20) chore: update Go dependencies
* [`7651301`](https://github.com/siderolabs/image-factory/commit/7651301d976dde53b068452cdb278aaa477ab24c) feat: serve byte ranges for seekable assets
* [`e63ef76`](https://github.com/siderolabs/image-factory/commit/e63ef7645b76c0fdc6932e8a035b7afda56bbff7) feat: proxy extension/overlay images
* [`f04ff8f`](https://github.com/siderolabs/image-factory/commit/f04ff8ff4ff11b29e96a2e62909de8d0b7ebc31c) feat: add talos image to component images
* [`2a7e26c`](https://github.com/siderolabs/image-factory/commit/2a7e26c52059f4d7bf2c022c328bdd23fd8bf82d) feat: make the enterprise scanner and database age limit configurable
* [`9a6b667`](https://github.com/siderolabs/image-factory/commit/9a6b667f5131591958e2853bd5768ed8ba10edc1) feat: make the enterprise scanner and database age limit configurable
* [`3823189`](https://github.com/siderolabs/image-factory/commit/3823189e0a8a45007864c83657a73dd99255e669) feat(frontend): adjust back/next button display on frontend
* [`7db59e6`](https://github.com/siderolabs/image-factory/commit/7db59e63aa21e62adf939fd48077ba6e3b7b58d5) feat(frontend): improve loading ux when creating schematic
* [`55d6197`](https://github.com/siderolabs/image-factory/commit/55d6197bf326dd8c9b66458cfd30f6efd6e00122) feat(frontend): split talosctl out of assets endpoint
* [`8d5a13e`](https://github.com/siderolabs/image-factory/commit/8d5a13eca42d1ba07d2fb5552376a88432d433b4) fix: add missing syft version to compose
* [`c09ed1e`](https://github.com/siderolabs/image-factory/commit/c09ed1ed49c284ac8a6b2410d3edbc8533971242) fix: validate schematic sector size, extensions and embedded config
* [`d3e6c7e`](https://github.com/siderolabs/image-factory/commit/d3e6c7e86efd63a4b8254538356a7970d7f279b4) chore(frontend): bump dependencies
* [`625c1a4`](https://github.com/siderolabs/image-factory/commit/625c1a47eb7843bf2c5f3385eaf432f82cd0c92b) feat: update dependencies for Talos 1.15.0-beta.0
* [`1bfabfd`](https://github.com/siderolabs/image-factory/commit/1bfabfdc8322d14ea97cdf15d6174af4cd95859a) chore: rekres
</p>
</details>

### Dependency Changes

* **cel.dev/cel-go**                             v0.33.4 -> v0.33.5
* **github.com/google/jsonschema-go**            v0.4.3 -> v0.4.4
* **github.com/gopacket/gopacket**               v1.8.1 **_new_**
* **github.com/modelcontextprotocol/go-sdk**     v1.8.0 -> v1.9.1
* **github.com/siderolabs/image-factory**        v1.8.0 -> v1.9.0
* **github.com/siderolabs/omni/client**          v1.14.0-beta.0 -> v1.15.2
* **github.com/siderolabs/talos/pkg/machinery**  v1.15.0-beta.0 -> v1.15.0
* **github.com/urfave/cli/v3**                   v3.14.0 -> v3.17.1
* **google.golang.org/grpc**                     v1.85.0 **_new_**

Previous release can be found at [v0.2.0](https://github.com/siderolabs/mcp-server/releases/tag/v0.2.0)

## [siderolabs-mcp-server 0.2.0](https://github.com/siderolabs/mcp-server/releases/tag/v0.2.0) (2026-11-23)

Welcome to the v0.2.0 release of siderolabs-mcp-server!



Please try out the release binaries and report any issues at
https://github.com/siderolabs/mcp-server/issues.

### Contributors

* Mateusz Urbanek
* Mateusz Urbanek

### Changes
<details><summary>4 commits</summary>
<p>

* [`32f22e5`](https://github.com/siderolabs/mcp-server/commit/32f22e5135e3af02f136b5f9acdb7dee69e4e14b) feat: set explicit tool hints, add MCP_DISABLED_TOOLS
* [`3cc477c`](https://github.com/siderolabs/mcp-server/commit/3cc477c6adcc91a323c0b9608d8e06a7bdc06a84) chore: update dependencies
* [`e82dd85`](https://github.com/siderolabs/mcp-server/commit/e82dd851b8bffb0421a50612c208b111cbb9bd9a) feat: add Image Factory info and Enterprise tools
* [`4f63b91`](https://github.com/siderolabs/mcp-server/commit/4f63b91e84acedfebab26b6c78b12755a055d85e) refactor: tighten tool schemas and split tool registration
</p>
</details>

### Dependency Changes

* **cel.dev/cel-go**                             v0.33.0 -> v0.33.4
* **github.com/cosi-project/runtime**            v1.16.5 -> v1.17.1
* **github.com/google/jsonschema-go**            v0.4.3 **_new_**
* **github.com/siderolabs/omni/client**          v1.13.3 -> v1.14.0-beta.0
* **github.com/siderolabs/talos/pkg/machinery**  3ba3d6a5e784 -> v1.15.0-beta.0
* **go.yaml.in/yaml/v4**                         643e93b9c9be -> v4.0.0

Previous release can be found at [v0.1.0](https://github.com/siderolabs/mcp-server/releases/tag/v0.1.0)

## [siderolabs-mcp-server 0.1.0](https://github.com/siderolabs/mcp-server/releases/tag/v0.1.0) (2026-11-12)

Welcome to the v0.1.0 release of siderolabs-mcp-server!



Please try out the release binaries and report any issues at
https://github.com/siderolabs/mcp-server/issues.

### Contributors

* Mateusz Urbanek

### Changes
<details><summary>6 commits</summary>
<p>

* [`2f5116a`](https://github.com/siderolabs/mcp-server/commit/2f5116a86e6ec5fd2e0370290e91505030c87e41) feat: add generated version package
* [`a25788d`](https://github.com/siderolabs/mcp-server/commit/a25788da02d1d6300cfbb1502973e3e6d4561251) feat: add Image Factory tools
* [`973c555`](https://github.com/siderolabs/mcp-server/commit/973c55598fcab0c86fa71973d5c58a3e9cdb57bf) feat: add Talos tools
* [`fb41a9b`](https://github.com/siderolabs/mcp-server/commit/fb41a9b8c46aa5959abf095764e4890967f80f19) feat: add Omni tools
* [`bf35c95`](https://github.com/siderolabs/mcp-server/commit/bf35c95c889f960974b4a668bbf4676aacc07546) feat: add policy engine and stdio/HTTP server
* [`74ac146`](https://github.com/siderolabs/mcp-server/commit/74ac14634252da3f2985b474f817041a2e4fc797) chore: bootstrap project with kres
</p>
</details>

### Dependency Changes

This release has no dependency changes

