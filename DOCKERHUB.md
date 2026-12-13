<!-- Canonical source for the Docker Hub Overview. Pasted into the Hub page by hand
     (the description API rejects PATs). When you change this, re-paste it on Docker Hub.
     Docker Hub does not resolve relative links, so every link here is absolute. -->
# Snowglobe

**One container that pretends to be a whole distributed system and sends its OpenTelemetry traces, logs and metrics to any OTLP/gRPC endpoint.** It simulates an e-commerce platform of up to 28 services with failures you can dial up, and at `-complexity heavy` adds AI services whose spans follow the OTel GenAI semantic conventions. Use it to test or demo an observability backend, pipeline or dashboard without deploying any services.

## Quick start

You will run Snowglobe next to a local Jaeger and watch its traces arrive. You need Docker and a bash shell (a Linux or macOS terminal; on Windows, Git Bash or WSL).

**1. Start Jaeger**, a trace viewer, in the background:

```bash
docker run -d --name jaeger -p 16686:16686 jaegertracing/jaeger:2.23.0
```

If Docker says the name `jaeger` is already in use, run `docker rm -f jaeger` and try again. If port 16686 is already taken, change `-p 16686:16686` to `-p 16687:16686` and use port 16687 in step 3.

**2. Start Snowglobe** inside Jaeger's network, so its default endpoint `localhost:4317` reaches Jaeger:

```bash
docker run --rm --network container:jaeger immersivefusion/snowglobe -insecure -no-logs -no-metrics -health-addr=
```

`-insecure` sends plaintext gRPC, `-no-logs -no-metrics` sends traces only (Jaeger stores traces only), and `-health-addr=` turns off Snowglobe's health server, which this run does not need. Port 4317 is not published on your machine, so a collector already using 4317 there does not conflict. You should see a banner like this, and then nothing more:

```text
OpenTelemetry Trace Generator 1.1.0 (20 services, 57 pods, 13 scenarios)
Endpoint: localhost:4317  Complexity: normal
Level 1: whisper (~2/s)  (tick=500ms, burst=1-1)  Errors: none (0)
Metrics: disabled
Press Ctrl+C to stop.
```

Your version and pod count will differ: the pod count is randomized at each start.

**3. Look at the traces.** Open <http://localhost:16686>, pick `web-frontend` in the **Service** list, and select **Find Traces**.

**4. Stop.** Press Ctrl+C, then run `docker rm -f jaeger`.

To send to your own backend, and for every flag and environment variable, see the [reference](https://github.com/ImmersiveFusion/snowglobe/blob/main/docs/reference.md).

## The image

- Multi-arch: `linux/amd64` and `linux/arm64`.
- Distroless and static, running as a non-root user.
- The entrypoint is the `snowglobe` binary, so the image takes the same flags as the CLI.
- Sets `TRACEGEN_LOG_LEVEL=error`, so after the banner it prints only errors. Pass `-e TRACEGEN_LOG_LEVEL=info` to see the periodic heartbeat.

**Previously `immersivefusion/tracegen`.** That repository is archived and no longer receives releases. Its existing tags stay pullable, so pinned commands keep running, but anything tracking `latest` should move to `immersivefusion/snowglobe`.

## Why it exists

Snowglobe gives you a realistic topology with injectable failures and AI agent spans from one container; [Why Snowglobe](https://github.com/ImmersiveFusion/snowglobe/blob/main/docs/why-snowglobe.md) explains the reasoning and how it compares.

## See it move

Snowglobe feeds always-on demo grids that stream into [DeepCube™](https://docs.deepcube.ai)'s 3D player. Watch them live on Twitch: [twitch.tv/deepcubelive](https://www.twitch.tv/deepcubelive).

## Tags

- `latest` follows the newest release; each release also publishes an exact version tag such as `1.1.0`. Pin a version tag or digest for reproducible runs.

## Source, issues, full docs

[github.com/ImmersiveFusion/snowglobe](https://github.com/ImmersiveFusion/snowglobe)

Apache-2.0. Built by Immersive Fusion.
