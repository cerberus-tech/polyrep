# polyrep

**Language-agnostic monorepo build orchestrator**, configured entirely in YAML.

polyrep is a small Go CLI in the spirit of [Nx](https://nx.dev) and [Turborepo](https://turbo.build): it models your workspace as a DAG, runs independent tasks in parallel, caches results by content hash, and can limit work to projects affected by a git change.

```bash
go install github.com/cerberus-tech/polyrep/cmd/polyrep@latest
```

## Why

Monorepos are powerful and awkward. The awkward parts are usually the same regardless of language:

- run tasks in the right order across many packages
- skip work that has not changed
- keep parallel logs readable
- know which packages a PR actually touched

polyrep solves those with a few hundred lines of clear Go: a generic graph package, a content-addressable cache, a bounded worker pool, and a YAML schema you can read in one sitting.

## Features

- **Pure YAML configuration** — root `polyrep.yaml` plus per-project `project.yaml`
- **Dependency DAG** — cycle detection with the full path, deterministic topological order
- **Parallel runner** — respects `^task` (upstream) and `task` (same-project) deps
- **Content-addressable cache** — SHA-256 over inputs, command, env, and upstream hashes
- **Git-aware affected runs** — `git diff` → owning projects → reverse-graph consumers
- **Graph visualization** — ASCII, Mermaid, and Graphviz DOT

## Quickstart

```bash
git clone https://github.com/cerberus-tech/polyrep
cd polyrep && make build

cd examples/workspace
../../bin/polyrep graph
../../bin/polyrep run build
../../bin/polyrep run build   # second run → all cache hits
```

The example workspace orchestrates **Go, Python, Node, and a React-style frontend** from a single DAG:

```
Level 0
  proto
Level 1
  go-common ──▶ proto
  py-utils  ──▶ proto
  ui-kit    ──▶ proto
Level 2
  api       ──▶ go-common, proto
  web       ──▶ proto, ui-kit
  worker    ──▶ proto, py-utils
```

Requires `go`, `python3`, and `node` on `PATH`. Run a subset if a toolchain is missing:

```bash
polyrep run build --projects proto,go-common,api
```

## CLI

| Command | Purpose |
| --- | --- |
| `polyrep run <task>` | Execute a task across the workspace |
| `polyrep affected <task> --base main` | Run only on projects changed since `--base` |
| `polyrep graph [--format ascii\|mermaid\|dot]` | Print the project (or task) DAG |
| `polyrep cache info\|clean` | Inspect or wipe the local cache |
| `polyrep version` | Print the build version |

### `run` flags

```
--projects a,b     limit to named projects (upstream deps still included)
--parallel N       max concurrent tasks (default: NumCPU)
--no-cache         ignore cache reads and writes
--continue         keep going after a failure; skip its dependents
--dry-run          compute hashes and report would-run / cache-hit only
```

### `affected` flags

```
--base main        git ref to diff against (default: main)
--head HEAD        tip of the diff (default: HEAD)
--list             print affected projects without executing
```

Also accepts the same `--parallel` / `--no-cache` / `--continue` / `--dry-run` flags as `run`.

## YAML schema

### Root `polyrep.yaml`

```yaml
version: 1
projects: ["apps/*", "libs/*"]   # globs that locate project.yaml files

cache:
  dir: .polyrep/cache
  enabled: true

globalInputs:                    # hashed into every task
  - go.work
  - package-lock.json
globalEnv: ["CI"]                # env vars that affect every hash
parallelism: 0                   # 0 = runtime.NumCPU()

pipeline:                        # defaults inherited by every project
  build:
    dependsOn: ["^build"]        # ^ = run on upstream projects first
    outputs: ["dist/**"]
  test:
    dependsOn: ["build"]         # same-project dependency
  lint: {}
```

### Per-project `project.yaml`

```yaml
name: api
language: go
tags: [backend]
dependsOn: [go-common, proto]    # project-level edges
tasks:
  build:
    command: go build -o dist/api .
    inputs: ["**/*.go", "go.mod"]
    outputs: ["dist/**"]         # overrides pipeline outputs
    env: ["GOOS", "GOARCH"]      # only these (plus globalEnv) enter the hash
    cache: true
```

Project task fields override pipeline defaults for that task name. An explicit empty list clears an inherited value.

## Architecture

```mermaid
flowchart LR
    CLI[cmd/polyrep] --> Config[internal/config]
    Config --> Workspace[internal/workspace]
    Workspace --> Graph[internal/graph]
    Graph --> Planner[internal/planner]
    Affected[internal/affected] --> Planner
    Planner --> Runner[internal/runner]
    Runner --> Hasher[internal/hasher]
    Runner --> Cache[internal/cache]
    Runner --> Logger[internal/logstream]
```

| Package | Responsibility |
| --- | --- |
| `internal/config` | YAML structs, validation, pipeline merge |
| `internal/workspace` | Project discovery via doublestar globs |
| `internal/graph` | Generic DAG: cycles, Kahn topo sort, levels, renderers |
| `internal/planner` | Expand `(project, task)` nodes with `^task` / `task` deps |
| `internal/hasher` | Deterministic SHA-256 of inputs + env + upstream |
| `internal/cache` | Atomic tar.gz artifact + log store |
| `internal/runner` | Bounded worker pool, cache-aware scheduler |
| `internal/logstream` | Line-buffered, mutexed, colorized prefixes |
| `internal/affected` | `git diff` → projects → reverse-graph BFS |

### Hashing

A task hash covers:

1. hasher version (`polyrep-hash-v1`)
2. project path + task name + command string
3. declared env vars (`KEY=value`, or explicitly unset)
4. sorted input file paths and their content hashes
5. global input file hashes
6. sorted upstream task hashes

Paths are normalized to `/`. Upstream tasks are hashed first, so the hash chain is well-defined. Change any of the above and you get a cache miss.

### Caching

Entries live at `<cache>/<hash>/`:

```
outputs.tar.gz   matched output files
log.txt          captured stdout/stderr
meta.json        exit code, duration, timestamp
```

Writes go to a temp directory and are renamed into place. Path traversal in archives is rejected. Only successful runs are stored. On a hit, outputs are restored and the saved log is replayed with a `CACHE HIT` marker.

### Affected execution

1. `git merge-base <base> HEAD` + `git diff --name-only`, plus untracked files
2. map each file to its owning project (longest matching root wins)
3. a change to a `globalInputs` path marks **every** project affected
4. BFS over the reverse project graph to include downstream consumers
5. run the requested task on that subset (still pulling in needed upstreams)

## Compared to Nx / Turborepo

| | polyrep | Turborepo | Nx |
| --- | --- | --- | --- |
| Config | YAML | JSON (`turbo.json`) | JSON / plugins |
| Languages | Any (shell commands) | Any | Any (+ generators) |
| Cache | Local | Local + remote (Vercel) | Local + remote |
| Affected | Built-in git | Via filters | Built-in |
| Size | ~single binary, stdlib+3 deps | Node runtime | Node runtime |

polyrep is intentionally small. It is a portfolio-quality reference for the core algorithms, not a replacement for the full Nx/Turbo ecosystems.

## Development

```bash
make hooks   # enable versioned git hooks (.githooks/)
make check   # fmt + lint + govulncheck + race tests
make test    # go test -race -cover ./...
make build   # bin/polyrep
make demo    # graph + build + rebuild on examples/workspace
make lint    # go vet + golangci-lint
make vuln    # govulncheck ./...
```

Git hooks (after `make hooks`):

| Hook | Runs |
| --- | --- |
| `pre-commit` | staged `*.go` only: `gofmt`, file length (≤200), `go vet`, `golangci-lint` |
| `commit-msg` | [Conventional Commits](https://www.conventionalcommits.org/) (`feat: …`, `fix(scope): …`, …) |
| `pre-push` | full tree: file length, `go vet`, `golangci-lint`, `govulncheck`, `go test -race ./...` |

Lint config lives in [`.golangci.yml`](.golangci.yml). Every Go file under the module (except `examples/`) must stay at **≤200 lines** — enforced by [`scripts/check-file-length.sh`](scripts/check-file-length.sh) via `make lint`. CI runs the same gates plus a dedicated `vuln` job (`govulncheck`) in [`.github/workflows/ci.yml`](.github/workflows/ci.yml).

## Roadmap

- Remote / shared cache (S3, GCS, HTTP)
- Watch mode with incremental re-runs
- Task outputs as inputs for downstream hashing without globbing
- Plugin hooks for custom hash / restore strategies

## License

MIT — see [LICENSE](LICENSE).
