package otlpwire

import "testing"

var containerSeqBenchmarkSink int

func BenchmarkContainerSeq(b *testing.B) {
	for _, shape := range []struct {
		name              string
		resources, scopes int
		records           int
	}{
		{name: "record-heavy", resources: 5, scopes: 2, records: 100},
		{name: "resource-heavy", resources: 20, scopes: 1, records: 5},
	} {
		payload := containerSeqBenchmarkPayload(shape.resources, shape.scopes, shape.records)

		b.Run(shape.name+"/Ordinary", func(b *testing.B) {
			for b.Loop() {
				total := 0
				resources, resourcesErr := ExportLogsServiceRequest(payload).ResourceLogs()
				for resource := range resources {
					scopes, scopesErr := resource.ScopeLogs()
					for scope := range scopes {
						for _, err := range scope.LogRecordsSeq {
							if err != nil {
								b.Fatal(err)
							}
							total++
						}
					}
					if err := scopesErr(); err != nil {
						b.Fatal(err)
					}
				}
				if err := resourcesErr(); err != nil {
					b.Fatal(err)
				}
				containerSeqBenchmarkSink = total
			}
		})

		b.Run(shape.name+"/Seq", func(b *testing.B) {
			for b.Loop() {
				total := 0
				for resource, err := range ExportLogsServiceRequest(payload).ResourceLogsSeq {
					if err != nil {
						b.Fatal(err)
					}
					for scope, err := range resource.ScopeLogsSeq {
						if err != nil {
							b.Fatal(err)
						}
						for _, err := range scope.LogRecordsSeq {
							if err != nil {
								b.Fatal(err)
							}
							total++
						}
					}
				}
				containerSeqBenchmarkSink = total
			}
		})
	}
}

func containerSeqBenchmarkPayload(resources, scopes, records int) []byte {
	record := []byte{0x08, 0x01}
	scope := make([]byte, 0, records*len(record))
	for range records {
		scope = appendRepeatedMessages(scope, 2, record)
	}
	resource := make([]byte, 0, scopes*len(scope))
	for range scopes {
		resource = appendRepeatedMessages(resource, 2, scope)
	}
	payload := make([]byte, 0, resources*len(resource))
	for range resources {
		payload = appendRepeatedMessages(payload, 1, resource)
	}
	return payload
}
