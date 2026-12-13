<!-- Canonical source for the Docker Hub Overview. Pasted into the Hub page by hand
     (the description API rejects PATs). When you change this, re-paste it on Docker Hub. -->
# Snowglobe

**One container that emits realistic, topology-rich OpenTelemetry traces, logs and metrics, including AI agentic spans.** No microservices to deploy, no Docker Compose with 15 containers. A single 6.4 MB image simulates a full e-commerce platform: up to 28 services, dozens of pods that scale with the topology, 20 scenario flows, and injectable failures from lost messages to saga rollbacks. At `-complexity heavy` it adds AI services whose spans follow the OTel GenAI semantic conventions for LLM and agent observability.

Built for testing observability platforms, load-testing trace pipelines, and showcasing distributed-system visualizations, for both traditional APM and LLM observability.

## Quick start

Point it at any OTLP/gRPC collector (Jaeger, Tempo, Grafana, an OTel Collector, or a commercial backend):

```bash
# Traces to a collector on your host
docker run --rm immersivefusion/snowglobe -insecure -endpoint host.docker.internal:4317

# Crank up the volume and inject failures
docker run --rm immersivefusion/snowglobe -insecure -endpoint host.docker.internal:4317 -level 8 -errors 5
```

`host.docker.internal` reaches your host on Docker Desktop. On Linux, add `--add-host=host.docker.internal:host-gateway` to the `docker run` command, or use `--network host` with `-endpoint localhost:4317`.

The image is multi-arch (`linux/amd64`, `linux/arm64`), distroless, and runs as non-root.

**Previously `immersivefusion/tracegen`.** That repository is archived and no longer receives releases. Its existing tags stay pullable, so pinned commands keep running, but anything tracking `latest` should move to `immersivefusion/snowglobe`.

## Three things to try

| Goal | Command |
| --- | --- |
| **AI agentic traces only** (LLM/GenAI spans) | `-complexity heavy -ai-only` |
| **Traditional and AI together** | `-complexity heavy -errors 5` |
| **Chaos** (failures + unconsumed queues) | `-errors 10 -level 8 -no-consumers` |

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-endpoint` | `localhost:4317` | OTLP gRPC endpoint (`host:port`) |
| `-insecure` | `false` | Plaintext gRPC (no TLS) for local/in-cluster backends |
| `-headers` | | OTLP headers, `key=value` comma-separated (e.g. `api-key=SECRET`) |
| `-level` | `1` | Aggressiveness 1-10 (1 = whisper, 10 = SCREAM) |
| `-errors` | `0` | Error rate 0-10 (0 = none, 5 = normal, 10 = chaos) |
| `-complexity` | `normal` | Topology size: `light`, `normal`, `heavy` |
| `-ai-only` | `false` | Only run AI agentic scenarios |
| `-no-ai-backends` | `false` | Exclude LLM/AI services and scenarios from the topology |
| `-no-consumers` | `false` | Publish to queues but never consume (backlog demo) |
| `-no-logs` | `false` | No OTel log records |
| `-no-metrics` | `false` | No OTel metrics |
| `-health-addr` | `:8080` | Address for the `/readyz` and `/healthz` endpoints; empty disables |

The AI services and scenarios run only at `-complexity heavy`; the default (`normal`) is traditional services only. Every flag, environment variable and output is in the [reference](https://github.com/ImmersiveFusion/snowglobe/blob/main/docs/reference.md).

## Why it exists

Existing trace generators are either flat span emitters (no service topology) or full demo apps that need Docker Compose and several GB of RAM, and none of them generate AI agentic traces. Snowglobe produces topology-rich, failure-injectable traces from a single binary, covering both traditional microservice flows and AI agentic patterns. One image proves a platform can visualize both.

## See it move

The traces are real, and you can watch them flow. Snowglobe feeds live demo grids that stream OpenTelemetry traces into [DeepCube™](https://deepcube.ai)'s 3D player. Watch them live on Twitch: [twitch.tv/immersivefusion](https://www.twitch.tv/immersivefusion)

## Tags

- `latest` follows the newest release; each release also publishes a matching semantic-version tag. Pin by digest for reproducible production/cluster runs.

## Source, issues, full docs

[github.com/ImmersiveFusion/snowglobe](https://github.com/ImmersiveFusion/snowglobe)

Apache-2.0. Built by Immersive Fusion.
