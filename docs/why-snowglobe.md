# Why Snowglobe

This page explains why Snowglobe exists, where it sits next to other trace generators, and the reasoning behind its AI spans. For flags and outputs, see the [reference](reference.md).

## The gap it fills

When Snowglobe was built, trace generators fell into two groups:

1. **Flat span generators** such as `telemetrygen` and `tracepusher`. They produce uniform spans with no service topology. They are the right tool for load.
2. **Full demo applications** such as the OpenTelemetry Astronomy Shop and Jaeger HotROD. They produce realistic traces, but you have to deploy and run several containers to get them.

Neither group generated **AI agentic traces**, and tools that specialise in LLM observability (Langfuse, LangSmith, Helicone, Arize, Traceloop and others) track token usage, model calls and agent tool calls without the surrounding distributed system.

Snowglobe sits between the two groups: one binary that produces a whole topology, with failures you can inject, and with AI agent spans next to traditional microservice spans in the same trace graph. That lets you check whether a platform can show both kinds of workload together.

Most trace generators also go quiet over time: the SDKs move and the project stops building. Snowglobe is maintained, and staying maintained is part of its purpose.

## How it compares

The Snowglobe column comes from its source. The other columns describe those tools as they were assessed when Snowglobe was designed and may have changed since.

| Capability | Snowglobe | OTel telemetrygen | OTel Astronomy Shop | Jaeger HotROD | k6 + xk6-tracing |
|---|:---:|:---:|:---:|:---:|:---:|
| Single binary, no other infrastructure | Yes | 1 binary | 15+ containers, ~6 GB | 4 containers | k6 plus an extension |
| Services | 28 | 1 | ~22 | 4 | User-defined |
| Simulated pod instances | 24 to 105 | 0 | 1 per service | 0 | 0 |
| Scenario flows | 20 | 0 | ~10 | 1 | User-defined |
| AI agentic scenarios | 4 | No | No | No | No |
| OTel GenAI conventions | Yes | No | No | No | No |
| Agent tool call traces | Yes | No | No | No | No |
| RAG pipeline traces | Yes | No | No | No | No |
| Diamond dependencies | Yes | No | Implicit | No | No |
| Scatter-gather | Yes | No | No | No | No |
| Lost messages | Yes | No | No | No | No |
| Dead consumer mode | Yes | No | No | No | No |
| Saga compensation | Yes | No | No | No | No |
| Retry storms | Yes | No | No | No | No |
| Timeout cascade | Yes | No | No | No | No |
| LLM failure injection | Yes | No | No | No | No |
| Tunable error rate | 0 to 10 | No | Fixed | No | No |
| Tunable trace rate | ~2 to ~350 traces/s | Rate flag | Locust | Fixed | k6 virtual users |
| Headless flows (webhook, cron) | 3 | No | No | No | No |
| Startup time | Under 1 s | Under 1 s | 3 to 5 min | 30 s | Under 5 s |

**If you need load, use `telemetrygen`. If you need something that looks like a production incident, use Snowglobe.**

## It is not built for one backend

Snowglobe sends plain OTLP over gRPC, so any receiver that accepts it works: an OpenTelemetry Collector, Datadog, DeepCube, Elastic, Grafana Tempo, Honeycomb, Jaeger, New Relic, Splunk Observability and others. LLM observability tools that accept OTel input, such as Langfuse, Arize Phoenix and Traceloop (OpenLLMetry), can read the AI spans.

That list is alphabetical on purpose. DeepCube, Immersive Fusion's 3D observability product, is one consumer among many, and Snowglobe is not built to favour it.

## Design decisions

### Why AI agentic scenarios

LLM observability tools focus on LLM workloads, and traditional APM platforms add LLM features to existing products. A platform that claims to handle both needs test data with both in one trace. Snowglobe produces traditional distributed traces and AI agentic traces from the same binary, with the same telemetry signals that LLM observability tools track (tokens, models, agent and tool calls).

### Why model the spans on Microsoft Semantic Kernel and Agent Framework

Semantic Kernel and Agent Framework are widely used .NET AI frameworks, and their OpenTelemetry instrumentation centres on three span types: `invoke_agent {name}`, `chat {model}` and `execute_tool {function}`. Snowglobe's AI scenarios use the same names and shapes, so a platform can be tested against traces that look like a real .NET AI workload. The rest of the simulated platform is .NET as well, which is why stack traces and library names come from that ecosystem.

### Why the OTel GenAI semantic conventions

The [OTel GenAI semantic conventions](https://opentelemetry.io/docs/specs/semconv/gen-ai/) are being adopted across the ecosystem: Langfuse SDK v3 is OTel-native, LangSmith and Arize Phoenix accept OTel, and Traceloop's OpenLLMetry conventions fed into the official specification. Building on the conventions keeps the generated traces readable by every tool that adopts them.

### Why metrics come from spans

Metrics are derived from the spans Snowglobe already produces rather than generated separately, so a metric and a trace never disagree: the slow request in a histogram is a span you can open. The full reasoning, with naming, cardinality and temporality, is in [metrics-design.md](metrics-design.md).

## Sources

| Source | What it informed |
|---|---|
| [OTel GenAI semantic conventions](https://opentelemetry.io/docs/specs/semconv/gen-ai/) | Attribute names, span conventions, operation types |
| [OTel GenAI agent spans](https://opentelemetry.io/docs/specs/semconv/gen-ai/gen-ai-agent-spans/) | `invoke_agent` and `execute_tool` conventions |
| [OTel GenAI attribute registry](https://opentelemetry.io/docs/specs/semconv/registry/attributes/gen-ai/) | The `gen_ai.*` attribute list and types |
| [Semantic Kernel observability](https://learn.microsoft.com/en-us/semantic-kernel/concepts/enterprise-readiness/observability/) | Activity sources, metrics, `gen_ai` attribute usage |
| [Agent Framework observability](https://learn.microsoft.com/en-us/agent-framework/agents/observability) | Span shapes for `invoke_agent`, `chat`, `execute_tool` |
| [Langfuse OpenTelemetry integration](https://langfuse.com/integrations/native/opentelemetry) | OTel-native SDK v3, attribute expectations |
| [Traceloop OpenLLMetry](https://github.com/traceloop/openllmetry) | GenAI conventions adopted into the specification |
