# Fix redact writer panic on empty secret

Slug: executor-redact-writer-empty-secret
Model: not applicable — the redact writer is a stateless pass-through or replace filter with a bounded held-back tail
Acceptance:
- .kogen/intents/executor-redact-writer-empty-secret/acceptance.feature
- features/steps/executor-redact-writer-empty-secret__steps.js

`redactWriter.Write` in `executor/claudecode/redact.go` computes `keep := min(len(r.secret)-1, len(buf))` and slices `buf[:len(buf)-keep]` (`executor/claudecode/redact.go:24-25`), which panics with slice bounds out of range when `r.secret` is empty. On commit `4ac4c63`, calling `newRedactWriter(&out, "", "[x]").Write([]byte("hello"))` in `go test ./executor/claudecode` failed with `panic: runtime error: slice bounds out of range [:24] with capacity 23` at `executor/claudecode/redact.go:25`.

With an empty secret, `redactWriter.Write` must instead write the input bytes unchanged to the underlying writer and return `len(p), nil`; `redactWriter.Flush` after such writes must succeed without duplicating or dropping bytes. Redaction of non-empty secrets, including secrets split across multiple writes, stays unchanged. Go unit tests in `executor/claudecode` cover `newRedactWriter` with an empty secret across `Write` and `Flush`. Every check in `.kogen/project.yaml` (`format`, `compile`, `vet`, `go-test`) passes. Nothing else is added: no comments, fallbacks or options.

## Decisions
- With an empty secret, `redactWriter.Write` writes the input bytes unchanged to the underlying writer and returns `len(p), nil`, without panicking; the empty secret is never passed to `bytes.ReplaceAll`, since an empty pattern would insert the mark between every character instead of leaving the input unchanged. (evidence: executor/claudecode/redact.go) (source: request)
- `redactWriter.Flush` after writes with an empty secret returns nil and the underlying writer holds exactly the bytes written, none duplicated and none dropped. (evidence: executor/claudecode/redact.go) (source: request)
- Redaction with a non-empty secret, including a secret split across several writes, behaves exactly as before. (evidence: executor/claudecode/redact.go; executor/claudecode/adapter_test.go) (source: request)
- The unit tests cover `newRedactWriter` with an empty secret across `Write` and `Flush` in `executor/claudecode`, and fail on the unfixed code. (evidence: executor/claudecode/adapter_test.go) (source: request)
- No comments, fallbacks, options or settings are added, and nothing beyond the requested outcomes. (assumption: stated by the request's "Not wanted" line; no repository file decides it) (source: request)
- The acceptance observes the real `redact.go` by compiling a copy of it with a small driver outside the checkout; it asserts the underlying writer's content and the returned values, not the unit tests' names. (evidence: features/steps/conformance-catch-misreported-token-counts__steps.js) (source: request)
- With an empty secret, redactWriter.Write writes the input bytes unchanged to the underlying writer and returns len(p), nil without panicking, never passing the empty secret to bytes.ReplaceAll. (decision: D1, round 1) (evidence: executor/claudecode/redact.go) (assumption: A scratch run of the guard-only variant outside the checkout showed marks between every byte; not retained by Kogen.) (source: request)
- redactWriter.Flush after empty-secret writes returns nil and the underlying writer holds exactly the bytes written. (decision: D2, round 1) (evidence: executor/claudecode/redact.go) (source: request)
- Non-empty secret redaction, including split secrets, is unchanged. (decision: D3, round 1) (evidence: executor/claudecode/redact.go; executor/claudecode/adapter_test.go) (source: request)
- Unit tests for the empty secret across Write and Flush are added in executor/claudecode. (decision: D4, round 1) (evidence: executor/claudecode/adapter_test.go) (source: request)
- No comments, fallbacks, options or settings are added. (decision: D5, round 1) (assumption: Stated by the request's Not wanted line; no repository file decides it.) (source: request)
- Acceptance compiles a copy of the real redact.go with a small driver in a temp module and observes underlying writer content and return values. (decision: D6, round 1) (evidence: features/steps/conformance-catch-misreported-token-counts__steps.js) (source: request)

## Source comparison
- Addressed: Wanted 1 (no panic, input unchanged, `len(p), nil`) by scenario "An empty secret does not panic and writes the input unchanged", which also fails if the mark is inserted between bytes; the reported panic at `executor/claudecode/redact.go:25` from `keep := min(len(r.secret)-1, len(buf))` and `buf[:len(buf)-keep]` is replaced for the empty-secret case.
- Addressed: Wanted 2 (`redactWriter.Flush` neither duplicates nor drops) by scenario "Flush after writes with an empty secret neither duplicates nor drops bytes", including a multi-byte character.
- Addressed: Wanted 3 by scenario "A secret split across several writes is still redacted", using the existing test's chunks and expected output.
- Addressed: Wanted 4 by the unit tests listed in Tests, run through `go test ./executor/claudecode`; Wanted 5 by the configured checks, which run with the change.

## Tests
- With an empty secret, Write passes input through unchanged and returns len(p), nil, and Flush afterwards neither duplicates nor drops bytes: unit tests in executor/claudecode for newRedactWriter with an empty secret across Write and Flush (unit)
- Non-empty secrets, including one split across writes, are still redacted: the existing TestRedactWriterAcrossChunks and the redaction tests in executor/claudecode (existing)
- none: the change does not process a collection with per-record data-store or external-service work; the writer handles a byte stream with no per-record queries or calls.

## Feasibility
- none
