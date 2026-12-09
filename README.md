# GKE Enterprise Multi-Tenancy Libraries (`gke-enterprise-mt`)

Shared Go APIs, controller lifecycle framework, filtered informers, per-tenant GCE authentication helpers, and multi-tenant observability libraries for GKE Multi-Tenancy controllers.

## Installation & Kubernetes Version Compatibility

Module versions follow Kubernetes minor releases: `v1.<k8s-minor>.<patch>` builds against `k8s.io/{api,apimachinery,client-go} v0.<k8s-minor>.x`.

Pin the minor version that matches your controller's Kubernetes dependencies so Go Minimal Version Selection does not pull in a newer `k8s.io/*` minor:

```bash
go get github.com/GoogleCloudPlatform/gke-enterprise-mt@v1.37.13
```

| Release Branch | Module Tags | Kubernetes (`k8s.io/*`) | Go Version | Status |
|----------------|-------------|-------------------------|------------|--------|
| `release-1.38` *(auto-cut on K8s 1.38.0 GA)* | `v1.38.x` | `v0.38.x` | `1.27+` | Upcoming |
| `release-1.37` | `v1.37.x` | `v0.37.x` | `1.26` | Current |

## Key Packages

### CRDs & ProviderConfig Helpers
- **`pkg/apis/providerconfig/v1` & `pkg/apis/tenant/v1`:** Go API types, deepcopy, register, and OpenAPI definitions for `ProviderConfig` and `Tenant` CRDs.
- **`pkg/providerconfig/client` & `pkg/tenant/client`:** Generated typed clientsets, informers, and listers.
- **`pkg/providerconfigcr`:** Dynamic `ProviderConfig` GVK/GVR constants, unstructured-to-typed conversion (`NewProviderConfig`), informer helper, and conflict-retried finalizer helpers (`EnsureFinalizer`, `DeleteFinalizer`).

### Controller Lifecycle Framework (`pkg/framework`)
`framework.New` and `framework.NewWithControllerName` watch `ProviderConfig` objects and manage per-tenant controller lifecycles via a caller-supplied `ControllerStarter`:
- **Startup & finalizers:** Adds the controller's finalizer using conflict-retried updates (and restores it if stripped while running) before invoking `StartController(pc)`.
- **Idempotency:** Skips duplicate starts when a tenant controller is already running.
- **Teardown:** Closes the stop channel returned by `StartController`, cleans up tenant metrics, and removes the finalizer when a `ProviderConfig` is deleted.
- **Lifecycle metrics:** Emits `providerconfig_controller_running{controller,tenant_uid}` via `pkg/mtmetrics` and registers the aggregated global gauge on `prometheus.DefaultRegisterer`.
- **Subpackages:** `pkg/framework/mtcontext` propagates tenant UIDs in `context.Context`; `pkg/framework/taskqueue` provides workqueue helpers.

### Tenant Isolation (`pkg/filteredinformer`)
`NewFilteredSharedInformerFactory` wraps a standard `k8s.io/client-go` `SharedInformerFactory` so each tenant controller only sees objects matching its filter key/value (or unlabeled objects when `allowMissing` is enabled for supervisor mode).
- Wraps `Core().V1().Nodes()` and `Coordination().V1().Leases()` out of the box.
- For other Kubernetes resources, wrap their informers with `NewFilteredInformer`.
- Call `Cleanup()` when shutting down a tenant controller.

### Per-Tenant GCE Auth (`pkg/gce`)
- `Read(path)` parses `/etc/gce.conf`.
- `NewDefaultConfCreator(baseConf).GCEConfForProviderConfig(pc)` derives a per-tenant GCE config with validated `TokenURL` and `TokenBody`.
- `NewAltTokenSource` implements `oauth2.TokenSource` for minting tenant-scoped GCP tokens.

### Multi-Tenant Metrics & Linter (`pkg/mtmetrics`, `pkg/mtlinter`, `cmd/mtlinter`)
- **`pkg/mtmetrics`:** `GetOrCreateFactory(tenantUID)` and `CleanupTenant(tenantUID)` provide a shared per-tenant `MetricFactory` that dual-emits to `/metrics/multitenancy` (via `DefaultMultiGatherer`, including `process_start_time_seconds`) and cluster-level `/metrics` (via `GlobalMetricsTracker`).
- **`cmd/mtlinter` / `pkg/mtlinter`:** Go static analyzer that flags unsafe global Prometheus metric definitions and direct registration calls in multi-tenant packages:
  ```bash
  go run ./cmd/mtlinter ./...
  # Optional flags: -check-packages=path/to/pkg/... -exclude-packages=path/to/skip
  ```

## Repository Structure

| Path | Description |
|------|-------------|
| `pkg/apis/providerconfig/v1/` | `ProviderConfig` CRD types and generated register/deepcopy/OpenAPI code. |
| `pkg/apis/tenant/v1/` | `Tenant` CRD types and generated register/deepcopy/OpenAPI code. |
| `pkg/providerconfig/client/` | Generated clientsets, listers, and informers for `ProviderConfig`. |
| `pkg/tenant/client/` | Generated clientsets, listers, and informers for `Tenant`. |
| `pkg/providerconfigcr/` | Dynamic `ProviderConfig` conversion, informer, and finalizer helpers. |
| `pkg/framework/` | Generic `ProviderConfig` meta-controller manager, lifecycle metrics, `mtcontext/`, and `taskqueue/`. |
| `pkg/filteredinformer/` | Tenant-scoped `FilteredSharedInformerFactory`, cache, and informer wrappers. |
| `pkg/gce/` | Per-tenant `gce.conf` parsing, `TokenURL` validation, and `AltTokenSource`. |
| `pkg/mtmetrics/` | Multi-tenant Prometheus `MetricFactory`, `MultiGatherer`, and `GlobalMetricsTracker`. |
| `pkg/mtlinter/`, `cmd/mtlinter/` | Static analyzer library and CLI for multi-tenant Prometheus metrics rules. |
| `hack/` | Code generation (`update-codegen.sh`), tagging (`tag-release.sh`), boilerplate, and tool deps. |
| `.github/workflows/` | Policy checks, codegen/tidy, K8s branch cutting, release syncing/tagging, and `/cherry-pick`. |
| `.prow/config.yaml` | Prow presubmit and postsubmit build/test jobs (`pull-gke-enterprise-mt-{build,test}`). |

## Development

### Prerequisites
- Go matching the version declared in `go.mod` (currently `1.26.0`).

### Common Commands
```bash
make build              # Build all packages
make test               # Run unit tests with -race
make test-coverage      # Run tests and generate coverage.html
make fmt                # Format Go files and tidy go.mod
make vet                # Run go vet ./...
make lint               # Run golangci-lint ./...
make tidy               # Run go mod tidy
bash hack/update-codegen.sh  # Regenerate deepcopy, register, clients, and OpenAPI
```

## Sync, Branching & Release Workflow

This repository is a public mirror of Google's internal multi-tenancy libraries. Core Go packages are developed internally and synced to GitHub via Copybara; release branches and module tags are managed automatically on GitHub in alignment with upstream Kubernetes releases.

```mermaid
graph TD
    A[Internal Repository] -->|Copybara Sync| B[copybara-sync branch]
    B -->|Auto PR| C[copybara-sync-pr-jobs -> main]
    C -->|GHA: codegen-tidy + Prow| D[main]
    D -->|sync-release-branch.yaml| E["Active release-1.N"]
    E -->|hack/tag-release.sh| F["Tag v1.N.x + GitHub Release"]
    K["Upstream k8s.io/client-go v0.(N+1).0 GA"] -->|cut-release-branch.yaml| P["Auto K8s Bump PR -> main (needs /lgtm + /approve)"]
    P -->|Merge cuts release-1.(N+1) & freezes release-1.N| D
    D -.->|"/cherry-pick release-1.(N-1)"| CP["Explicit Cherry-Pick PR -> Frozen release-1.(N-1)"]
    CP -->|Merge triggers release-tag.yaml| FT["Tag v1.(N-1).y + GitHub Release"]
```

### Source of Truth & Code Lock

> [!IMPORTANT]
> **Code Lock on `main`:** Do not edit Copybara-synced source directories directly in GitHub PRs to `main`. Submit changes internally first.
>
> Locked paths: `pkg/apis/` (except `zz_generated.*.go`), `pkg/filteredinformer/`, `pkg/framework/`, `pkg/gce/`, `pkg/mtmetrics/`, `pkg/mtlinter/`, `pkg/providerconfigcr/`, and `cmd/mtlinter/`.

- **GitHub-managed files:** PRs against `main` may modify GitHub-specific files (`README.md`, `Makefile`, `OWNERS`, `hack/`, `.github/workflows/`, `.prow/`, `go.mod`, `go.sum`, `vendor/`, and generated clients/files).
- **Copybara promotion flow:** Internal submits sync to `copybara-sync`, which opens a PR (`copybara-sync-pr-jobs` -> `main`). `.github/workflows/codegen-tidy.yaml` runs `hack/update-codegen.sh`, `go mod tidy`, and `go mod vendor` and pushes any generated updates back to the PR; `.github/workflows/pr-policy-checks.yaml` auto-approves the Copybara PR so Prow Tide merges it once build and test pass.

### Automated Kubernetes Release Branching & Tagging
- **Cutting a new K8s release branch (`cut-release-branch.yaml`):** Runs daily (and via `workflow_dispatch`) to check upstream `kubernetes/client-go`, `kubernetes/api`, and `kubernetes/apimachinery` for a new GA `v0.<N>.0` tag. When detected, it opens a PR against `main` bumping `k8s.io/*`, updating the Go version in `go.mod` and `.prow/config.yaml` if required, and refreshing codegen and `vendor/`. Maintainers verify Prow checks and merge with `/lgtm` and `/approve`.
- **Syncing the active release branch (`sync-release-branch.yaml`):** Every push to `main` reads the active Kubernetes minor `<N>` from `go.mod`, creates `release-1.<N>` if missing (freezing `release-1.<N-1>`), or fast-forwards `release-1.<N>` to `main`.
- **Git-tag-driven versioning (`hack/tag-release.sh` & `release-tag.yaml`):** Tags `v1.<N>.<patch>` are derived automatically from existing Git tags on `release-1.<N>` (starting at `v1.<N>.0` and incrementing `<patch>` whenever `pkg/`, `cmd/`, `go.mod`, `go.sum`, or `vendor/` change). Docs-only and CI-only commits do not create new tags. Each tag also publishes a GitHub Release with generated notes.

### Frozen Release Branches & Explicit Cherry-Picks
Once `main` advances to a newer Kubernetes minor, all older `release-1.<K>` branches are frozen and never auto-synced from `main`.
- **Policy enforcement (`pr-policy-checks.yaml`):**
  - Direct PRs to the **active** `release-1.<N>` branch are rejected (changes must land on `main` first).
  - PRs to **frozen** `release-1.<K>` branches are rejected unless they are explicit cherry-picks referencing a verified commit on `main` (`(cherry picked from commit <sha>)` plus the `cherry-pick` label or title) and keep `k8s.io/{api,apimachinery,client-go}` pinned to `v0.<K>.*`.
- **Triggering a cherry-pick (`cherry-pick.yaml`):** Maintainers can comment `/cherry-pick release-1.<K>` on any merged PR (or run the workflow manually with a commit SHA) to open a cherry-pick PR with refreshed codegen/vendor. If conflicts occur, run:
  ```bash
  git fetch upstream
  git checkout -b cherry-pick-<pr>-to-release-1.<K> upstream/release-1.<K>
  git cherry-pick -x <commit-sha-on-main>
  bash hack/update-codegen.sh && go mod tidy && go mod vendor
  ```
  Open the PR against `release-1.<K>` with the `cherry-pick` label. Once reviewed and merged by Tide, `release-tag.yaml` automatically cuts the next `v1.<K>.<patch>` tag.
