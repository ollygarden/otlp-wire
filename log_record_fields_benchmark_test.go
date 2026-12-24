package otlpwire

import (
	"testing"

	"go.opentelemetry.io/collector/pdata/plog"
)

func BenchmarkLogRecordFields(b *testing.B) {
	logs := plog.NewLogs()
	record := logs.ResourceLogs().AppendEmpty().ScopeLogs().AppendEmpty().LogRecords().AppendEmpty()
	record.SetTimestamp(123)
	record.SetObservedTimestamp(456)
	record.SetSeverityNumber(plog.SeverityNumberInfo)
	record.SetSeverityText("INFO")
	record.Body().SetStr("GET /healthz 200 12ms")
	attrs := record.Attributes()
	attrs.PutStr("http.method", "GET")
	attrs.PutStr("http.route", "/healthz")
	attrs.PutInt("http.status_code", 200)
	attrs.PutStr("net.peer.ip", "10.0.0.1")

	data, err := (&plog.ProtoMarshaler{}).MarshalLogs(logs)
	if err != nil {
		b.Fatal(err)
	}
	request := ExportLogsServiceRequest(data)
	resources, resourceErr := request.ResourceLogs()
	resource, ok := nextResource(resources)
	if !ok || resourceErr() != nil {
		b.Fatal("missing resource")
	}
	scopes, scopeErr := resource.ScopeLogs()
	scope, ok := nextScopeLogs(scopes)
	if !ok || scopeErr() != nil {
		b.Fatal("missing scope")
	}
	records, recordErr := scope.LogRecords()
	wireRecord, ok := nextLogRecord(records)
	if !ok || recordErr() != nil {
		b.Fatal("missing record")
	}

	b.ReportAllocs()
	var sum uint64
	for b.Loop() {
		for field, err := range wireRecord.FieldsSeq {
			if err != nil {
				b.Fatal(err)
			}
			sum += field.Uint64 + uint64(len(field.Bytes))
		}
	}
	logRecordFieldsSink = sum
}

var logRecordFieldsSink uint64
