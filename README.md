# godi-demo

A Release Gatekeeper reference service demonstrating [github.com/dustinheestand/godi](https://github.com/dustinheestand/godi) (`v0.7.0`) with [Uber `fx`](https://github.com/uber-go/fx).

## What it demonstrates

- **One module per file, exhaustively unit tested**: Every `*Module` and handler in `gatekeeper/` lives in its own `<name>.go` + `<name>_test.go` using late-bound `fakesource.Producing` / `fakesource.Ambient`, `testController`, and panicking opaque scope doubles.
- **Polymorphic scope interfaces + concrete-type cache sharing (`AuthorScope`, `GateScope`)**: Handlers call `scope.Enter(ctx, s)` once (`DryRunScope`, `PromoteScope`, `CommitPromoteScope`)—all `AuthorScope`, `GateScope`, and concrete-scope sources share that singleflight cache automatically.
- **Lazy async boundary derivation (`scope.For` / `scope.Dispatch`)**: `DryRunScope` and `PromoteScope` supply `AuthorHandle` synchronously via `SyncAuthorScope`, while `CommitPromoteScope` (which only receives a `CommitSHA`) resolves `CommitSHA -> CommitRecord -> AuthorEmail -> AuthorHandle` lazily through a multi-step async module tree—never running if overridden or unneeded.
- **Nested concrete sub-scopes (`ArtifactScope`)**: Fans out per-artifact evaluation via `scope.Map` while sharing request-level caches across the bundle.
- **MultiBinder policy plugins (`fx.Group`) + multi-instance parameterized modules**: Independent plugins (`signature`, `vulnerabilities`, `freshness`, plus two distinct instances of `ProvideRegexPolicy`) coalesce diamond reads via singleflight.
- **Write handlers returning receipts (`RecordPromotionFunc` -> `PromotionReceipt`)**: Reads live in the pure data graph; RPC handlers invoke writes explicitly and surface post-write state via the returned receipt.
- **Mock-free stateful collaborator testing**: `collab/registry` and `collab/ledger` have zero test hooks in production code; `registrytest` and `ledgertest` inject private controllable `Store` backends into real `*Registry` / `*Ledger` instances behind behavioral `*Controller` APIs.

## Run it

```bash
go run ./cmd/demo
go test -v -race ./...
```
