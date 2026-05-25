# scope-web-mcp — Reasonix working knowledge

## Stack

- **Language:** Go 1.22+
- **Framework:** MCP via `github.com/mark3labs/mcp-go` (v0.54.1)
- **Key deps:** `goquery` (HTML parse), `mcp-go` (MCP protocol)
- **Build:** `go build` — produces single binary
- **CLI entry:** `main.go` → `internal/cli/`

## Layout

| Path | What |
|---|---|
| `main.go` | Binary entry point |
| `internal/cli/` | CLI dispatcher (`serve`/`init`/`doctor`/`config`/`hook-guard`) |
| `internal/config/` | Config path resolution, JSON loading |
| `internal/web/` | Core engine — search, fetch, security, cache |
| `internal/web/types.go` | Shared types (SearchResult, FetchTarget, BrowseSession, GlobalWebConfig) |
| `internal/web/duckduckgo.go` | DDG search: 3-attempt strategy, challenge detection |
| `internal/web/bing.go` | Bing + Bing CN search |
| `internal/web/searxng.go` | SearXNG JSON API + HTML fallback |
| `internal/web/mojeek.go` | Mojeek search |
| `internal/web/custom.go` | Custom search API (dot-path JSON navigation) |
| `internal/web/search.go` | Search orchestration: fallback chain, cooldown, domain filter |
| `internal/web/fetch.go` | Page fetch + HTML→markdown extraction via goquery |
| `internal/web/security.go` | Network policy: CIDR blocklists, DNS resolution, trust proxy |
| `internal/web/cache.go` | Disk JSON cache with TTL |
| `internal/web/health.go` | Health check |
| `internal/server/` | MCP stdio server (4 tools) |

## Commands

- **Build:** `go build -o scope-web-mcp .`
- **Run server:** `./scope-web-mcp serve`
- **Config:** `./scope-web-mcp config path` / `show` / `init`
- **Doctor:** `./scope-web-mcp doctor`
- **Install:** `./scope-web-mcp init`
- **Test:** `go test ./...`

## Conventions

- Every `.go` file uses standard `internal/` layout for unexported packages.
- `internal/web/duckduckgo.go` + `bing.go` + `searxng.go` + `mojeek.go` + `custom.go` implement search backends as self-contained files exporting a single `SearchXxx(query, ..., maxResults)` function.
- `security.go` uses `net/netip` CIDR blocklists (`10.0.0.0/8`, `172.16.0.0/12`, etc.).
- `mcp-go` SDK: `mcp.NewTool()` + `mcp.WithString()/WithNumber()` for definitions; `request.RequireString()` / `request.GetInt()` for args.

## Watch out for

- **`GetArguments()` vs `Params.Arguments`** — `CallToolRequest.Params.Arguments` is `map[string]string`; use `request.GetString("key")` or `.RequireString("key")` instead of direct map access.
- **Search backends return results synchronously** — all HTTP calls use `net/http` with `http.Client`, not goroutines. The original Python async is simplified to sync for Go.
- **The CLI uses variable-level dispatch** — `runServer`/`runInstall` etc. are package variables initialized in `init()`, making stubs easy to replace without import cycles.
- **No html-to-markdown library** — markdown extraction is done via goquery text extraction (not full HTML→Markdown conversion). The `fetch_url` output is simplified text, not formatted Markdown.
