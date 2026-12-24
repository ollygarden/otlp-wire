# otlp-wire repository guide

`otlp-wire` is a public, performance-sensitive Go library for counting,
iterating, splitting, and inspecting OTLP protobuf wire bytes without fully
unmarshaling them. Read [CONTRIBUTING.md](CONTRIBUTING.md) for contributor,
commit, and pull-request expectations.

## Development commands

Use Go 1.27.5 or newer to match the module directive and iterator APIs. CI
pins Go 1.27.5.

```bash
make unit-test         # pure in-memory unit tests (-race -shuffle=on -count=1 -skip '^TestIntegration')
make integration-test  # integration tests (-race -shuffle=on -count=1 -run '^TestIntegration')
make test              # full suite (-race -shuffle=on -count=1 ./...)
make benchmark         # all benchmarks (-benchmem -cpu=1 -count=3; override with BENCH_CPU/BENCH_COUNT)
make lint              # go vet ./... and golangci-lint run
go mod tidy && git diff --exit-code -- go.mod go.sum
git diff --check
test -z "${BASE_SHA:-}" || git diff --check "${BASE_SHA}...HEAD"
```

Useful focused and performance commands:

```bash
go test -race -count=1 -run TestName ./...
go test -run='^$' -bench=BenchmarkName -benchmem -cpu=1 -count=10 ./...
BENCH_COUNT=10 make benchmark
```

`go fmt ./...` modifies files. Run it intentionally and review the resulting
diff. Benchmarks are informative locally and can vary by machine; compare
before/after revisions on the same hardware with `benchstat` or alternating
invocations of prebuilt test binaries (see [docs/BENCHMARKS.md](docs/BENCHMARKS.md)
and [operations.md](operations.md)).

## Architecture

This is one package and one module, `go.olly.garden/otlp-wire`. Production
code is split by domain: public types in `types.go`, signal traversal in
`metrics.go`, `logs.go`, and `traces.go`, shared attribute semantics in
`attributes.go`, signal-generic instrumentation-scope accessors in `scope.go`,
and low-level protobuf walking in `wire.go`. Suites follow the tag-free
three-tier layout: unit tests in `*_test.go`, integration tests (none
currently) in `*_integration_test.go` with the `TestIntegration_` prefix,
dedicated benchmarks in `*_benchmark_test.go` (including
`comparison_benchmark_test.go`), and executable usage examples in
`example_test.go` and `*_example_test.go`.

Public wire types are byte slices or small wrappers over byte slices. They
navigate protobuf fields directly with `protowire.ConsumeTag`,
`protowire.ConsumeBytes`, and related helpers:

```text
ExportMetricsServiceRequest
└── ResourceMetrics
    ├── Resource
    └── ScopeMetrics
        ├── InstrumentationScope
        └── Metric
            └── DataPoint
                └── KeyValue

ExportLogsServiceRequest
└── ResourceLogs
    ├── Resource
    └── ScopeLogs
        ├── InstrumentationScope
        └── LogRecord

ExportTracesServiceRequest
└── ResourceSpans
    ├── Resource
    └── ScopeSpans
        ├── InstrumentationScope
        └── Span
```

Field numbers and wire types must stay aligned with the upstream OTLP protobuf
definitions. Shared helpers such as repeated-field counting/iteration, field
skipping, merged singular-message extraction, resource writing, and
first-match and last-value-wins extraction are the building blocks for new
accessors, alongside the per-message schema walks `parseLogRecordSeverity` and
`parseSpanFields`.

## Iterator and error contracts

- Closure-based iterators return `(iter.Seq[T], func() error)`. Call the error
  closure after iteration, including after early exit. Do not replace this
  repository-wide contract casually.
- Deep metrics hot paths also expose zero-allocation yield-based variants:
  `Metric.DataPointsSeq`, `Metric.MetadataSeq` and `DataPoint.AttributesSeq`.
  Prefer the closure-based APIs for ordinary code and the sequence variants
  only when per-element allocation cost matters.
- `DataPoint` carries `MetricType` because OTLP metric bodies use different
  field numbers for timestamps and attributes. Preserve that association.
- A new accessor for a *singular* field must pick its resolution deliberately:
  merge (`extractMergedMessage`) for messages, last-value-wins
  (`extractLastBytesField`) for scalars. Verify the choice against pdata's
  generated unmarshal — merge appends, replacement assigns. Check the `.proto`
  declaration first: neither helper applies to a `repeated` field. First-match
  (`extractBytesField`) is a legitimate third answer for a scalar on a hot
  path, but it is a divergence from pdata and must be priced, pinned by test
  and recorded in [operations.md](operations.md) — `Metric.Name` (E-2985) and
  `KeyValue.Key` are the precedents. See "Singular field resolution" in
  [docs/DESIGN.md](docs/DESIGN.md).
- Before reaching for either helper, check whether an existing schema-aware
  walk already covers that message — `parseLogRecordSeverity` for `LogRecord`,
  `parseSpanFields` for `Span`. If one does, read the field out of that walk
  and apply the resolution there instead of adding a second, shallower parser.
  Two parsers over one message diverge on malformed input, so the accessors
  disagree about whether the same bytes are valid; `LogRecord.SeverityText`
  exists in its current shape for this reason.
- If no walk exists and the message's existing accessors scan it differently
  from what the new field needs, price the convergence before buying it.
  Moving a first-match accessor onto a full walk costs every conformant
  message to change behavior only malformed ones can show, since a conformant
  producer emits each singular field once. E-2945 measured that for `Span` and
  left `TraceID`/`SpanID`/`ParentSpanID` on first-match; E-2985 measured it for
  `Metric.Name` and moved it back to first-match. In both cases the two parser
  classes and the divergence they produce are pinned by test and recorded in
  [operations.md](operations.md). Measure with a paired benchmark against a
  merge-base checkout, and note that a pdata-marshalled fixture hides the cost:
  pdata writes fields back-to-front, so `trace_id` and `Metric.name` land last
  where a real SDK exporter puts them first.
- Walk *depth* is a separate decision from walk *sharing*. Descend only into
  nested messages a consumer of that accessor reads next: `parseSpanFields` is
  framing-only below the Span level, while `parseLogRecordSeverity` parses the
  body and attributes in strict mode. A shallower walk means a narrower validity
  claim than pdata's — pin the resulting divergences in a test.
- Malformed input inside the documented validation depth must return a parse
  error. A field-scoped operation may treat unrelated nested messages as opaque
  only when its narrower validity claim is explicit and pinned by tests. Never
  silently accept corruption to keep an iterator moving.
- `WriteTo` reconstructs the enclosing repeated-field message without a full
  unmarshal. Preserve byte-level output semantics and short-write/error
  propagation.

## Performance guardrails

- Counting should remain zero-allocation. Resource iteration and splitting
  target the documented minimal allocation profile.
- Do not introduce `pdata` or generated-protobuf unmarshaling into production
  paths. `pdata` is a test oracle used to build and marshal fixtures.
- Compose existing wire helpers before adding bespoke parsing loops. Keep
  bounds checks and wrong-wire-type handling explicit.
- Add benchmarks for changes to iteration depth, hot-path accessors, parsing,
  or writing. Run paired benchmarks under the same environment and include
  `-benchmem` results.
- Update [docs/BENCHMARKS.md](docs/BENCHMARKS.md) and README performance claims
  only from reproducible measurements. State hardware, fixtures, command, and
  comparison method.

## Testing conventions

Suites are separated by file name and function prefix, never by build tags, so
`go vet`, `golangci-lint`, and `gopls` always analyze every file:

- `*_test.go` (`Test*`): pure in-memory unit tests (and fuzz targets), run via
  `make unit-test`.
- `*_integration_test.go` (`TestIntegration_*`): reserved for integration tests
  if added, run via `make integration-test`.
- `*_benchmark_test.go` (`Benchmark*` only): dedicated benchmark files using
  `for b.Loop()` for serial benchmarks, run via `make benchmark`. Never mix
  `Benchmark*` inside `*_test.go` or name benchmark files `*_bench_test.go`.
- `example_test.go` / `*_example_test.go` (`Example*`): executable examples.

Build canonical OTLP objects with
`go.opentelemetry.io/collector/pdata`, marshal them, run the wire-format
operation, and compare the result with the expected pdata structure or bytes.

Cover:

- metrics, logs, and traces where the helper is signal-generic;
- empty, omitted, repeated, unknown, and out-of-order fields;
- truncated values, invalid lengths/tags, and wrong wire types;
- iterator completion, early stop, and deferred error-closure checks;
- fixed-width identifier validation and writer error propagation;
- allocation-sensitive paths with benchmarks or `testing.AllocsPerRun` where
  appropriate.

Examples are executable tests. Keep [example_test.go](example_test.go), the
README, and the public API synchronized.

## Documentation and workflow

- [docs/specification.md](docs/specification.md) is the canonical product,
  compatibility, consumer, and rollout contract.
- [docs/DESIGN.md](docs/DESIGN.md) records wire-format design decisions.
- [docs/BENCHMARKS.md](docs/BENCHMARKS.md) records benchmark fixtures and
  methodology.
- Update the specification when an API, behavioral contract, consumer
  dependency, or rollout gate changes. Keep temporary implementation plans out
  of the repository unless maintainers explicitly request one.
- Read [operations.md](operations.md) before releasing the library or changing
  a consumer rollout boundary.

Avoid breaking exported APIs or iterator/error behavior. If a change must be
incompatible, document the migration, update examples and design material, and
mark the Conventional Commit and pull request as breaking.

## Validation matrix

| Change | Required validation |
| --- | --- |
| Documentation only | `git diff --check`, link review, and example/API consistency review |
| Go implementation | tidy diff, `make test`, `make lint`, and focused malformed-wire tests |
| Public API or examples | Go checks plus executable examples and README/design updates |
| Iterator or parser | Go checks plus early-stop, corruption, wrong-wire-type, and allocation coverage |
| Performance claim or hot path | Go checks plus paired benchmarks (`-benchmem` / `benchstat` / alternating binaries) and benchmark-doc updates |
| Dependencies | Full CI-equivalent gate (`make test`, `make lint`) and clean tidy diff |
