# GoBank verification · 14 December 2026

Private MVP candidate v0.1.0. af13ed9 implements the transfer API and tests. 88acfff adds the disposable Compose stack and build workflow.

- Windows amd64 Go 1.26.12 build passed. govulncheck v1.11.0 reported no vulnerabilities.
- Docker Compose ran the API and PostgreSQL 17. The smoke test submitted 500 twice under the same key, received replayed false then true, and read 99500 from the original 100000.
- Linux amd64 Go 1.26.12 ran module verification, go vet and go test -race -cover. Four tests passed, 59.6% statement coverage. Sixty-four concurrent calls committed 16 distinct transfer rows. Sixteen attempts to spend 30000 from 100000 yielded three committed transfers and 10000 remaining. Both tests checked the conserved total of 200000.
- BenchmarkTransfers-4 on a Core i5-1335U ran 500 ledger transactions with four parallel clients across two accounts. One run measured 3,005,541 ns/op, 2,962 B/op and 44 allocs/op. It checked the history count and balances. This is a short local measurement excluding HTTP.
- CPU profiling collected 380 ms of samples over 1.57 s. runtime.futex accounted for 34.21% and Linux Syscall6 for 31.58% of flat samples. Profile the database separately before attributing latency.
- Kubernetes and Actions YAML parsed. No cluster deployment or remote workflow execution. The demo database role and static tokens are local conveniences. No real banking use.

Reproduce with `./verify.ps1` and the Windows vulnerability scan in the workflow. Check git history, GitHub releases and the parent tracker before resuming. Follow-up candidates include cancellation during lock waits, a least-privilege role, statement reconciliation and longer load runs.
