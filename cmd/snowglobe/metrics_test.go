package main

import (
	"context"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func TestSpanMethodBoundsTheLabel(t *testing.T) {
	// http.request.method must stay bounded: an unbounded verb would mint one
	// series per value a client cares to invent.
	cases := []struct {
		name  string
		attrs []attribute.KeyValue
		want  string
	}{
		{"known verb", []attribute.KeyValue{attribute.String("http.request.method", "GET")}, "GET"},
		{"another known verb", []attribute.KeyValue{attribute.String("http.request.method", "PATCH")}, "PATCH"},
		{"unknown verb", []attribute.KeyValue{attribute.String("http.request.method", "FROBNICATE")}, "_OTHER"},
		{"injection attempt", []attribute.KeyValue{attribute.String("http.request.method", "' OR 1=1")}, "_OTHER"},
		{"absent", nil, "_OTHER"},
		{"empty", []attribute.KeyValue{attribute.String("http.request.method", "")}, "_OTHER"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := spanMethod(c.attrs); got != c.want {
				t.Fatalf("spanMethod(%v) = %q, want %q", c.attrs, got, c.want)
			}
		})
	}
}

func TestSpanMethodIsCaseSensitiveToTheAllowlist(t *testing.T) {
	// Tracegen emits uppercase verbs. A lowercase one is not silently accepted:
	// letting case through would double the series for every route.
	attrs := []attribute.KeyValue{attribute.String("http.request.method", "get")}
	if got := spanMethod(attrs); got != "_OTHER" {
		t.Fatalf("spanMethod(get) = %q, want _OTHER", got)
	}
}

func TestAttrValue(t *testing.T) {
	attrs := []attribute.KeyValue{
		attribute.String("http.route", "/users/{id}"),
		attribute.String("db.system.name", "postgresql"),
		attribute.Int("http.response.status_code", 200),
	}
	if got := attrValue(attrs, "http.route"); got != "/users/{id}" {
		t.Fatalf("attrValue(http.route) = %q", got)
	}
	if got := attrValue(attrs, "missing"); got != "" {
		t.Fatalf("attrValue(missing) = %q, want empty", got)
	}
}

func TestAttrInt(t *testing.T) {
	attrs := []attribute.KeyValue{attribute.Int("http.response.status_code", 503)}
	if got := attrInt(attrs, "http.response.status_code"); got != 503 {
		t.Fatalf("attrInt = %d, want 503", got)
	}
	// Absent returns the zero value, which recordServerRequest treats as "no
	// status code" and omits from the attribute set rather than reporting a 0.
	if got := attrInt(attrs, "missing"); got != 0 {
		t.Fatalf("attrInt(missing) = %d, want 0", got)
	}
}

func TestTemporalitySelectorFollowsTheFlag(t *testing.T) {
	// Prometheus-backed stores are cumulative-native; some OTLP paths ask for
	// delta. Getting this backwards yields zeros and phantom reset spikes rather
	// than an error, so it is worth pinning.
	orig := metricsDelta
	t.Cleanup(func() { metricsDelta = orig })

	metricsDelta = false
	if got := temporalitySelector(sdkmetric.InstrumentKindCounter); got != metricdata.CumulativeTemporality {
		t.Fatalf("default temporality = %v, want cumulative", got)
	}

	metricsDelta = true
	if got := temporalitySelector(sdkmetric.InstrumentKindCounter); got != metricdata.DeltaTemporality {
		t.Fatalf("delta temporality = %v, want delta", got)
	}
}

func TestQueueForIsStableAndConcurrencySafe(t *testing.T) {
	// Queue depth is incremented and decremented from the span processor, which
	// runs on every scenario goroutine at once.
	sm := &serviceMetrics{queueDepth: map[string]*atomic.Int64{}}

	first := sm.queueFor("orders.created")
	second := sm.queueFor("orders.created")
	if first != second {
		t.Fatal("queueFor returned a different counter for the same destination")
	}

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sm.queueFor("orders.created").Add(1)
			sm.queueFor("inventory.reserve").Add(1)
		}()
	}
	wg.Wait()

	if got := sm.queueFor("orders.created").Load(); got != 50 {
		t.Fatalf("orders.created depth = %d, want 50", got)
	}
	if got := sm.queueFor("inventory.reserve").Load(); got != 50 {
		t.Fatalf("inventory.reserve depth = %d, want 50", got)
	}
}

func TestMetricsLookupsAreNilWhenDisabled(t *testing.T) {
	// Every recording path checks for nil, so disabling metrics must produce nil
	// rather than an empty instrument set that would panic on use.
	orig := metricsDisabled
	t.Cleanup(func() { metricsDisabled = orig })

	metricsDisabled = true
	if sm := metricsFor("web-frontend"); sm != nil {
		t.Fatal("metricsFor returned non-nil with metrics disabled")
	}
	if sm := metricsForKey("web-frontend"); sm != nil {
		t.Fatal("metricsForKey returned non-nil with metrics disabled")
	}
}

func TestMetricsForUnknownServiceIsNil(t *testing.T) {
	// Services outside the active complexity tier are never registered. The
	// recording paths must tolerate that, the way tracer() returns a noop.
	orig := metricsDisabled
	t.Cleanup(func() { metricsDisabled = orig })
	metricsDisabled = false

	if sm := metricsFor("service-that-does-not-exist"); sm != nil {
		t.Fatal("metricsFor returned non-nil for an unregistered service")
	}
}

// registerTestMetrics wires a serviceMetrics backed by a manual reader, so a
// test can drive real spans through the processor and read back what the
// derivation actually produced.
func registerTestMetrics(t *testing.T, key string) (*sdkmetric.ManualReader, *serviceMetrics) {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	sm := newServiceMetrics(mp.Meter("test"))

	metricsMu.Lock()
	metricsPool[key] = sm
	metricsMu.Unlock()
	t.Cleanup(func() {
		metricsMu.Lock()
		delete(metricsPool, key)
		metricsMu.Unlock()
	})
	return reader, sm
}

// findMetric returns the named metric from a collected resource, or nil.
func findMetric(rm *metricdata.ResourceMetrics, name string) *metricdata.Metrics {
	for i := range rm.ScopeMetrics {
		for j := range rm.ScopeMetrics[i].Metrics {
			if rm.ScopeMetrics[i].Metrics[j].Name == name {
				return &rm.ScopeMetrics[i].Metrics[j]
			}
		}
	}
	return nil
}

func TestServerSpanDerivesRequestDuration(t *testing.T) {
	// The whole point of deriving rather than hand-instrumenting: a scenario span
	// produces the metric with no scenario code involved.
	orig := metricsDisabled
	t.Cleanup(func() { metricsDisabled = orig })
	metricsDisabled = false

	reader, _ := registerTestMetrics(t, "svc-under-test")

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(metricSpanProcessor{key: "svc-under-test"}))
	_, span := tp.Tracer("t").Start(context.Background(), "POST /api/v2/orders",
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(
			attribute.String("http.request.method", "POST"),
			attribute.String("http.route", "/api/v2/orders"),
			attribute.Int("http.response.status_code", 200),
			attribute.String("user.id", "usr_000123"), // must NOT reach the metric
		))
	span.End()

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}

	m := findMetric(&rm, "http.server.request.duration")
	if m == nil {
		t.Fatal("http.server.request.duration was not recorded")
	}
	if m.Unit != "s" {
		t.Fatalf("unit = %q, want s (a milliseconds histogram under this name is misread by 1000x)", m.Unit)
	}

	hist, ok := m.Data.(metricdata.Histogram[float64])
	if !ok {
		t.Fatalf("data type = %T, want Histogram[float64]", m.Data)
	}
	if len(hist.DataPoints) != 1 {
		t.Fatalf("data points = %d, want 1", len(hist.DataPoints))
	}

	dp := hist.DataPoints[0]
	if dp.Count != 1 {
		t.Fatalf("count = %d, want 1", dp.Count)
	}

	got := map[string]string{}
	for _, kv := range dp.Attributes.ToSlice() {
		got[string(kv.Key)] = kv.Value.Emit()
	}
	for k, want := range map[string]string{
		"http.request.method":       "POST",
		"http.route":                "/api/v2/orders",
		"http.response.status_code": "200",
	} {
		if got[k] != want {
			t.Errorf("attribute %s = %q, want %q", k, got[k], want)
		}
	}
	// The cardinality guard: span attributes are NOT copied onto the metric.
	if _, leaked := got["user.id"]; leaked {
		t.Error("user.id leaked onto the metric; that is one series per user")
	}
}

func TestSpanWithoutTemplatedRouteIsNotRecorded(t *testing.T) {
	// No templated route means no safe series to emit. Recording the raw path
	// instead would mint one series per URL.
	orig := metricsDisabled
	t.Cleanup(func() { metricsDisabled = orig })
	metricsDisabled = false

	reader, _ := registerTestMetrics(t, "svc-no-route")

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(metricSpanProcessor{key: "svc-no-route"}))
	_, span := tp.Tracer("t").Start(context.Background(), "GET /orders/12345",
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(attribute.String("http.request.method", "GET")))
	span.End()

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}
	if m := findMetric(&rm, "http.server.request.duration"); m != nil {
		t.Fatal("recorded a duration for a span with no templated route")
	}
}

func TestMessagingSpansMoveQueueDepth(t *testing.T) {
	// This is what makes -no-consumers legible: publish increments, receive
	// decrements, so a dead consumer shows up as an unbounded backlog.
	orig := metricsDisabled
	t.Cleanup(func() { metricsDisabled = orig })
	metricsDisabled = false

	_, sm := registerTestMetrics(t, "svc-messaging")
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(metricSpanProcessor{key: "svc-messaging"}))

	// name is the free-text system verb; type is the registered enum the
	// derivation classifies on (send/process, not publish/receive).
	emit := func(op string) {
		opType := map[string]string{"publish": "send", "receive": "process"}[op]
		_, s := tp.Tracer("t").Start(context.Background(), "msg",
			trace.WithAttributes(
				attribute.String("messaging.destination.name", "orders.created"),
				attribute.String("messaging.operation.name", op),
				attribute.String("messaging.operation.type", opType)))
		s.End()
	}

	for i := 0; i < 5; i++ {
		emit("publish")
	}
	if got := sm.queueFor("orders.created").Load(); got != 5 {
		t.Fatalf("after 5 publishes depth = %d, want 5", got)
	}

	emit("receive")
	emit("receive")
	if got := sm.queueFor("orders.created").Load(); got != 3 {
		t.Fatalf("after 2 receives depth = %d, want 3", got)
	}
}

func TestGenAISpanDerivesTokenUsage(t *testing.T) {
	// The AI scenarios already stamp these on the span, so the metric needs no
	// scenario changes and cannot disagree with the trace.
	orig := metricsDisabled
	t.Cleanup(func() { metricsDisabled = orig })
	metricsDisabled = false

	reader, _ := registerTestMetrics(t, "llm-gateway-test")
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(metricSpanProcessor{key: "llm-gateway-test"}))

	_, span := tp.Tracer("t").Start(context.Background(), "chat gpt-5.4",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("gen_ai.operation.name", "chat"),
			attribute.String("gen_ai.provider.name", "openai"),
			attribute.String("gen_ai.request.model", "gpt-5.4"),
			attribute.Int("gen_ai.usage.input_tokens", 1200),
			attribute.Int("gen_ai.usage.output_tokens", 340),
		))
	span.End()

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}

	m := findMetric(&rm, "gen_ai.client.token.usage")
	if m == nil {
		t.Fatal("gen_ai.client.token.usage was not recorded")
	}
	hist, ok := m.Data.(metricdata.Histogram[int64])
	if !ok {
		t.Fatalf("data type = %T, want Histogram[int64]", m.Data)
	}
	// One series for input tokens, one for output.
	if len(hist.DataPoints) != 2 {
		t.Fatalf("data points = %d, want 2 (input and output)", len(hist.DataPoints))
	}

	sums := map[string]int64{}
	for _, dp := range hist.DataPoints {
		for _, kv := range dp.Attributes.ToSlice() {
			if kv.Key == "gen_ai.token.type" {
				sums[kv.Value.Emit()] = dp.Sum
			}
		}
	}
	if sums["input"] != 1200 {
		t.Errorf("input tokens = %d, want 1200", sums["input"])
	}
	if sums["output"] != 340 {
		t.Errorf("output tokens = %d, want 340", sums["output"])
	}
}

// collect reads everything the manual reader holds.
func collect(t *testing.T, reader *sdkmetric.ManualReader) *metricdata.ResourceMetrics {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}
	return &rm
}

// counterPoints returns a messaging counter's data points keyed by their
// attributes, rendered as "k=v,k=v" in attribute order, after checking the
// instrument contract: a monotonic sum in {message}.
func counterPoints(t *testing.T, rm *metricdata.ResourceMetrics, name string) map[string]int64 {
	t.Helper()
	m := findMetric(rm, name)
	if m == nil {
		return nil
	}
	if m.Unit != "{message}" {
		t.Fatalf("%s unit = %q, want {message}", name, m.Unit)
	}
	sum, ok := m.Data.(metricdata.Sum[int64])
	if !ok {
		t.Fatalf("%s data type = %T, want Sum[int64]", name, m.Data)
	}
	if !sum.IsMonotonic {
		t.Fatalf("%s is not monotonic; semconv defines it as a Counter", name)
	}
	out := map[string]int64{}
	for _, dp := range sum.DataPoints {
		key := ""
		for i, kv := range dp.Attributes.ToSlice() {
			if i > 0 {
				key += ","
			}
			key += string(kv.Key) + "=" + kv.Value.Emit()
		}
		out[key] += dp.Value
	}
	return out
}

func total(points map[string]int64) int64 {
	var n int64
	for _, v := range points {
		n += v
	}
	return n
}

// messagingSpan finishes one span through the processor with the given kind and
// attributes, lasting exactly took, and optionally marks it failed.
func messagingSpan(tp *sdktrace.TracerProvider, kind trace.SpanKind, failed bool, took time.Duration, attrs ...attribute.KeyValue) {
	start := time.Unix(1_700_000_000, 0)
	_, s := tp.Tracer("t").Start(context.Background(), "msg",
		trace.WithSpanKind(kind), trace.WithAttributes(attrs...), trace.WithTimestamp(start))
	if failed {
		s.SetStatus(codes.Error, "boom")
	}
	s.End(trace.WithTimestamp(start.Add(took)))
}

func publishAttrs(dest string, extra ...attribute.KeyValue) []attribute.KeyValue {
	return append([]attribute.KeyValue{
		attribute.String("messaging.system", "rabbitmq"),
		attribute.String("messaging.operation.name", "publish"),
		attribute.String("messaging.operation.type", "send"),
		attribute.String("messaging.destination.name", dest),
	}, extra...)
}

func receiveAttrs(dest string, extra ...attribute.KeyValue) []attribute.KeyValue {
	return append([]attribute.KeyValue{
		attribute.String("messaging.system", "rabbitmq"),
		attribute.String("messaging.operation.name", "receive"),
		attribute.String("messaging.operation.type", "process"),
		attribute.String("messaging.destination.name", dest),
	}, extra...)
}

func newMessagingTest(t *testing.T, key string) (*sdkmetric.ManualReader, *serviceMetrics, *sdktrace.TracerProvider) {
	t.Helper()
	orig := metricsDisabled
	t.Cleanup(func() { metricsDisabled = orig })
	metricsDisabled = false
	reader, sm := registerTestMetrics(t, key)
	return reader, sm, sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(metricSpanProcessor{key: key}))
}

const rabbitOrders = "messaging.destination.name=orders.created,messaging.operation.name=%s,messaging.system=rabbitmq"

func TestPublishSpanDerivesSentMessages(t *testing.T) {
	// The scenarios sent messaging spans but no messaging metric, so a messaging
	// dashboard fed by Snowglobe stayed empty.
	reader, _, tp := newMessagingTest(t, "svc-sent")

	messagingSpan(tp, trace.SpanKindProducer, false, time.Millisecond,
		publishAttrs("orders.created", attribute.String("messaging.message.id", "msg-0001"))...)

	rm := collect(t, reader)
	points := counterPoints(t, rm, "messaging.client.sent.messages")
	want := fmt.Sprintf(rabbitOrders, "publish")
	if len(points) != 1 || points[want] != 1 {
		t.Fatalf("sent points = %v, want {%s: 1}; the message id must not reach the metric", points, want)
	}
	if n := total(counterPoints(t, rm, "messaging.client.consumed.messages")); n != 0 {
		t.Fatalf("a publish counted %d consumed messages", n)
	}
}

func TestBatchCountsMessagesNotSpans(t *testing.T) {
	// semconv counts messages: one batch span of four is four sent messages, and
	// queue depth agrees with the counter.
	reader, sm, tp := newMessagingTest(t, "svc-batch")

	messagingSpan(tp, trace.SpanKindProducer, false, time.Millisecond,
		publishAttrs("notifications.digest", attribute.Int("messaging.batch.message_count", 4))...)

	if got := total(counterPoints(t, collect(t, reader), "messaging.client.sent.messages")); got != 4 {
		t.Fatalf("sent = %d, want 4", got)
	}
	if got := sm.queueFor("notifications.digest").Load(); got != 4 {
		t.Fatalf("queue depth = %d, want 4, matching the sent counter", got)
	}

	messagingSpan(tp, trace.SpanKindConsumer, false, time.Millisecond,
		receiveAttrs("notifications.digest", attribute.Int("messaging.batch.message_count", 3))...)
	if got := sm.queueFor("notifications.digest").Load(); got != 1 {
		t.Fatalf("queue depth after consuming 3 = %d, want 1", got)
	}
}

func TestProcessSpanDerivesConsumedAndDuration(t *testing.T) {
	reader, _, tp := newMessagingTest(t, "svc-consumed")

	messagingSpan(tp, trace.SpanKindConsumer, false, 250*time.Millisecond, receiveAttrs("orders.created")...)

	rm := collect(t, reader)
	points := counterPoints(t, rm, "messaging.client.consumed.messages")
	want := fmt.Sprintf(rabbitOrders, "receive")
	if len(points) != 1 || points[want] != 1 {
		t.Fatalf("consumed points = %v, want {%s: 1}", points, want)
	}
	if n := total(counterPoints(t, rm, "messaging.client.sent.messages")); n != 0 {
		t.Fatalf("a consume counted %d sent messages", n)
	}

	m := findMetric(rm, "messaging.process.duration")
	if m == nil {
		t.Fatal("messaging.process.duration was not recorded")
	}
	if m.Unit != "s" {
		t.Fatalf("unit = %q, want s", m.Unit)
	}
	hist, ok := m.Data.(metricdata.Histogram[float64])
	if !ok || len(hist.DataPoints) != 1 || hist.DataPoints[0].Count != 1 {
		t.Fatalf("process duration = %+v, want one point with one observation", m.Data)
	}
	if got := hist.DataPoints[0].Sum; got != 0.25 {
		t.Fatalf("duration = %v, want 0.25 (seconds, not milliseconds)", got)
	}
	wantBounds := []float64{0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10}
	if !reflect.DeepEqual(hist.DataPoints[0].Bounds, wantBounds) {
		t.Fatalf("bounds = %v, want the semconv layout %v", hist.DataPoints[0].Bounds, wantBounds)
	}
}

func TestSentMinusConsumedIsTheBacklog(t *testing.T) {
	// A dashboard reads sent minus consumed as lost messages. Five
	// publishes and two receives must read as a backlog of three.
	reader, _, tp := newMessagingTest(t, "svc-backlog")

	for i := 0; i < 5; i++ {
		messagingSpan(tp, trace.SpanKindProducer, false, time.Millisecond, publishAttrs("orders.created")...)
	}
	for i := 0; i < 2; i++ {
		messagingSpan(tp, trace.SpanKindConsumer, false, time.Millisecond, receiveAttrs("orders.created")...)
	}

	rm := collect(t, reader)
	sent := total(counterPoints(t, rm, "messaging.client.sent.messages"))
	consumed := total(counterPoints(t, rm, "messaging.client.consumed.messages"))
	if sent != 5 || consumed != 2 {
		t.Fatalf("sent = %d, consumed = %d, want 5 and 2", sent, consumed)
	}
}

func TestMessagingSpanWithoutSystemEmitsNoSemconvMetric(t *testing.T) {
	// messaging.system is Required; a series without it joins nothing. Queue
	// depth, which needs only the destination, still moves.
	reader, sm, tp := newMessagingTest(t, "svc-nosystem")

	messagingSpan(tp, trace.SpanKindProducer, false, time.Millisecond,
		attribute.String("messaging.operation.type", "send"),
		attribute.String("messaging.destination.name", "orders.created"))

	if n := total(counterPoints(t, collect(t, reader), "messaging.client.sent.messages")); n != 0 {
		t.Fatalf("sent = %d with no messaging.system, want none", n)
	}
	if got := sm.queueFor("orders.created").Load(); got != 1 {
		t.Fatalf("queue depth = %d, want 1", got)
	}
}

func TestMissingOperationNameTakesTheRole(t *testing.T) {
	// messaging.operation.name is Required. A producer or consumer that names only
	// its destination (the Kafka analytics producers, the saga consumers) lands on
	// its role, never on _OTHER; a send-typed span of the default kind still sends.
	reader, _, tp := newMessagingTest(t, "svc-noop")
	kafka := attribute.String("messaging.system", "kafka")
	dest := attribute.String("messaging.destination.name", "analytics.events")

	messagingSpan(tp, trace.SpanKindProducer, false, time.Millisecond, kafka, dest)
	messagingSpan(tp, trace.SpanKindInternal, false, time.Millisecond, kafka, dest,
		attribute.String("messaging.operation.type", "send"))
	messagingSpan(tp, trace.SpanKindConsumer, false, time.Millisecond, kafka, dest)

	rm := collect(t, reader)
	const key = "messaging.destination.name=analytics.events,messaging.operation.name=%s,messaging.system=kafka"
	if got := counterPoints(t, rm, "messaging.client.sent.messages"); got[fmt.Sprintf(key, "send")] != 2 || len(got) != 1 {
		t.Fatalf("sent points = %v, want {%s: 2}", got, fmt.Sprintf(key, "send"))
	}
	if got := counterPoints(t, rm, "messaging.client.consumed.messages"); got[fmt.Sprintf(key, "process")] != 1 || len(got) != 1 {
		t.Fatalf("consumed points = %v, want {%s: 1}", got, fmt.Sprintf(key, "process"))
	}
}

func TestMessagingLabelsAreBounded(t *testing.T) {
	// An unknown system or operation verb becomes _OTHER, so a typo or a new
	// client cannot widen the series.
	reader, _, tp := newMessagingTest(t, "svc-bounded")

	messagingSpan(tp, trace.SpanKindProducer, false, time.Millisecond,
		attribute.String("messaging.system", "carrier-pigeon"),
		attribute.String("messaging.operation.name", "launch"),
		attribute.String("messaging.operation.type", "send"),
		attribute.String("messaging.destination.name", "orders.created"))

	points := counterPoints(t, collect(t, reader), "messaging.client.sent.messages")
	want := "messaging.destination.name=orders.created,messaging.operation.name=_OTHER,messaging.system=_OTHER"
	if points[want] != 1 {
		t.Fatalf("sent points = %v, want {%s: 1}", points, want)
	}
}

func TestFailedProcessCarriesErrorType(t *testing.T) {
	// error.type is Conditionally Required when the operation failed.
	reader, _, tp := newMessagingTest(t, "svc-failed")

	messagingSpan(tp, trace.SpanKindConsumer, true, time.Millisecond, receiveAttrs("orders.created")...)

	points := counterPoints(t, collect(t, reader), "messaging.client.consumed.messages")
	want := "error.type=_OTHER," + fmt.Sprintf(rabbitOrders, "receive")
	if points[want] != 1 {
		t.Fatalf("consumed points = %v, want {%s: 1}", points, want)
	}
}

func TestEveryScenarioBalancesItsQueues(t *testing.T) {
	// A dashboard reads sent minus consumed as lost messages. Within every trace
	// (one run of one scenario), per destination, consumers may take fewer messages
	// than were sent (a scenario drops one on purpose) but never more, and nothing
	// is consumed from a queue that trace did not publish to. Either would put a
	// healthy grid's "lost" chart below zero. Checked per trace, not summed across
	// flows, so one flow's deliberate drops cannot hide another flow's surplus.
	type key struct{ trace, dest string }
	sent, consumed := map[key]int64{}, map[key]int64{}
	consumedAnywhere := map[string]bool{}
	series := map[string]bool{}
	for _, s := range recordedSpans(t) {
		role, dest := messagingRole(s.SpanKind(), s.Attributes())
		k := key{s.SpanContext().TraceID().String(), dest}
		switch role {
		case roleSend:
			sent[k] += messageCount(s.Attributes())
		case roleProcess:
			consumed[k] += messageCount(s.Attributes())
			consumedAnywhere[dest] = true
		default:
			continue
		}
		system, _ := attrOf(s, "messaging.system")
		op, _ := attrOf(s, "messaging.operation.name")
		series[s.InstrumentationScope().Name+"|"+role+"|"+system.Emit()+"|"+op.Emit()+"|"+dest] = true
	}
	if len(consumed) == 0 {
		t.Fatal("no scenario consumed a message; the recorder saw no messaging spans")
	}
	bad := map[string]int{}
	for k, n := range consumed {
		switch {
		case sent[k] == 0:
			bad[k.dest+": consumed in a trace that never sent it"]++
		case n > sent[k]:
			bad[k.dest+": consumed more than its trace sent"]++
		}
	}
	// The other direction: with consumers on, every queue some flow publishes to
	// is read by some flow, so no sent series is a permanent "lost".
	for k := range sent {
		if !consumedAnywhere[k.dest] {
			bad[k.dest+": sent, never consumed by any scenario"]++
		}
	}
	reportViolations(t, bad, "messaging balance")
	t.Logf("messaging (service, role, system, operation, destination) combinations: %d", len(series))
}

func TestDrainNeverGoesBelowZero(t *testing.T) {
	var depth atomic.Int64
	depth.Store(2)
	drain(&depth, 5)
	if got := depth.Load(); got != 0 {
		t.Fatalf("drain(2 by 5) = %d, want 0", got)
	}
	drain(&depth, 1)
	if got := depth.Load(); got != 0 {
		t.Fatalf("drain of an empty queue = %d, want 0", got)
	}
}

func TestDrainIsSafeUnderConcurrentPublishAndConsume(t *testing.T) {
	// The processor runs on every scenario goroutine: a hundred publishes of one
	// and a hundred consumes of one leave an empty queue, whatever the interleave,
	// as long as each consume sees a message to take.
	var depth atomic.Int64
	depth.Store(100)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); depth.Add(1) }()
		go func() { defer wg.Done(); drain(&depth, 1) }()
	}
	wg.Wait()
	if got := depth.Load(); got != 100 {
		t.Fatalf("depth = %d, want 100 (100 + 100 published - 100 consumed)", got)
	}
}

func TestBatchConsumeCountsEveryMessage(t *testing.T) {
	reader, _, tp := newMessagingTest(t, "svc-batch-consume")

	messagingSpan(tp, trace.SpanKindConsumer, false, time.Millisecond,
		receiveAttrs("notifications.digest", attribute.Int("messaging.batch.message_count", 3))...)

	if got := total(counterPoints(t, collect(t, reader), "messaging.client.consumed.messages")); got != 3 {
		t.Fatalf("consumed = %d, want 3", got)
	}
}

func TestDeclaredTypeDecidesBeforeKind(t *testing.T) {
	// A declared operation type wins over the span kind, and a declared type that
	// is neither send nor process (create, receive, settle) is no role.
	cases := []struct {
		kind trace.SpanKind
		typ  string
		want string
	}{
		{trace.SpanKindProducer, "process", roleProcess},
		{trace.SpanKindConsumer, "send", roleSend},
		{trace.SpanKindProducer, "create", ""},
		{trace.SpanKindConsumer, "settle", ""},
		{trace.SpanKindConsumer, "receive", ""},
		{trace.SpanKindProducer, "", roleSend},
		{trace.SpanKindConsumer, "", roleProcess},
		{trace.SpanKindInternal, "", ""},
	}
	for _, c := range cases {
		attrs := []attribute.KeyValue{attribute.String("messaging.destination.name", "q")}
		if c.typ != "" {
			attrs = append(attrs, attribute.String("messaging.operation.type", c.typ))
		}
		if got, _ := messagingRole(c.kind, attrs); got != c.want {
			t.Errorf("messagingRole(%v, type %q) = %q, want %q", c.kind, c.typ, got, c.want)
		}
	}
}
