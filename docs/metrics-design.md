# Metrics: design

This page explains why Snowglobe's OTLP metrics look the way they do. The list of metrics, their types and the flags that control them are in the [reference](reference.md#metrics).

## Everything is derived from spans

Snowglobe does not simulate metrics separately. A span processor watches the spans the scenarios already produce and derives every metric from them, at no cost to the roughly 3,000 lines of scenario code. Request duration comes from finished server spans; CPU utilization reads how many spans a service finished in the last interval; database pool occupancy tracks in-flight database spans; queue depth goes up with each producer span and down with each consumer span; token usage comes from the `gen_ai.usage.*` attributes on LLM spans.

The result is that metrics and traces agree by construction: the slow request in a histogram is a span you can open. It also makes `-no-consumers` honest. With consumers off, the backlog grows without bound because no consumer span ever decrements it, not because a simulation was told to show a backlog.

The same rule explains a gap. Snowglobe emits no cache hit ratio, because its cache spans do not record whether a lookup hit or missed. A counter pair would have to be invented rather than derived, so it waits for a span attribute.

## Why metrics are not just a third exporter

Traces and logs export per event, so their volume scales with `-level`. Metrics aggregate in process and flush on an interval. A `-level 10` run produces roughly 350 traces per second but the **same** metric volume as `-level 1`.

That is a feature. The metrics load is predictable and decoupled from the trace load, so turning metrics on does not multiply the cost of a high-rate demo grid. It also means metric volume is governed almost entirely by **series count**, which is why the cardinality budget below is the binding constraint rather than the tick rate.

## Naming: conform where a convention exists, private namespace otherwise

Two rules, and the split matters more than either rule alone.

**Where OpenTelemetry defines a metric, use its name and conform to its contract exactly.** That means
`http.server.request.duration` as a Histogram in **seconds** with the spec's recommended boundaries
`[0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10]`, carrying
`http.request.method` and `url.scheme`, plus `http.response.status_code`, `http.route`, and `error.type`
where applicable. Emitting that name in milliseconds would make every OTel-aware dashboard misread it by
1000x. Conformance is not stylistic here, it is the whole point of using the reserved name.

**Everything else goes under a `tracegen.` prefix.** The spec's guidance for names outside the
conventions is to prefix with a reverse domain or an application name unique within the organisation,
and it explicitly warns against extending an existing OTel namespace with a non-standard metric. So
queue depth becomes `tracegen.messaging.queue.depth`, not `messaging.queue.depth`.

The prefix keeps the old product name on purpose. A metric name is a wire contract:
renaming it to `snowglobe.` would break every dashboard, alert and recording rule already
keyed on it, for no gain a reader can see. Do not sweep it during a rename.

Instrument names use dots. Do not pre-normalise to underscores: some backends preserve dots to the query
surface and some translate them, and that is the backend's job, not the producer's.

## The four layers

### Layer 0: request and messaging metrics

The HTTP request metrics come straight from finished spans, with no change to the scenario logic. The attribute set is an explicit allowlist built at the instrument, never a copy of the span's attributes. Spans carry `user.id`, `order_id` and `session_id`; those are cardinality bombs and never reach a metric.

The semantic-convention messaging metrics come from producer and consumer spans the same way. They count messages, not spans: a batch publish adds its batch size, and queue depth moves by the same count. Every consumer in Snowglobe is push-based, so each process span is one delivery: it counts the consumed message and times the processing. The destination is safe as a label because every scenario names a fixed queue.

Within each trace, producers and consumers balance per destination, apart from the messages a scenario drops on purpose. That balance is what lets a dashboard read "sent minus consumed" as a real loss count instead of a number that sits below zero on a healthy grid, so a test holds it for every scenario.

The meter resource carries the v1.26.0 schema URL the rest of the generator uses, while the messaging names come from the v1.28.0 messaging convention (v1.26 called the producer counter `messaging.publish.messages`). Moving the schema URL is a separate change across every signal.

### Layer 1: infrastructure metrics

The genuinely new signal, and the reason to emit metrics at all: CPU, memory, connection pools and queue depth describe state that spans structurally cannot carry.

**Ratios are emitted as counter pairs, not gauges.** Ratios do not aggregate: averaging a ratio gauge across pods gives an answer that is wrong in a way nobody notices. Emit the parts and let the query divide. That is the shape a cache hit metric would take if cache spans ever record hits and misses.

**`-no-consumers` is the standout case.** With consumers disabled, `tracegen.messaging.queue.depth` climbs without bound while the trace graph continues to look busy and healthy. That is a story traces alone can only imply, and it is the clearest demonstration of why a metrics signal earns its place next to them.

### Layer 2: GenAI metrics

Bounded, cheap, and aligned with the GenAI semantic conventions the AI scenarios already follow on the trace side. Token counts already exist as span attributes, so these metrics are a projection of data Snowglobe already produces rather than new simulation. Cardinality is naturally small: 9 chat models across 5 providers and a handful of operations.

### Layer 3: an emission oracle, off by default

Snowglobe occupies a position no real producer does: it knows the correct answer. When a scenario runs, it knows exactly how many spans it created, for which service, with which outcome.

The `tracegen.spans.emitted` counter makes that knowledge queryable. Diffing it against whatever the receiving pipeline reports answers one specific question: **did every span that was sent get counted, exactly once?**

That is a delivery-integrity check, not a duplicate request metric. Because it compares **totals** rather than histogram shapes, it needs no bucket-for-bucket alignment with anything downstream. It is off unless you pass `-metrics-verify`: an oracle nobody queries is just cardinality.

## Cardinality budget

**This is the binding constraint, and it deserves more care than the metric list.**

Metric backends commonly bill per active series, and an OTLP push path typically has no cardinality
control anywhere between the producer and the bill. Nothing downstream will protect a careless label.

The series count for the request metrics is roughly:

```text
services x routes x methods x statuses    (instance id off)
pods     x routes x methods x statuses    (instance id on)
```

At `-complexity heavy` that is 28 services or 57 to 105 pods against the same per-service dimensions, so
enabling `service.instance.id` multiplies the series count by roughly the average pods per service.
Against a real deployment where a service commonly has one or two instances, Snowglobe would be an
outlier by an order of magnitude, across however many grids are running.

Therefore:

- **`service.instance.id` is left off metrics by default.** The resource fixes series identity, so meter providers are per service unless you opt in with `-metrics-instance-id`, for when per-pod resolution is the thing being demonstrated. This is a deliberate divergence from the trace and log resources, which keep it.
- **`http.route` is always templated.** A raw path mints one series per path.
- **Histogram boundaries are explicit.** The SDK's default layout is retained per active series, which turns a cardinality problem into a memory problem.

Messaging adds little. Driving every scenario gives 24 combinations of service, role, system, operation
and destination. With `error.type` on failures that is at most about 48 counter series, and the consumer
half of them as `messaging.process.duration` histograms of 14 boundaries. `-metrics-instance-id`
multiplies that by the pods per service, as for every other metric.

These figures are counted from the scenarios, not observed on a live endpoint. The real series count has not yet been measured.

## Aggregation temporality

Snowglobe emits cumulative temporality by default (the Go SDK default) and delta on request.

Being able to switch is not gold-plating. Prometheus-backed stores are cumulative-native: `rate()` and `increase()`
compute last-minus-first with counter-reset detection, so delta samples yield zeros and phantom reset
spikes rather than an error. Meanwhile some OTLP ingest guidance asks producers for delta and tells
cumulative producers to insert a `cumulativetodelta` processor.

Which behaviour a given endpoint actually implements is frequently undocumented. A controllable producer
that can emit either shape on demand is the cheapest way to settle it empirically, which is a genuinely
useful thing for this tool to be.
