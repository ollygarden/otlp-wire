package otlpwire

import (
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

var datapointFieldsSink uint64

func BenchmarkDataPointFields(b *testing.B) {
	var raw []byte
	raw = protowire.AppendTag(raw, 3, protowire.Fixed64Type)
	raw = protowire.AppendFixed64(raw, 123)
	for range 12 {
		raw = protowire.AppendTag(raw, 7, protowire.BytesType)
		raw = protowire.AppendString(raw, "attribute payload")
	}
	dp := NewDataPoint(raw, MetricTypeGauge)
	for _, passes := range []int{1, 2} {
		name := "SinglePass"
		if passes == 2 {
			name = "SeparatePasses"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			var sum uint64
			for b.Loop() {
				for pass := range passes {
					for field, err := range dp.FieldsSeq {
						if err != nil {
							b.Fatal(err)
						}
						if field.Number == 3 && pass == 0 {
							sum += field.Uint64
						}
						if field.Number == 7 && (passes == 1 || pass == 1) {
							sum += uint64(len(field.Bytes))
						}
					}
				}
			}
			datapointFieldsSink = sum
		})
	}
}
