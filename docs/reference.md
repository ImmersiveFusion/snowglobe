# Snowglobe reference

Everything Snowglobe accepts and everything it emits. For a first run, start with the [quick start](../README.md#quick-start); for the reasoning behind the design, see [Why Snowglobe](why-snowglobe.md).

## Command line

```text
snowglobe [flags]
```

The container image `immersivefusion/snowglobe` has the binary as its entrypoint, so it takes the same flags: `docker run --rm immersivefusion/snowglobe [flags]`.

Snowglobe runs until it receives Ctrl+C (SIGINT), then flushes what it has buffered, including the last metric interval, and exits. Other signals, such as the SIGTERM sent by `docker stop`, end it without that flush. It exits with status 1 on an invalid flag value and 2 on an unknown flag.

## Flags

| Flag | Default | Meaning |
|---|---|---|
| `-endpoint` | `localhost:4317` | OTLP/gRPC endpoint, `host:port`. Traces, logs and metrics all go here. |
| `-insecure` | `false` | Plaintext gRPC (no TLS), for a local or in-cluster receiver. Without it, Snowglobe uses TLS verified against the system trust store. |
| `-headers` | empty | OTLP headers as `key=value` pairs, comma-separated, for example `api-key=<your-key>,x-team=platform`. When empty, Snowglobe reads `OTEL_EXPORTER_OTLP_HEADERS`. |
| `-complexity` | `normal` | Topology size: `light`, `normal` or `heavy`. See [Complexity tiers](#complexity-tiers). |
| `-level` | `1` | Trace rate, 1 to 10. See [Trace rate levels](#trace-rate-levels). |
| `-errors` | `0` | Error rate, 0 to 10 (0 none, 5 normal, 10 chaos). See [Error rate](#error-rate). |
| `-ai-only` | `false` | Run only the AI agentic scenarios. The AI scenarios exist only at `-complexity heavy`, so use the two together; at `light` or `normal` Snowglobe exits with `no scenarios available with current flags`. |
| `-no-ai-backends` | `false` | Leave the AI services and scenarios out. Their spans are absent, not failing. Only changes anything at `-complexity heavy`, where the result is the same topology as `normal`. Cannot be combined with `-ai-only`. |
| `-no-consumers` | `false` | Publish to queues but never consume, so the backlog grows. |
| `-no-logs` | `false` | Send no OTel log records. |
| `-no-metrics` | `false` | Send no OTel metrics. |
| `-metrics-interval` | `15s` | How often metrics are exported. At least `1s`. |
| `-metrics-temporality` | `cumulative` | `cumulative` or `delta`. |
| `-metrics-instance-id` | `false` | Add `service.instance.id` (and `host.name`) to metrics for per-pod resolution. Multiplies the metric series count by the pods per service. |
| `-metrics-verify` | `false` | Also emit `tracegen.spans.emitted`, a count of every span Snowglobe produced, to compare against what your pipeline received. |
| `-health-addr` | `:8080` | Address for the `/readyz` and `/healthz` HTTP endpoints. Empty (`-health-addr=`) turns the server off. See [Health endpoints](#health-endpoints). |
| `-log-level` | `info` | Console verbosity: `silent`, `error`, `info` or `debug`. |
| `-quiet` | `false` | Same as `-log-level error`: hides the periodic heartbeat. |

Invalid values for `-complexity`, `-level`, `-errors`, `-metrics-temporality`, `-metrics-interval` and `-log-level` stop Snowglobe at startup with an error naming the flag and the allowed values.

## Environment variables

| Variable | Effect |
|---|---|
| `OTEL_EXPORTER_OTLP_HEADERS` | OTLP headers in the same `key=value,key=value` form as `-headers`. Used only when `-headers` is empty. |
| `TRACEGEN_LOG_LEVEL` | Console verbosity, same values as `-log-level`. The container image sets it to `error`. |

Console verbosity is resolved in this order: `-quiet`, then `-log-level`, then `TRACEGEN_LOG_LEVEL`, then the default `info`. `silent` and `error` behave the same: errors only.

## Console output

Snowglobe writes to stderr. At startup it always prints a banner, at any verbosity:

```text
OpenTelemetry Trace Generator <version> (<services> services, <pods> pods, <scenarios> scenarios)
Endpoint: localhost:4317  Complexity: normal
Level 1: whisper (~2/s)  (tick=500ms, burst=1-1)  Errors: none (0)
Metrics: every 15s, cumulative, per service
Press Ctrl+C to stop.
```

At `info` it also logs a `traces sent` heartbeat every 50 traces. Errors always print. Because the container image sets `TRACEGEN_LOG_LEVEL=error`, a container shows the banner and then only errors; pass `-e TRACEGEN_LOG_LEVEL=info` or `-log-level info` to see the heartbeat.

## Health endpoints

Snowglobe serves two endpoints on `-health-addr` (default `:8080`, all interfaces):

| Path | Returns |
|---|---|
| `/readyz` | `200 ready` once startup is complete, `503 starting` before. |
| `/healthz` | `200 ok` while the generator loop keeps ticking, `503 stale` if it has not ticked for 10 times the tick interval (at least one minute). |

Both describe Snowglobe's own health, not the receiver's. If the address cannot be bound, Snowglobe logs the error and keeps generating.

## Complexity tiers

| Tier | Services | Pods per start | Scenarios with `-errors 0` | Scenarios with `-errors` 1 to 10 |
|---|---|---|---|---|
| `light` | 10 | 24 (every service at its minimum) | 6 | 6 |
| `normal` (default) | 20 | 42 to 79 | 13 | 16 |
| `heavy` | 28 | 57 to 105 | 17 | 20 |

- **light** is the e-commerce backbone: web-frontend, api-gateway, order-service, payment-service, inventory-service, user-service, cache-service, auth-service, product-service and cart-service, running Create Order, Search & Browse, User Login, Add to Cart, Full Checkout and Health Check.
- **normal** adds the other 10 traditional services and their scenarios, including the three dedicated failure scenarios.
- **heavy** adds the 8 AI services and the 4 AI agentic scenarios.

Outside `light`, each service gets a random replica count within its range at every start, so the pod count varies. With `-ai-only` at `heavy`, only the 4 AI scenarios run (all 28 services stay in the topology).

## Trace rate levels

Each tick starts a burst of scenario runs. The rates are approximate.

| Level | Label | Tick | Burst | Rate |
|---|---|---|---|---|
| 1 | whisper | 500 ms | 1 | ~2 traces/s |
| 2 | gentle | 400 ms | 1 | ~3 traces/s |
| 3 | calm | 300 ms | 1 | ~3 traces/s |
| 4 | moderate | 200 ms | 1 | ~5 traces/s |
| 5 | steady | 150 ms | 1 | ~7 traces/s |
| 6 | brisk | 100 ms | 1 to 2 | ~15 traces/s |
| 7 | aggressive | 70 ms | 1 to 2 | ~21 traces/s |
| 8 | intense | 50 ms | 2 | ~40 traces/s |
| 9 | firehose | 30 ms | 2 to 3 | ~83 traces/s |
| 10 | SCREAM | 10 ms | 3 to 4 | ~350 traces/s |

Metrics are aggregated in process and exported on `-metrics-interval`, so their volume does not change with `-level`.

## Error rate

`-errors` scales every built-in failure probability by `errors / 5`: 0 turns failures off, 5 uses the base rates, 10 doubles them. For example, a queue hop that loses its message 5% of the time at `-errors 5` loses it 10% of the time at `-errors 10`.

At `-errors 0`, the three dedicated failure scenarios (Failed Payment, Saga Compensation, Timeout Cascade) do not run at all.

## Services

Pod counts are the replica range chosen at each start (`light` always uses the minimum).

### Traditional services (20)

| Service | Tier | Pods | Role |
|---|---|---|---|
| web-frontend | light | 2 to 4 | Browser client, SPA |
| api-gateway | light | 3 to 6 | HTTP routing, auth |
| order-service | light | 2 to 5 | Order lifecycle |
| payment-service | light | 2 to 4 | Payment provider integration |
| inventory-service | light | 2 to 4 | Stock management |
| user-service | light | 2 to 4 | Auth, profiles |
| cache-service | light | 3 to 5 | Redis cluster |
| auth-service | light | 3 to 5 | JWT, webhook verification |
| product-service | light | 3 to 5 | Product catalog |
| cart-service | light | 2 to 4 | Shopping cart |
| notification-service | normal | 2 to 4 | Event-driven notifications |
| search-service | normal | 2 to 4 | Elasticsearch queries |
| scheduler-service | normal | 1 | Cron jobs (singleton) |
| recommendation-service | normal | 2 to 4 | ML-based recommendations |
| shipping-service | normal | 2 to 4 | Rates, labels, tracking |
| fraud-service | normal | 2 to 3 | ML fraud scoring |
| email-service | normal | 2 to 4 | SMTP relay |
| tax-service | normal | 1 to 2 | Tax calculation |
| analytics-service | normal | 3 to 5 | Event tracking (Kafka) |
| config-service | normal | 1 to 2 | Feature flags |

### AI services (8, `heavy` only)

| Service | Pods | Role |
|---|---|---|
| llm-gateway | 2 to 5 | LLM API routing, token tracking |
| embedding-service | 2 to 4 | Text-to-vector operations |
| vector-db-service | 2 to 3 | Qdrant similarity search |
| ai-agent-service | 2 to 4 | Agent orchestration (plan, act, reflect) |
| content-moderation-service | 2 to 3 | Safety classifiers, PII detection |
| model-registry-service | 1 | Model versioning (singleton) |
| feature-store-service | 2 to 3 | ML feature serving |
| data-pipeline-service | 2 to 3 | Batch embedding, retraining |

Every span, log record and (with `-metrics-instance-id`) metric carries the resource attributes `service.name`, `service.instance.id` (a pod name such as `order-svc-f3c91a-x2km9`) and `host.name` (one of five simulated Kubernetes node names in two node pools).

## Scenarios

Snowglobe has 20 scenario flows. Each tick picks one at random from those the current flags allow.

### Traditional scenarios (16)

| Scenario | Tier | Needs `-errors` above 0 | Shape |
|---|---|---|---|
| Create Order | light | no | Long chain with producer and consumer queue hops |
| Search & Browse | light | no | Linear, with cache |
| User Login | light | no | Branching (success or failure) |
| Add to Cart | light | no | Cross-service, with feature flags and analytics |
| Full Checkout | light | no | Long chain: tax and shipping in parallel, fraud scoring |
| Health Check | light | no | Star: parallel health pings |
| Failed Payment | normal | yes | Error chain with error propagation |
| Bulk Notifications | normal | no | Fan-out, batch email |
| Inventory Sync | normal | no | Fan-out plus reindex |
| Scheduled Report | normal | no | Headless chain started by a cron job |
| Stripe Webhook | normal | no | Headless chain started by an external callback |
| Recommendations | normal | no | Scatter-gather |
| Shipping Update | normal | no | Headless carrier webhook with email relay |
| Return/Refund | normal | no | Parallel refund and restock |
| Saga Compensation | normal | yes | Forward chain, then parallel rollback |
| Timeout Cascade | normal | yes | Gateway timeout, retry, circuit breaker serves stale cache |

### AI agentic scenarios (4, `heavy` only)

| Scenario | Shape |
|---|---|
| RAG Search | Embedding, vector search, LLM reranking |
| AI Chatbot | Plan, fan out to tool calls, synthesize |
| Content Moderation | Parallel classifiers, then a guardrail decision |
| Multi-Step Agent | Iterative plan, act, reflect loop |

## Failure modes

All of these need `-errors` above 0. The AI ones also need `-complexity heavy`.

| Failure | What happens |
|---|---|
| Lost messages | A consumer never fires after a queue hop, so the trace ends abruptly. 5% per hop at `-errors 5`. |
| Dead consumers | With `-no-consumers`, producers publish and consumers never pick up (independent of `-errors`). |
| Retry storms | Payment retries up to 3 times before saga compensation. |
| Timeout cascades | Search times out, the gateway returns 504, and a circuit breaker serves stale cache. |
| Saga compensation | Payment fails after order and inventory commit, triggering a parallel rollback. |
| LLM errors | Rate limits, context length exceeded, API timeouts, content filter blocks. |
| Hallucinated tool calls | The agent requests a tool that does not exist. |
| Token budget exceeded | The agent exceeds its token budget and degrades gracefully. |
| Exceptions | Error spans carry exception events with .NET-style stack traces. |

## Logs

Each service emits OTel log records over OTLP, correlated with the active span (`trace_id`, `span_id`):

- **ERROR** alongside exception events (cache failures, database errors, payment declines, LLM rate limits, agent failures).
- **WARN** on auth failures, moderation flags, payment retries and LLM fallbacks.
- **INFO** on request entry points, payment processing, fraud analysis, agent invocations and iteration progress.

Turn them off with `-no-logs`.

## Metrics

Metrics are derived from the spans the scenarios produce, so metrics and traces agree. One meter provider per service by default (per pod with `-metrics-instance-id`), exported every `-metrics-interval`. Turn them off with `-no-metrics`.

| Metric | Type | What it shows |
|---|---|---|
| `http.server.request.duration` | Histogram (s) | Request duration per route, method and status, with the semantic-convention bucket boundaries |
| `http.server.active_requests` | UpDownCounter | In-flight requests |
| `system.cpu.utilization` | Gauge | Driven by each service's recent span volume |
| `system.memory.usage` | UpDownCounter | Simulated resident memory, with `system.memory.state` |
| `db.client.connection.count` | UpDownCounter | Pool occupancy, `used` and `idle`, tracking in-flight database spans |
| `tracegen.messaging.queue.depth` | Gauge | Published minus consumed, per destination |
| `messaging.client.sent.messages` | Counter | Messages published, per system, operation and destination |
| `messaging.client.consumed.messages` | Counter | Messages delivered to consumers, same attributes |
| `messaging.process.duration` | Histogram (s) | Consumer processing time |
| `gen_ai.client.token.usage` | Histogram | Input and output tokens by model, provider and operation |
| `gen_ai.client.operation.duration` | Histogram (s) | LLM call duration |
| `tracegen.spans.emitted` | Counter | Only with `-metrics-verify`: every span Snowglobe produced |

Names outside the OpenTelemetry conventions keep the `tracegen.` prefix on purpose: a metric name is a wire contract, and dashboards and alerts are keyed on it. With `-no-consumers`, `tracegen.messaging.queue.depth` climbs without bound and `messaging.client.consumed.messages` stops rising. The full design, including cardinality and temporality, is in [metrics-design.md](metrics-design.md).

## Spans

Every span is sampled, and its `tracestate` declares that with the OpenTelemetry entry `ot=th:0` (100% sampling), so a backend can tell a complete stream from a sampled one.

### GenAI spans

The AI scenarios follow the [OTel GenAI semantic conventions](https://opentelemetry.io/docs/specs/semconv/gen-ai/).

| Span name pattern | Span kind | Example |
|---|---|---|
| `chat {model}` | CLIENT | `chat gpt-5.4` |
| `embeddings {model}` | CLIENT | `embeddings embed-v4.0` |
| `invoke_agent {name}` | INTERNAL | `invoke_agent CustomerSupportAgent` |
| `execute_tool {name}` | INTERNAL | `execute_tool get_order_status` |
| `retrieval {data source}` | CLIENT | `retrieval product-embeddings` |

Attributes used include:

- `gen_ai.operation.name`, `gen_ai.provider.name`
- `gen_ai.request.model`, `gen_ai.response.model`, `gen_ai.request.temperature`, `gen_ai.request.max_tokens`
- `gen_ai.usage.input_tokens`, `gen_ai.usage.output_tokens`
- `gen_ai.response.finish_reasons`, `gen_ai.response.id`
- `gen_ai.agent.id`, `gen_ai.agent.name`, `gen_ai.agent.description`, `gen_ai.agent.version`
- `gen_ai.conversation.id`
- `gen_ai.tool.name`, `gen_ai.tool.type`, `gen_ai.tool.call.id`, `gen_ai.tool.description`
- `gen_ai.data_source.id`, `gen_ai.embedding.dimension`

Simulated models span several providers (OpenAI, Anthropic, DeepSeek, xAI, Mistral, Cohere).

### Simulated platform

The traces describe a .NET e-commerce platform, so stack traces and library names come from the .NET ecosystem: Npgsql, StackExchange.Redis, Elasticsearch.Net, System.Net.Http, an OpenAI client and a Qdrant client. Spans cover PostgreSQL queries, Redis commands, RabbitMQ and Kafka producers and consumers, external payment, email and shipping APIs, LLM calls, vector search, agent loops, content moderation, ML scoring and feature-flag checks.

## Release artifacts

Released by pushing a version tag (see [CONTRIBUTING.md](../CONTRIBUTING.md#releasing)).

| Artifact | Where |
|---|---|
| `snowglobe-linux-amd64`, `snowglobe-linux-arm64`, `snowglobe-darwin-arm64`, `snowglobe-windows-amd64.exe` | [GitHub Releases](https://github.com/ImmersiveFusion/snowglobe/releases) |
| `immersivefusion/snowglobe:<version>` and `:latest`, for `linux/amd64` and `linux/arm64` | [Docker Hub](https://hub.docker.com/r/immersivefusion/snowglobe) |
| `github.com/ImmersiveFusion/snowglobe/cmd/snowglobe` | `go install`, Go 1.25 or later |

The image is distroless, runs as a non-root user, and sets `TRACEGEN_LOG_LEVEL=error`.
