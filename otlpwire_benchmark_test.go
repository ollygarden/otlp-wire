package otlpwire

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/ptrace"
)

// ========== Span Benchmarks ==========

func BenchmarkSpanFieldAccessors(b *testing.B) {
	traces := ptrace.NewTraces()
	rs := traces.ResourceSpans().AppendEmpty()
	ss := rs.ScopeSpans().AppendEmpty()
	span := ss.Spans().AppendEmpty()
	span.SetTraceID(pcommon.TraceID([16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}))
	span.SetSpanID(pcommon.SpanID([8]byte{1, 2, 3, 4, 5, 6, 7, 8}))
	span.SetParentSpanID(pcommon.SpanID([8]byte{8, 7, 6, 5, 4, 3, 2, 1}))
	span.SetName("bench-span")

	marshaler := &ptrace.ProtoMarshaler{}
	data, err := marshaler.MarshalTraces(traces)
	require.NoError(b, err)

	// Extract a single Span from the wire data
	wire := ExportTracesServiceRequest(data)
	var wireSpan Span
	rsIter, _ := wire.ResourceSpans()
	for rs := range rsIter {
		ssIter, _ := rs.ScopeSpans()
		for ss := range ssIter {
			spanIter, _ := ss.Spans()
			for s := range spanIter {
				wireSpan = s
			}
		}
	}

	b.ReportAllocs()
	for b.Loop() {
		_, _ = wireSpan.TraceID()
		_, _ = wireSpan.SpanID()
		_, _ = wireSpan.ParentSpanID()
	}
}

func BenchmarkSpanIteration(b *testing.B) {
	tracesData := createBenchTracesData(b, true)

	b.ReportAllocs()
	for b.Loop() {
		rsIter, _ := tracesData.ResourceSpans()
		for rs := range rsIter {
			ssIter, _ := rs.ScopeSpans()
			for ss := range ssIter {
				spanIter, _ := ss.Spans()
				for s := range spanIter {
					_, _ = s.TraceID()
					_, _ = s.SpanID()
					_, _ = s.ParentSpanID()
				}
			}
		}
	}
}

func BenchmarkSpanIteration_PdataUnmarshal(b *testing.B) {
	tracesData := createBenchTracesData(b, true)

	b.ReportAllocs()
	for b.Loop() {
		unmarshaler := &ptrace.ProtoUnmarshaler{}
		traces, _ := unmarshaler.UnmarshalTraces([]byte(tracesData))
		for j := 0; j < traces.ResourceSpans().Len(); j++ {
			rs := traces.ResourceSpans().At(j)
			for k := 0; k < rs.ScopeSpans().Len(); k++ {
				ss := rs.ScopeSpans().At(k)
				for l := 0; l < ss.Spans().Len(); l++ {
					s := ss.Spans().At(l)
					_ = s.TraceID()
					_ = s.SpanID()
					_ = s.ParentSpanID()
				}
			}
		}
	}
}

// ========== Signal Benchmarks ==========

func createBenchMetricsData(b *testing.B, withAttributes bool) ExportMetricsServiceRequest {
	metrics := pmetric.NewMetrics()
	for i := 0; i < 5; i++ {
		rm := metrics.ResourceMetrics().AppendEmpty()
		if withAttributes {
			rm.Resource().Attributes().PutStr("service.name", "service-"+string(rune('A'+i)))
		}

		sm := rm.ScopeMetrics().AppendEmpty()
		metric := sm.Metrics().AppendEmpty()
		metric.SetName("test.metric")
		gauge := metric.SetEmptyGauge()

		for j := 0; j < 100; j++ {
			dp := gauge.DataPoints().AppendEmpty()
			dp.SetIntValue(int64(j))
		}
	}

	marshaler := &pmetric.ProtoMarshaler{}
	data, err := marshaler.MarshalMetrics(metrics)
	require.NoError(b, err)

	return ExportMetricsServiceRequest(data)
}

func BenchmarkMetricsData_Count(b *testing.B) {
	metricsData := createBenchMetricsData(b, false)

	for b.Loop() {
		_, _ = metricsData.DataPointCount()
	}
}

func BenchmarkMetricsData_SplitByResource(b *testing.B) {
	metricsData := createBenchMetricsData(b, true)

	for b.Loop() {
		resources, getErr := metricsData.ResourceMetrics()
		for range resources {
		}
		_ = getErr()
	}
}

func createSingleResourceMetric(b *testing.B) ResourceMetrics {
	metrics := pmetric.NewMetrics()
	rm := metrics.ResourceMetrics().AppendEmpty()
	sm := rm.ScopeMetrics().AppendEmpty()
	metric := sm.Metrics().AppendEmpty()
	metric.SetName("test.metric")
	gauge := metric.SetEmptyGauge()

	for j := 0; j < 100; j++ {
		dp := gauge.DataPoints().AppendEmpty()
		dp.SetIntValue(int64(j))
	}

	marshaler := &pmetric.ProtoMarshaler{}
	data, err := marshaler.MarshalMetrics(metrics)
	require.NoError(b, err)

	metricsData := ExportMetricsServiceRequest(data)
	resources, getErr := metricsData.ResourceMetrics()
	for r := range resources {
		require.NoError(b, getErr())
		return r
	}
	b.Fatal("no resource found")
	return nil
}

func BenchmarkResourceMetrics_WriteTo_Discard(b *testing.B) {
	resource := createSingleResourceMetric(b)

	for b.Loop() {
		_, _ = resource.WriteTo(discard{})
	}
}

func BenchmarkResourceMetrics_WriteTo_Buffer(b *testing.B) {
	resource := createSingleResourceMetric(b)

	for b.Loop() {
		var buf bytes.Buffer
		_, _ = resource.WriteTo(&buf)
	}
}

// discard is a zero-allocation io.Writer for benchmarking
type discard struct{}

func (discard) Write(p []byte) (int, error) {
	return len(p), nil
}

func createBenchTracesData(b *testing.B, withAttributes bool) ExportTracesServiceRequest {
	traces := ptrace.NewTraces()
	for i := 0; i < 5; i++ {
		rs := traces.ResourceSpans().AppendEmpty()
		if withAttributes {
			rs.Resource().Attributes().PutStr("service.name", "service-"+string(rune('A'+i)))
		}

		ss := rs.ScopeSpans().AppendEmpty()

		for j := 0; j < 100; j++ {
			span := ss.Spans().AppendEmpty()
			span.SetName("test.span")
		}
	}

	marshaler := &ptrace.ProtoMarshaler{}
	data, err := marshaler.MarshalTraces(traces)
	require.NoError(b, err)

	return ExportTracesServiceRequest(data)
}

func BenchmarkTracesData_Count(b *testing.B) {
	tracesData := createBenchTracesData(b, false)

	for b.Loop() {
		_, _ = tracesData.SpanCount()
	}
}

func BenchmarkTracesData_SplitByResource(b *testing.B) {
	tracesData := createBenchTracesData(b, true)

	for b.Loop() {
		resources, getErr := tracesData.ResourceSpans()
		for range resources {
		}
		_ = getErr()
	}
}

func createBenchLogsData(b *testing.B, withAttributes bool) ExportLogsServiceRequest {
	logs := plog.NewLogs()
	for i := 0; i < 5; i++ {
		rl := logs.ResourceLogs().AppendEmpty()
		if withAttributes {
			rl.Resource().Attributes().PutStr("service.name", "service-"+string(rune('A'+i)))
		}

		sl := rl.ScopeLogs().AppendEmpty()

		for j := 0; j < 100; j++ {
			lr := sl.LogRecords().AppendEmpty()
			lr.Body().SetStr("log message")
		}
	}

	marshaler := &plog.ProtoMarshaler{}
	data, err := marshaler.MarshalLogs(logs)
	require.NoError(b, err)

	return ExportLogsServiceRequest(data)
}

func BenchmarkLogsData_Count(b *testing.B) {
	logsData := createBenchLogsData(b, false)

	for b.Loop() {
		_, _ = logsData.LogRecordCount()
	}
}

func BenchmarkLogsData_SplitByResource(b *testing.B) {
	logsData := createBenchLogsData(b, true)

	for b.Loop() {
		resources, getErr := logsData.ResourceLogs()
		for range resources {
		}
		_ = getErr()
	}
}
