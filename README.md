![A sealed glass dome enclosing a glowing city of services, three ribbons of light rising through it](.img/banner.jpg)

# Snowglobe

**A sealed world you can shake.**

Snowglobe is one program that pretends to be a whole distributed system and sends that system's telemetry (traces, logs and metrics) to any OpenTelemetry endpoint that accepts OTLP over gRPC. It is for people who build, test or demo observability: a backend, a Collector pipeline, a dashboard, an alert. Reach for it when you need data that looks like production, with real dependency shapes, failures you can dial up, and AI agent spans under the OTel GenAI semantic conventions, without deploying any services. If you only need raw span volume, use the official [`telemetrygen`](https://github.com/open-telemetry/opentelemetry-collector-contrib/tree/main/cmd/telemetrygen) instead; if you want telemetry from a real workload rather than a simulated one, use its sibling [sos-beacon](https://github.com/ImmersiveFusion/sos-beacon).

Apache-2.0, no account, no sign-up. The output is plain OTLP, so it works with whatever you already run: Jaeger, Tempo, Grafana, SigNoz, an OpenTelemetry Collector, or DeepCube.

![A 3D force-directed graph in DeepCube: Snowglobe's simulated services as glowing green, blue and red nodes joined by thin lines on a black background](.img/screenshot.png)

## Quick start

You will run Snowglobe next to a local Jaeger and watch its traces arrive. This takes about two minutes.

**You need:** Docker (Docker Desktop on Windows or macOS, or Docker Engine on Linux) and a bash shell (a Linux or macOS terminal; on Windows, Git Bash or WSL). Nothing else: no Go, no account, no key.

**1. Start Jaeger**, a trace viewer, in the background:

```bash
docker run -d --name jaeger -p 16686:16686 jaegertracing/jaeger:2.23.0
```

Docker prints a long container id. Jaeger now listens for OTLP on port 4317 inside its container and serves its web UI on <http://localhost:16686>.

If Docker says the name `jaeger` is already in use, run `docker rm -f jaeger` and try again. If port 16686 is already taken, change `-p 16686:16686` to `-p 16687:16686` and use port 16687 in step 3.

**2. Start Snowglobe** inside Jaeger's network, so `localhost:4317` (Snowglobe's default endpoint) reaches Jaeger:

```bash
docker run --rm --network container:jaeger immersivefusion/snowglobe -insecure -no-logs -no-metrics -health-addr=
```

`-insecure` sends plaintext gRPC, which a local Jaeger expects. `-no-logs -no-metrics` sends traces only, because Jaeger stores traces only. `-health-addr=` turns off Snowglobe's health server, which this run does not need. Port 4317 is not published on your machine, so a collector already using 4317 there does not conflict. The first time, Docker prints a few lines while it downloads the image. Then you should see a banner like this, and then nothing more (the container image prints only errors after the banner):

```text
OpenTelemetry Trace Generator 1.1.0 (20 services, 57 pods, 13 scenarios)
Endpoint: localhost:4317  Complexity: normal
Level 1: whisper (~2/s)  (tick=500ms, burst=1-1)  Errors: none (0)
Metrics: disabled
Press Ctrl+C to stop.
```

Your version and pod count will differ: the pod count is randomized at each start.

**3. Look at the traces.** Open <http://localhost:16686>, pick `web-frontend` in the **Service** list, and select **Find Traces**. You should see traces such as `PlaceOrder` and `SearchProducts`; open one to see the request fan out across the simulated services. If the Service list is empty, wait a few seconds and reload the page.

**4. Stop.** Press Ctrl+C in the Snowglobe terminal, then remove Jaeger:

```bash
docker rm -f jaeger
```

## Send it to your own backend

Paste this and replace the two placeholders. `<your-otlp-host>` is your backend's OTLP/gRPC address and `<your-key>` is the API key your backend issues. The header name (`api-key` here) depends on your backend, so check its OTLP ingest docs. This run adds the AI services, a moderate trace rate, and normal error injection:

```bash
docker run --rm immersivefusion/snowglobe \
  -endpoint <your-otlp-host>:443 \
  -headers "api-key=<your-key>" \
  -complexity heavy -level 3 -errors 5
```

TLS is the default; add `-insecure` only for a plaintext endpoint such as a local Collector on port 4317. To keep the key off the command line, put it in the standard variable instead (`export OTEL_EXPORTER_OTLP_HEADERS="api-key=<your-key>"`), pass it through with `docker run -e OTEL_EXPORTER_OTLP_HEADERS ...`, and drop `-headers`. Snowglobe reads `OTEL_EXPORTER_OTLP_HEADERS` when `-headers` is empty.

To see the traces in DeepCube, use `-endpoint otlp.deepcube.ai:443` and a DeepCube key ([how to get a key](https://docs.deepcube.ai/Getting-Started/Api-Key/)).

## Other ways to install

- **Release binary.** Each [GitHub release](https://github.com/ImmersiveFusion/snowglobe/releases/latest) has `snowglobe-linux-amd64`, `snowglobe-linux-arm64`, `snowglobe-darwin-arm64` (macOS on Apple silicon) and `snowglobe-windows-amd64.exe`. Download yours, make it executable, and run it with the same flags, for example `./snowglobe-linux-amd64 -insecure` for a Collector on `localhost:4317`. Release binaries currently show `dev` as the version in the banner; only the container image is stamped with the release version.
- **From source**, with Go 1.25 or later:

  ```bash
  go install github.com/ImmersiveFusion/snowglobe/cmd/snowglobe@latest
  ```

  This puts `snowglobe` in your Go bin directory (`$(go env GOPATH)/bin` unless `GOBIN` is set).
- **Container image tags.** `immersivefusion/snowglobe:latest` follows the newest release, and each release also has an exact version tag such as `1.1.0`. Images are multi-arch (`linux/amd64`, `linux/arm64`).

**Upgrading from TraceGen?** Pinned installs of the old names keep working, but they no longer receive releases. Switch to the current names:

| Old name | Last release under it | Use instead |
|---|---|---|
| `github.com/ImmersiveFusion/if-opentelemetry-tracegen` | v0.7.7 | `github.com/ImmersiveFusion/snowglobe/cmd/snowglobe` |
| `github.com/ImmersiveFusion/opentelemetry-tracegen` | v0.8.0 | `github.com/ImmersiveFusion/snowglobe/cmd/snowglobe` |
| `immersivefusion/tracegen` (image, archived) | its existing tags stay pullable | `immersivefusion/snowglobe` |
| `tracegen` (binary name) | | `snowglobe` |

## Documentation

- **[Reference](docs/reference.md)**: every flag and environment variable, complexity tiers, trace rates, the simulated services and scenarios, failure modes, the metrics and spans Snowglobe emits, and its health endpoints.
- **[Why Snowglobe](docs/why-snowglobe.md)**: why it exists, how it compares with other generators, and the design decisions behind the AI spans.
- **[Metrics design](docs/metrics-design.md)**: how metrics are derived from spans, and the naming, cardinality and temporality choices.
- **[Where Snowglobe runs](WHERE-SNOWGLOBE-RUNS.md)**: a community board of deployments. Add yours.

## Live demo grids

![A DeepCube scene: glass spheres, one per simulated service such as web-frontend, glowing green in a dark 3D space while traces stream between them](.img/deepcube.gif)

Seven always-on Snowglobe deployments stream live telemetry into DeepCube's 3D player, each tuned to tell one story (a healthy baseline, an AI-native application, an incident, and more); [WHERE-SNOWGLOBE-RUNS.md](WHERE-SNOWGLOBE-RUNS.md) lists them. To watch without installing anything, see the live stream at [twitch.tv/deepcubelive](https://www.twitch.tv/deepcubelive). To walk them in 3D, install [the DeepCube client](https://docs.deepcube.ai/DC/3D/), or open [DeepCube Web](https://docs.deepcube.ai/DC/Web/) in a browser at [web.deepcube.ai](https://web.deepcube.ai).

## Related tools

Part of a small family of Apache-2.0 OpenTelemetry tools from Immersive Fusion, all usable without an Immersive Fusion account:

- **[sos-beacon](https://github.com/ImmersiveFusion/sos-beacon)** is the organic counterpart: a real workload doing a real job that emits real telemetry as a byproduct. Snowglobe invents a system; sos-beacon is one.
- **[Shoebox](https://github.com/ImmersiveFusion/shoebox)** is the world you build: paste a diagram of a system, break a call in it, fire one request through, and read what comes out. Try it at [shoebox.deepcube.ai](https://shoebox.deepcube.ai).
- **[Parallax](https://github.com/ImmersiveFusion/parallax)** makes real, repeat-safe calls through your own services. Snowglobe invents a system; Parallax calls yours.

DeepCube is Immersive Fusion's 3D observability product. It is one consumer of Snowglobe's output among many, and Snowglobe is not built to favour it.

## Contributing, security and license

- Bug reports, ideas and pull requests are welcome: see [CONTRIBUTING.md](CONTRIBUTING.md). Questions and chat: [Discord](https://discord.gg/zevywnQp6K).
- To report a security problem, do not open a public issue; follow the [security policy](https://github.com/ImmersiveFusion/snowglobe/security/policy).
- Release notes are on the [Releases page](https://github.com/ImmersiveFusion/snowglobe/releases).
- Licensed under the Apache License 2.0: see [LICENSE](LICENSE). Copyright 2026 [Immersive Fusion](https://immersivefusion.com).

## Connect

- [Email](mailto:info@immersivefusion.com)
- [LinkedIn](https://www.linkedin.com/company/immersivefusion)
- [Discord](https://discord.gg/zevywnQp6K)
- [GitHub](https://github.com/immersivefusion)
- [Bluesky](https://bsky.app/profile/immersivefusion.bsky.social)
- [Twitter/X](https://twitter.com/immersivefusion)
- [YouTube](https://www.youtube.com/@immersivefusion)
- [Twitch](https://www.twitch.tv/deepcubelive)
