package otlpwire

import "testing"

var keyValueFieldsSink int

func BenchmarkKeyValueFields(b *testing.B) {
	data := keyValueBytesField(nil, 1, "deployment.environment.name")
	data = keyValueBytesField(data, 2, "production")
	kv := KeyValue(data)

	b.Run("separate", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			key, err := kv.Key()
			if err != nil {
				b.Fatal(err)
			}
			value, err := kv.ValueRaw()
			if err != nil {
				b.Fatal(err)
			}
			keyValueFieldsSink = len(key) + len(value)
		}
	})

	b.Run("combined", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			key, value, err := kv.Fields()
			if err != nil {
				b.Fatal(err)
			}
			keyValueFieldsSink = len(key) + len(value)
		}
	})
}
