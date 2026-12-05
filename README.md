<p align="center">
  <a href="https://github.com/wahyunoerr/go-boost" target="_blank">
    <img src="./art/banner.png" alt="go-boost Banner" width="100%">
  </a>
</p>

<p align="center">
  <strong>The Native AI Acceleration &amp; Model Context Protocol (MCP) Suite for Go</strong>
</p>

<p align="center">
  <a href="https://github.com/wahyunoerr/go-boost/actions/workflows/ci.yml"><img src="https://github.com/wahyunoerr/go-boost/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://pkg.go.dev/github.com/wahyunoerr/go-boost/v2"><img src="https://pkg.go.dev/badge/github.com/wahyunoerr/go-boost/v2.svg" alt="Go Reference"></a>
  <a href="https://goreportcard.com/report/github.com/wahyunoerr/go-boost/v2"><img src="https://goreportcard.com/badge/github.com/wahyunoerr/go-boost/v2" alt="Go Report Card"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go" alt="Go Version"></a>
  <a href="https://modelcontextprotocol.io/"><img src="https://img.shields.io/badge/MCP-2024--11--05%20to%202025--11--25-blueviolet" alt="MCP Specification"></a>
  <a href="#architecture-and-advantages"><img src="https://img.shields.io/badge/dependencies-zero-success" alt="Zero Dependencies"></a>
  <a href="#requirements"><img src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-lightgrey" alt="Platform"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License"></a>
</p>

**go-boost is an MCP server for Go.** It gives AI coding assistants structured, accurate context about your Golang codebase, so they stop guessing at your structs, your routes, and your database schema.

Laravel developers have [Laravel Boost](https://laravel.com/docs/13.x/boost). This is the equivalent for Go.

It speaks the [Model Context Protocol](https://modelcontextprotocol.io/) and works with Claude Code, Cursor, GitHub Copilot, Gemini CLI, Google Antigravity, Windsurf, and Zed. It reads your code statically through the Go AST, never executing it, and ships with **zero module dependencies**.

```bash
# 1. Install the MCP server binary (zero dependencies)
go get -tool github.com/wahyunoerr/go-boost/v2/cmd/go-boost@latest

# 2. Configure your AI coding assistant (Cursor, Claude Code, Copilot, Antigravity)
go tool go-boost init
```

> ⭐ **Support Open Source:** If `go-boost` accelerates your Go development workflow, please give it a star on GitHub to help other Go developers discover it! You can also buy the maintainer a coffee through [GitHub Sponsors](https://github.com/sponsors/wahyunoerr).

> [!TIP]
> ### Everything is included
> `go-boost init` sets up all 21 native MCP tools together with the AI guidelines (`AGENTS.md`, `CLAUDE.md`, `.cursorrules`) and the bundled Agent Skills, including the `go-boost-pro` orchestration protocol and its reference playbooks. Every part of this repository is MIT licensed.

---

## Table of Contents
- [Architecture and Advantages](#architecture-and-advantages)
- [Key Features](#key-features)
- [21 Built-in MCP Tools](#21-built-in-mcp-tools)
- [Interactive MCP Prompts](#interactive-mcp-prompts)
- [Dynamic MCP Resources](#dynamic-mcp-resources)
- [How Tools Run When go-boost Is Activated](#how-tools-run-when-go-boost-is-activated)
  - [1. Activation Lifecycle](#1-activation-lifecycle)
  - [2. Three Ways Tools Are Executed](#2-three-ways-tools-are-executed)
  - [3. End-to-End Real-World Scenario](#3-end-to-end-real-world-scenario)
  - [4. How to Verify Tool Activation](#4-how-to-verify-tool-activation)
- [Requirements](#requirements)
- [Installation Guide](#installation-guide)
- [Quick Start](#quick-start)
- [Exit Codes](#exit-codes)
- [Editor & AI Assistant Setup](#editor--ai-assistant-setup)
  - [Google Antigravity and Gemini CLI](#1-google-antigravity-and-gemini-cli)
  - [Cursor](#2-cursor)
  - [Claude Code](#3-claude-code)
  - [VS Code Copilot and Cline](#4-vs-code-copilot-and-cline)
  - [Windsurf](#5-windsurf)
  - [Zed Editor](#6-zed-editor)
- [CLI Commands Reference](#cli-commands-reference)
- [Context Architecture: Guidelines and Skills](#context-architecture-guidelines-and-skills)
- [Support](#support)
- [License](#license)

---

## Architecture and Advantages

`go-boost` is built directly on the Go standard library (`go/parser`, `go/ast`, `go/token`) and has **zero Go module dependencies**. The database tools are the one exception to being self-contained: they drive the official `sqlite3`, `psql`, and `mysql` command line clients, which must be installed separately. See [Requirements](#requirements).

1. **Native Speed**: Runs as a standalone compiled binary. Measured on an Apple Silicon Mac: a median 3.9 ms to start and print its version, 30 ms to complete an MCP handshake plus a full project scan, and a 6 MB peak resident set.
2. **Static AST Analysis**: Reads structs, interfaces, methods, comments, and field tags statically without executing or compiling the application code.
3. **Implicit Interface Matcher**: Computes method sets across the codebase to identify which concrete structs satisfy any given interface contract.
4. **Static Concurrency Hazard Detection**: Audits AST patterns for goroutine leaks, context timer leaks (missing defer cancel), and mutex lock hygiene.
5. **Schema vs Struct Diff Engine**: Compares live database schemas against Go struct tags (`db`, `gorm`, `json`) to identify schema desynchronizations.
6. **Automatic Multi-Stack Detection**: Identifies web frameworks (Gin, Fiber, Echo, Chi, gorilla/mux, go-zero, `net/http`), ORM/data access layers (GORM, Bun, SQLX, Ent, sqlc, pgx), caching engines (Redis, Memcached), message brokers (Kafka, RabbitMQ, NATS), RPC (gRPC), configuration libraries (Viper, envconfig), loggers (`slog`, `zap`, `zerolog`), and directory architecture patterns.
7. **Execution Safety**: Database tools accept only read-only statements (`SELECT`, `WITH`, `SHOW`, `EXPLAIN`, `DESCRIBE`, `PRAGMA`) and, in addition, open the database itself in a read-only mode, so a statement that slips past validation still cannot write. Row capping and timeouts apply on top.
8. **Zero External Dependencies**: Adds zero third-party dependencies to your project `go.mod`.

---

## Key Features

- **Dual-Mode Operation**: Serves as a terminal CLI for developers and an MCP server over `stdio` (JSON-RPC 2.0) for AI assistants.
- **Data Model Inspection**: Extracts struct field tags such as `json`, `gorm`, `validate`, and `db` so AI understands payloads, validation rules, and schema contracts accurately.
- **HTTP Endpoint Discovery**: Statically maps all routes across supported frameworks, complete with handler names and file locations.
- **Structured Log and Diagnostic Reader**: Parses JSON logs (`slog`, `zap`, `zerolog`) and standard text logs, capturing recent panics and stack traces.
- **Targeted Test Runner**: Executes specific tests using the `-run` filter and extracts failure diagnostics without overflowing the LLM context window.
- **Memory Allocation Profiling**: Runs benchmarks with `-benchmem` to extract `ns/op`, `B/op`, and `allocs/op` for algorithmic optimization.
- **Interface Mock & Test Scaffolding**: Automatically generates thread-safe mock structs for Go interfaces.
- **Static Security Auditing**: Identifies SQL injection, hardcoded secrets, and TLS hazards in Go source code.
- **OpenAPI 3.0 Generation**: Scans AST route trees and DTO structs to generate OpenAPI specifications.
- **Zero-Friction MCP & Skill Initializer**: Generates tailored `.mcp.json`, `.cursor/mcp.json`, `.vscode/mcp.json`, `.gemini/settings.json`, `AGENTS.md`, `CLAUDE.md`, and `.cursorrules`, installs the bundled Agent Skills plus your own from `.ai/skills/*` into `.claude/skills/*`, and adds a `Makefile` when the project has none. Existing content you wrote is preserved.
- **Layout-Aware, Not Layout-Imposing**: Reads the directory structure you already use, including non-standard names such as `controllers`, `services`, `storage`, and `models`, and records the real paths in the guidelines so the agent writes new code where your existing code lives.

---

## 21 Built-in MCP Tools

The `go-boost` MCP server exposes 21 native tools:

| Tool Name | Category | Description | Parameters |
| :--- | :--- | :--- | :--- |
| `diagnose_run` | Diagnostics | Supervises an application or make command and produces instant root-cause diagnostics with code snippets upon crash or error. The command is stopped when the timeout elapses, so pointing it at a long-running server is safe. | `command` (string, optional), `timeout_seconds` (integer, optional, default 30, max 300) |
| `app_info` | Metadata | Analyzes go.mod and AST to extract complete stack metadata, frameworks, ORM, database, logger, and architecture. | None |
| `ast_inspect` | AST & Models | Statically inspects struct declarations, field tags, interfaces, and method receivers without compiling. | `path` (string, optional) |
| `find_implementations` | AST & Models | Discovers which structs implement a given interface by computing method sets statically. | `interface` (string, required) |
| `deadcode_detect` | Code Quality | Statically scans for unreferenced functions, structs, and interfaces, matched per package. | `path` (string, optional) |
| `concurrency_check` | Concurrency | Audits AST for concurrency bugs: missing defer cancel, mutex unlock omissions, and goroutine leaks. | None |
| `route_list` | Routing | Scans registered HTTP endpoints across Gin, Echo, Fiber, Chi, and Go 1.22+ net/http. | None |
| `db_connections` | Database | Discovers database connection parameters from environment files and local configs. | None |
| `db_schema` | Database | Inspects database schema in summary mode or detailed filtered table mode. | `summary` (bool), `filter` (string), `connection` (string), `include_views` (bool) |
| `db_query` | Database | Executes read-only SQL queries (`SELECT`, `WITH`, `SHOW`, `EXPLAIN`). Mutations are rejected by validation and by opening the database read-only. | `query` (string, required), `connection` (string, optional) |
| `schema_struct_diff` | Database | Compares database table columns against Go struct field tags to pinpoint missing columns and mismatches. | `connection` (string, optional) |
| `migration_generate` | Scaffolding | Scaffolds timestamped up and down SQL migration files from the difference between the live schema and your struct tags. | `name` (string, optional), `connection` (string, optional) |
| `mock_generate` | Scaffolding | Generates a compiling, concurrency-safe mock for any Go interface, including embedded interfaces, variadics and generics. | `interface` (string, required) |
| `read_logs` | Diagnostics | Reads and parses recent log entries (`slog`, `zap`, `zerolog`, text files) with stack traces. | `entries` (int, default 50) |
| `last_error` | Diagnostics | Locates the most recent backend error, exception, or goroutine panic with file and line details. | None |
| `test_runner` | Testing | Runs Go unit tests with targeted package paths, `-run` filters, and coverage metrics. | `package` (string), `run` (string), `coverage` (bool) |
| `bench_runner` | Performance | Runs benchmarks with memory allocation profiling (`-benchmem`) to extract ns/op, B/op, and allocs/op. | `package` (string), `filter` (string) |
| `code_check` | Quality | Runs compilation checks and `go vet` to verify code correctness before changes are committed. | `package` (string, optional) |
| `go_doc` | Documentation | Retrieves official symbol or package documentation from Go stdlib or dependencies via `go doc`. | `symbol` (string, required) |
| `security_scan` | Security | Scans for SQL injection, hardcoded secrets, command injection, path traversal, and insecure TLS. | `path` (string, optional) |
| `openapi_generate` | Documentation | Generates an OpenAPI 3.0 document describing the routes discovered in the AST, with their methods and path parameters. | `title` (string, optional), `version` (string, optional) |

---

## Interactive MCP Prompts

`go-boost` registers interactive prompt templates for MCP clients (`prompts/list` and `prompts/get`):

1. **`generate_table_tests`**: Guides the AI to write idiomatic table-driven tests for a specific function or struct with positive and negative test cases.
2. **`refactor_clean_arch`**: Prompts the AI to refactor a feature into Clean Architecture layers (Entity, Repository, Usecase, Handler).
3. **`concurrency_audit`**: Prompts the AI to perform a comprehensive concurrency safety audit on a target package.
4. **`diagnose_panic`**: Guides the AI through analyzing the most recent backend error or panic captured by `last_error` and formulating a defensive fix.

---

## Dynamic MCP Resources

`go-boost` exposes dynamic context resources readable via standard URIs (`resources/list` and `resources/read`):

- **`project://metadata`**: Real-time JSON document containing detected module, Go version, framework, ORM, and dependency versions.
- **`project://routes`**: Real-time JSON array of all registered HTTP endpoints and handlers.
- **`project://schema`**: Current database schema dump.
- **`project://diagnostics`**: Live compilation and static analysis report.

---

## How Tools Run When go-boost Is Activated

This section explains how tools are initialized and executed between the developer, the editor, and the AI assistant.

### 1. Activation Lifecycle

When you open a project or trigger a chat prompt in an MCP-compatible environment (Google Antigravity, Cursor, Claude Code, VS Code Copilot, Windsurf, Zed), `go-boost` activates as a background subprocess communicating over standard input and output (`stdio`).

#### Sequence Flow Diagram

```mermaid
sequenceDiagram
    autonumber
    actor Dev as Developer
    participant Client as AI Client / IDE<br/>(Cursor / Claude / Antigravity)
    participant Pipe as OS Stdio Pipes<br/>(stdin / stdout / stderr)
    participant MCP as go-boost mcp<br/>(Zero-Dep Subprocess)
    participant Core as Go AST & Engine Core<br/>(Standard Library)

    Note over Dev, Core: Phase 1: Boot and Handshake (< 3ms startup)
    Dev->>Client: Opens project workspace or starts prompt
    Client->>Pipe: Spawns "go-boost mcp" subprocess in background
    Pipe->>MCP: Process starts (~8MB RAM, sub-millisecond boot)
    Client->>MCP: JSON-RPC "initialize" (Protocol: 2025-11-25 / 2025-06-18 / 2025-03-26 / 2024-11-05)
    MCP-->>Client: Result: capabilities {tools, prompts, resources, completions, logging}
    Client->>MCP: Notification: "notifications/initialized"

    Note over Dev, Core: Phase 2: Catalog and Capability Discovery
    Client->>MCP: JSON-RPC "tools/list"
    MCP-->>Client: Returns 21 native tools with complete JSON Schemas
    Client->>MCP: JSON-RPC "prompts/list" and "resources/list"
    MCP-->>Client: Returns 4 prompt templates and 4 dynamic resource URIs
    Client->>MCP: JSON-RPC "completion/complete" (Argument Auto-completion)
    MCP-->>Client: Autocomplete candidate symbols from AST

    Note over Dev, Core: Phase 3: Autonomous Context Acquisition
    Dev->>Client: "Refactor order service and verify database schema"
    Note over Client: AI inspects AGENTS.md rules and queries tools
    Client->>MCP: JSON-RPC "tools/call" (name: "ast_inspect", args: {"path":"internal/domain"})
    MCP->>Core: Parses AST statically via go/parser and go/ast
    Core-->>MCP: Extracted structs, tags (json, gorm, validate)
    MCP-->>Client: TextContent with structured AST data (clean stdout)

    Client->>MCP: JSON-RPC "tools/call" (name: "db_schema", args: {"summary": true})
    MCP->>Core: Reads connection config and introspects tables
    Core-->>MCP: Database schema, columns, foreign keys
    MCP-->>Client: TextContent with table structures

    Note over Dev, Core: Phase 4: Code Generation and Quality Verification
    Note over Client: AI generates production-grade Go code
    Client->>MCP: JSON-RPC "tools/call" (name: "code_check")
    MCP->>Core: Runs static analysis and go vet
    Core-->>MCP: Diagnostic output clean (exit code 0)
    MCP-->>Client: "Verification passed"

    Client->>MCP: JSON-RPC "tools/call" (name: "test_runner", args: {"package":"./internal/service"})
    MCP->>Core: Runs targeted go test -run
    Core-->>MCP: Test suite passed (exit code 0)
    MCP-->>Client: Test execution summary and metrics
    Client-->>Dev: Verified refactored code with 100% test passing guarantee
```

#### Process Architecture & Stream Isolation

```text
┌────────────────────────────────────────────────────────────────────────────────────────────────────────┐
│                                       DEVELOPER WORKSPACE                                              │
│                                                                                                        │
│   ┌─────────────────────────────────────────┐          ┌───────────────────────────────────────────┐   │
│   │             AI Coding Client            │          │             Go Project Files              │   │
│   │   Cursor / Claude Code / Antigravity    │          │  go.mod, *.go, migrations, .env, schemas  │   │
│   └────────────────────┬────────────────────┘          └─────────────────────▲─────────────────────┘   │
└────────────────────────┼─────────────────────────────────────────────────────┼─────────────────────────┘
                         │                                                     │
             stdio pipes │ JSON-RPC 2.0 (MCP)                                  │ Direct static AST read
                         ▼                                                     │ & read-only introspection
┌──────────────────────────────────────────────────────────────────────────────┼─────────────────────────┐
│  go-boost mcp Subprocess                                                     │                         │
│                                                                              │                         │
│   ┌──────────────────────────────────────────────────────────────────────┐   │                         │
│   │                         JSON-RPC Stdio Router                        │   │                         │
│   │   stdin: Requests & Notifications     stdout: Pure JSON-RPC Responses│   │                         │
│   │   stderr: Isolated Diagnostic Telemetry (Zero JSON stream corruption)│   │                         │
│   └────────┬───────────────────────────┬───────────────────────────┬─────┘   │                         │
│            │                           │                           │         │                         │
│            ▼                           ▼                           ▼         │                         │
│   ┌─────────────────┐         ┌─────────────────┐         ┌────────────────┐ │                         │
│   │    20 Tools     │         │    4 Prompts    │         │  4 Resources   │ │                         │
│   │    Registry     │         │    Registry     │         │    Registry    │ │                         │
│   └───┬─────────┬───┘         └─────────────────┘         └────────────────┘ │                         │
│       │         │                                                            │                         │
│       │         └─────────────────────────┐                                  │                         │
│       ▼                                   ▼                                  │                         │
│   ┌────────────────────────────┐      ┌─────────────────────────────────┐    │                         │
│   │    Go AST Static Engine    │      │    Database Introspect Engine   │    │                         │
│   │  - Struct & Tag Inspector  │      │  - Connection Discovery         │────┘                         │
│   │  - Route Table Scanner     │      │  - Schema & Column Discovery    │                              │
│   │  - Interface Matcher       │      │  - Read-Only Query Guard        │                              │
│   │  - Concurrency Hazard Check│      │  - Schema vs Struct Diff        │                              │
│   │  - Dead Code Detection     │      │  - SQL Migration Scaffolder     │                              │
│   └────────────┬───────────────┘      └─────────────────────────────────┘                              │
│                │                                                                                       │
│                ▼                                                                                       │
│   ┌────────────────────────────┐      ┌─────────────────────────────────┐                              │
│   │   Tooling & Quality Core   │      │   Security & Scaffolding Engine │                              │
│   │  - Targeted Test Runner    │      │  - Static Security Scanner      │                              │
│   │  - Bench Allocation Profiler│     │  - Thread-Safe Mock Generator   │                              │
│   │  - go doc & go vet Checks  │      │  - OpenAPI 3.0 Auto Generator   │                              │
│   │  - Log & Panic Pinpointer  │      └─────────────────────────────────┘                              │
│   └────────────────────────────┘                                                                       │
│                                                                                                        │
│                      Boot Time: < 3ms  |  Memory: ~8MB  |  External Deps: 0                            │
└────────────────────────────────────────────────────────────────────────────────────────────────────────┘
```

#### Detailed Lifecycle Phases

1. **Configuration Detection**: The editor reads `.mcp.json`, `.cursor/mcp.json`, `.gemini/antigravity/mcp/go-boost.json`, or `.vscode/mcp.json`. These files define `go-boost` with argument `["mcp"]`.
2. **Zero-Latency Subprocess Spawn**: The client launches `go-boost mcp` as an isolated background child process. Because `go-boost` is a statically compiled pure Go binary with zero external dependencies, initialization completes in **under 3 milliseconds** with approximately 8 MB memory footprint.
3. **Protocol Handshake & Capability Negotiation**: The client transmits a JSON-RPC `initialize` frame. `go-boost` negotiates across the published MCP revisions it supports (`2025-11-25`, `2025-06-18`, `2025-03-26`, `2024-11-05`), echoing the client's version when it is one of them and otherwise replying with the newest it speaks. It advertises only capabilities it actually implements: tools, prompts, resources, interactive argument completion (`completions`), and logging level control. The client acknowledges with `notifications/initialized`.
4. **Dynamic Catalog Discovery & Argument Completion**: The client queries `tools/list`, `prompts/list`, and `resources/list`. `go-boost` replies with all 21 native tools in a stable, alphabetically sorted order, complete with JSON Schema validation specifications, prompt templates, and dynamic URI definitions. When an agent types tool arguments, `completion/complete` autocompletes candidates drawn from the project itself, such as its discovered connections and interfaces.
5. **Autonomous Context Acquisition Loop**: During active developer chat sessions, the AI agent consults `AGENTS.md` and triggers tools autonomously (`tools/call`). `go-boost` inspects Go ASTs or database structures statically, returning contextual answers instantly.
6. **Stream Separation Guarantee**: All JSON-RPC request and response payloads flow exclusively through `stdin` and `stdout`. Internal engine logs, panic diagnostics, and debug traces are directed strictly to `stderr`. This architectural separation guarantees that stdout is never corrupted by unexpected terminal text or logs.

---

### 2. Three Ways Tools Are Executed

Once `go-boost` is active, tools can be triggered through three different mechanisms:

#### Method A: Autonomous Execution by AI Agent
The bundled **go-boost-pro** Agent Skill, which `go-boost init` installs into `.claude/skills/go-boost-pro/`, instructs the AI assistant to invoke tools autonomously:

- **At Session Start**: The AI calls `app_info` proactively to inspect your Go version, router, and ORM dependencies.
- **When Reading or Writing Structs**: The AI calls `ast_inspect` to examine field names, types, and validation tags (`json`, `validate`, `gorm`), eliminating typos in DTOs.
- **When Finding Implementation Details**: The AI calls `find_implementations` to locate which struct implements a repository or service interface.
- **When Adding HTTP Endpoints**: The AI calls `route_list` to check existing paths and avoid route collisions.
- **When Checking Concurrency Health**: The AI calls `concurrency_check` to verify goroutines, mutex locks, and context cancellation.
- **When Auditing Security**: The AI calls `security_scan` to verify there are no SQL injections, hardcoded secrets, or insecure TLS configurations.
- **When Scaffolding Tests**: The AI calls `mock_generate` to build thread-safe mock implementations for interfaces.
- **When Generating API Docs**: The AI calls `openapi_generate` to produce OpenAPI 3.0 specifications from route definitions.
- **When Cleaning Up Code**: The AI calls `deadcode_detect` to locate unreferenced functions, structs, and interfaces.
- **When Debugging Errors or Panics**: The AI calls `last_error` and `read_logs` to pinpoint file names and line numbers immediately without asking the developer to copy-paste terminal logs.
- **Before Completing Tasks**: The AI calls `code_check` (`go vet`) and `test_runner` (`go test`) to ensure the generated code compiles cleanly and passes all test assertions.

#### Method B: Interactive Prompts in Chat
Developers can prompt the AI assistant directly to execute specific tools using natural language:

| Developer Chat Prompt | Tool Invoked by AI |
| :--- | :--- |
| "Scan our codebase for SQL injection and security vulnerabilities" | `security_scan` |
| "Generate a mock struct for PaymentGateway interface" | `mock_generate` |
| "Generate an OpenAPI 3.0 specification for our routes" | `openapi_generate` |
| "Scaffold a new SQL migration for the orders table" | `migration_generate` |
| "Find any dead or unreferenced code in the repository" | `deadcode_detect` |
| "Check which struct implements the PaymentGateway interface" | `find_implementations` |
| "Audit our background worker for concurrency leaks" | `concurrency_check` |
| "Check if database columns match our Go struct models" | `schema_struct_diff` |
| "Run memory benchmarks on the serializer package" | `bench_runner` |
| "Check the database table structure for this app" | `db_schema` (summary mode) |
| "Run a query to select the top 5 users" | `db_query` |
| "Show all registered routes in this project" | `route_list` |
| "Check if there are any recent panics in backend logs" | `last_error` |
| "Run unit tests for the internal/service package" | `test_runner` |
| "Inspect the User struct and its validation tags" | `ast_inspect` |
| "Check for any go vet or compilation issues" | `code_check` |
| "Look up the official documentation for net/http.Client" | `go_doc` |

#### Method C: Direct Terminal Execution (Without AI)
Developers can also use `go-boost` directly from the terminal without opening an AI chat:

```bash
# All examples assume a global install. With a project tool install,
# prefix each command with "go tool".

# View all HTTP routes parsed statically from AST
go-boost routes

# Inspect any struct or interface statically
go-boost inspect User

# Run static concurrency audit and compiler vet
go-boost check

# Run benchmarks with memory profiling
go-boost bench ./pkg/...

# Run security audit for SQL injection and secrets
go-boost security

# Generate mock implementation for an interface
go-boost mock UserRepository

# Generate OpenAPI 3.0 specification
go-boost openapi

# Scaffold SQL migration from schema struct diff
go-boost migrate add_users_table

# Detect dead or unused code
go-boost deadcode

# View project stack health and diagnostics
go-boost status

# Inspect database tables directly in the terminal
go-boost schema --summary
```

---

### 3. End-to-End Real-World Scenario

Here is an example workflow when a developer requests a new feature:

```text
User: "Please add a POST /api/v1/checkout endpoint with input validation"

[Step 1] AI invokes app_info
         -> Discovers stack: Gin, GORM, slog, validator.v10.

[Step 2] AI invokes ast_inspect on path "./internal/domain"
         -> Examines Order and Item structs, noting `validate:"required,min=1"`.

[Step 3] AI invokes find_implementations for "OrderRepository"
         -> Locates GormOrderRepository in internal/repository/order.go.

[Step 4] AI invokes route_list
         -> Reviews current route groups registered in routes.go.

[Step 5] AI writes handler and checkout service code.

[Step 6] AI invokes concurrency_check
         -> Verifies context cancellation and mutex locking hygiene.

[Step 7] AI invokes security_scan
         -> Confirms no SQL injection or parameter pollution vulnerabilities.

[Step 8] AI invokes code_check
         -> Runs `go vet ./...` (Result: No issues found).

[Step 9] AI invokes test_runner on package "./internal/service"
         -> Runs `go test` (Result: All tests passed successfully).

AI: "The checkout endpoint has been created, security audited, and all tests are passing."
```

---

### 4. How to Verify Tool Activation

To verify that the `go-boost` MCP server is running properly in your editor:

1. **Cursor**:
   - Open the Command Palette (`Cmd + Shift + P` or `Ctrl + Shift + P`).
   - Type `MCP: List Servers`.
   - Verify that `go-boost` shows an active status with a green indicator.
2. **Claude Code**:
   - Type `/mcp` in the Claude Code prompt.
   - Verify that `go-boost` is listed with 20 active tools.
3. **Google Antigravity and Gemini CLI**:
   - Type in chat: *"Run app_info via go-boost"*.
   - The assistant will invoke the tool and display your application metadata.
4. **Manual Terminal Test**:
   Test the JSON-RPC stdio handshake directly via pipeline:
   ```bash
   echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | go-boost mcp
   ```
   The binary will respond with formatted JSON containing all 20 registered tools.

---

## Requirements

**Go 1.22 or newer** is the only requirement for the analysis, generation, and diagnostic tools. They read your source with the standard library and need nothing else installed.

**The five database tools need a command line client** for whichever engine you use. go-boost drives the official client rather than bundling a driver, which is what keeps it at zero Go module dependencies:

| Engine | Client required | Install |
| :--- | :--- | :--- |
| SQLite | `sqlite3` | Preinstalled on macOS. `apt install sqlite3`. [Windows builds](https://sqlite.org/download.html) |
| PostgreSQL | `psql` | `brew install libpq` or `apt install postgresql-client` |
| MySQL / MariaDB | `mysql` | `brew install mysql-client` or `apt install mysql-client` |

The tools affected are `db_query`, `db_schema`, `db_connections`, `schema_struct_diff`, and `migration_generate`. Every other tool works without them.

You do not have to guess what is available. `app_info` reports which clients it found on the machine, so an agent knows up front which tools it can use:

```json
"capabilities": {
  "external_tools": [
    { "name": "sqlite3", "available": true,  "path": "/usr/bin/sqlite3" },
    { "name": "psql",    "available": false, "install": "brew install libpq ..." }
  ]
}
```

When a client is missing, the error says exactly how to install it rather than only reporting the absence.

---

## Installation Guide

### 1. As a project tool (recommended, Go 1.24+)

This pins go-boost in your `go.mod` the way `composer require --dev` pins a PHP
dev dependency. Everyone who clones the repository gets the same version, and
nobody has to install anything globally.

```bash
go get -tool github.com/wahyunoerr/go-boost/v2/cmd/go-boost@latest
```

Your `go.mod` gains a `tool` directive:

```
tool github.com/wahyunoerr/go-boost/v2/cmd/go-boost
```

The `/v2` in the path is Go's semantic import versioning: any module at major
version 2 or above carries its major version in the path. The command you run
afterwards is still just `go tool go-boost`.

Run it through the Go toolchain:

```bash
go tool go-boost init
go tool go-boost status
```

This is the option to choose if you work in a team. Because the command is
`go tool go-boost` rather than a path on your disk, the generated MCP
configuration works on every machine and can be committed.

### 2. As a global binary (Go 1.22+)

```bash
go install github.com/wahyunoerr/go-boost/v2/cmd/go-boost@latest
```

Ensure `$GOPATH/bin` is on your `PATH`:

```bash
export PATH=$PATH:$(go env GOPATH)/bin
```

Then use `go-boost` directly:

```bash
go-boost init
```

### 3. Building from source

```bash
git clone https://github.com/wahyunoerr/go-boost.git
cd go-boost
go build -o bin/go-boost ./cmd/go-boost
sudo mv bin/go-boost /usr/local/bin/
```

### Pinning a specific version

```bash
go get -tool github.com/wahyunoerr/go-boost/v2/cmd/go-boost@v2.4.2
```

### Verification

```bash
go tool go-boost version   # project tool install
go-boost version           # global install
```

### Which install method ends up in your MCP config

`go-boost init` writes the invocation that will actually work on other
machines, in this order:

| Situation | Generated command | Portable |
| :--- | :--- | :--- |
| `tool` directive in `go.mod` | `go tool go-boost mcp` | Yes, safe to commit |
| `go-boost` found on `PATH` | `go-boost mcp` | Yes, if teammates also installed it |
| Neither | absolute path to your binary | No, keep it gitignored |

`init` tells you which one it chose. If it falls back to an absolute path, add
the tool directive and run `init` again to make the config shareable.

When `go.mod` lives in a subfolder of a Git repository, for example `backend/`
in a monorepo, assistants are usually opened at the repository root. With the
`tool` directive, `init` also writes the same four configs at that root using
`go -C backend tool go-boost mcp`, so the server always starts inside the
module. The root is left as it is when it is a Go module itself or already
starts the server for another module. Without the directive the root is left
untouched and `init` prints the command that enables it.

### Staying up to date

Release builds of go-boost check for a newer release at most once a day. The check runs
`go list -m github.com/wahyunoerr/go-boost/v2@latest`, so it uses your own `GOPROXY`,
`GOPRIVATE`, and `GONOSUMDB` settings, gives up after about 3 seconds, and stores the answer in
your user cache directory (`go-boost/update.json`). When a newer release exists:

- CLI commands print a short notice on stderr, never on stdout, so JSON output stays clean.
- The MCP server keeps stdout for JSON-RPC only and reports the new release through the
  `go_boost_update` field of `app_info`, so your assistant can tell you.
- `go-boost upgrade` (or `go tool go-boost upgrade`) installs it and, inside a Go module,
  refreshes your guidelines and skills.

Your `go.mod` only changes when you run `upgrade` yourself. To control the check:

| Variable | Effect |
| :--- | :--- |
| `GO_BOOST_NO_UPDATE_CHECK=1` | Never check for updates |
| `CI=true` | Skipped automatically in CI |
| `GOPROXY=off` in the environment | Skipped, since no proxy may be contacted |
| `GO_BOOST_AUTO_UPGRADE=1` | Upgrade automatically, only for binaries installed with `go install` |

---

## Quick Start

### Step 1: Navigate to Your Go Project
```bash
cd /path/to/your/go-project
```

### Step 2: Initialize go-boost
```bash
go tool go-boost init    # or: go-boost init
```
This command inspects your codebase, detects frameworks and libraries, reads
your actual directory structure, and creates:
- MCP configurations: `.mcp.json`, `.cursor/mcp.json`, `.vscode/mcp.json`, `.gemini/settings.json`
- AI guidelines: `AGENTS.md`, `CLAUDE.md`, `.cursorrules`, written inside a marked block so your own text stays untouched
- Agent Skills in `.claude/skills/`: the bundled skills, including `go-boost-pro` with its reference playbooks, plus any of your own from `.ai/skills/`
- A `Makefile` with `run`, `test`, `check`, `bench`, and `mcp` targets, only when the project has none

`init` never discards work you did yourself. An existing `.mcp.json` keeps
every other server you had configured. Re-running `init` is safe and idempotent.

### It adapts to your layout instead of imposing one

go-boost does not require a particular directory structure. `init` and `app_info` read the
directories you actually have, so the agent
places new code where your existing code lives. It recognises layer names
beyond the Go community defaults, including `controllers`, `services`,
`storage`, `models`, `delivery`, and `transport`, and it detects whether your
project is organised by layer, by feature, or kept flat.

For a project laid out by feature, the detected layout contains:

```markdown
## Project Layout

- **Entry points**: `./cmd/api`, `./cmd/worker`
- **Source roots**: `internal`
- **HTTP handlers**: `internal/order/handler`, `internal/user/handler`
- **Business logic**: `internal/order/service`
- **Data access**: `internal/user/repository`
- **Feature modules**: `order`, `user`
- **Migrations**: `db/migrations`

This project groups code by feature. A new feature gets its own directory
containing every layer it needs; do not add a shared top-level layer directory.
```

The same command on a flat single-package project instead records that the
project is flat and tells the agent not to introduce a directory tree.

### Step 3: View Project Stack Status
```bash
go-boost status
```

---

## Editor & AI Assistant Setup

### 1. Google Antigravity and Gemini CLI
`go-boost init` writes `.gemini/settings.json` for you, which is where Gemini CLI reads project-scoped MCP servers from. Nothing else is needed.

To register it by hand instead, after a project tool install:
```bash
gemini mcp add -s project -t stdio go-boost go tool go-boost mcp
```

Or after a global install:
```bash
gemini mcp add -s project -t stdio go-boost go-boost mcp
```

The generated file looks like this:
```json
{
  "mcpServers": {
    "go-boost": {
      "command": "go",
      "args": ["tool", "go-boost", "mcp"]
    }
  }
}
```

Use `-s user` instead of `-s project` to register it globally in `~/.gemini/settings.json`.

### 2. Cursor
Running `go-boost init` automatically generates `.cursor/mcp.json`.
To configure manually in Cursor settings:
1. Press `Cmd + Shift + P` (or `Ctrl + Shift + P`).
2. Select `MCP: Open MCP Settings`.
3. Add the following entry:
```json
{
  "mcpServers": {
    "go-boost": {
      "command": "go-boost",
      "args": ["mcp"]
    }
  }
}
```

### 3. Claude Code
Claude Code automatically discovers `.mcp.json` and `.claude/skills/` in the project root.
To add manually via the Claude CLI:
```bash
claude mcp add -s local -t stdio go-boost go-boost mcp
```

### 4. VS Code Copilot and Cline
`.vscode/mcp.json` is generated during `go-boost init`:
```json
{
  "mcpServers": {
    "go-boost": {
      "command": "go-boost",
      "args": ["mcp"]
    }
  }
}
```
Reload the VS Code window (`Developer: Reload Window`) to discover the tools.

### 5. Windsurf
Windsurf reads MCP servers from a single file in your home directory rather than from the project, so `go-boost init` does not write it. Add the block yourself to `~/.codeium/windsurf/mcp_config.json`.

After a project tool install:
```json
{
  "mcpServers": {
    "go-boost": {
      "command": "go",
      "args": ["tool", "go-boost", "mcp"]
    }
  }
}
```

After a global install, use `"command": "go-boost"` with `"args": ["mcp"]`. Because this file is global, the project tool form only works for projects that declare the tool directive.

### 6. Zed Editor
Open the Zed settings file with the `zed: open settings file` command and add a `context_servers` entry. `go-boost init` does not write this one, because Zed documents MCP servers in the user settings file rather than a project file.

After a project tool install:
```json
{
  "context_servers": {
    "go-boost": {
      "command": "go",
      "args": ["tool", "go-boost", "mcp"],
      "env": {}
    }
  }
}
```

After a global install, use `"command": "go-boost"` with `"args": ["mcp"]`.

---

## CLI Commands Reference

Every example below is written as `go-boost <command>`, which is what you type
after a global install. If you installed go-boost as a project tool, prefix each
one with `go tool`:

```bash
go-boost status           # global install
go tool go-boost status   # project tool install
```

Commands that produce a document write it to standard output, so you choose
where it goes:

```bash
go tool go-boost openapi > openapi.json
go tool go-boost mock UserRepository > internal/domain/user_mock.go
```

### `go-boost init`
Scans the project, generates MCP configurations (`.mcp.json`, `.cursor/mcp.json`, `.vscode/mcp.json`, `.gemini/settings.json`), AI guidelines (`AGENTS.md`, `CLAUDE.md`, `.cursorrules`), and a `Makefile` when the project has none, then installs the bundled Agent Skills plus your own from `.ai/skills/`. Re-running it is safe: your own content is preserved.

### `go-boost upgrade`
Installs the latest release the same way go-boost was installed, then, inside a Go module, runs `update` from the module root so guidelines and skills match the new version. A binary in `GOBIN` or `GOPATH/bin` upgrades itself; otherwise a module whose `go.mod` has the `tool` directive is upgraded. In a project with the `tool` directive it runs `go get -tool github.com/wahyunoerr/go-boost/v2/cmd/go-boost@latest` and `go tool go-boost update`; otherwise it runs `go install github.com/wahyunoerr/go-boost/v2/cmd/go-boost@latest` and then `update` from that release through `go run`.

### `go-boost run [command...]`
Supervises application or build execution with zero-latency streaming. Upon crash, compilation error, runtime panic, or port conflict, it immediately halts and displays an instant visual diagnostic box showing the exact file, line number, source code snippet with pointer arrow, root cause analysis, and actionable fix:
```text
$ go-boost run make run
========================================================================
🚨 GO-BOOST INSTANT DIAGNOSTIC: Runtime Panic
========================================================================
📍 Location : cmd/api/main.go:45
💥 Message  : runtime error: invalid memory address or nil pointer dereference

📄 Source Context:
------------------------------------------------------------------------
     43 |   cfg, err := config.Load()
->   45 |   dbVersion := cfg.Database.Version
     46 |   log.Printf("DB Version: %s", dbVersion)
------------------------------------------------------------------------

💡 Root Cause:
   Attempted to read or write a struct field or invoke a method on a pointer that is nil.

🛠️ Suggested Fix:
   Check if the pointer variable is nil before accessing its fields or methods.

📡 Saved to .go-boost/last_error.json (Synchronized with MCP)
========================================================================
```

If run without arguments, `go-boost run` automatically detects `Makefile` with a `run:` target, or locates the application entry point in `cmd/` or `main.go`.

### `go-boost mcp`
Runs the standard Model Context Protocol server over `stdio` (JSON-RPC 2.0).

### `go-boost status [--format=text|json]`
Prints a diagnostic summary including module name, Go version, framework, ORM, logger, detected architecture, and route counts.

### `go-boost routes [--format=text|json]`
Scans the AST and prints all registered HTTP endpoints. Group prefixes are resolved across functions, so routes registered in a helper keep the prefix the caller gave them:
```text
METHOD   PATH                           HANDLER                        LOCATION
-----------------------------------------------------------------------------------------
GET      /api/v1/users                  HandleGetUsers                 internal/handler/user.go:24
POST     /api/v1/users                  HandleCreateUser               internal/handler/user.go:38
GET      /health                        HandleHealth                   cmd/api/main.go:42
```

### `go-boost inspect <symbol>`
Inspects any Go struct or interface statically:
```text
$ go-boost inspect User
📦 Struct: User
   Location: internal/domain/user.go:12
   Fields:
     - ID: uint `json:"id" gorm:"primaryKey"`
     - Email: string `json:"email" validate:"required,email"`
```

### `go-boost check [--format=text|json]`
Runs the concurrency audit and `go vet` in one command. The audit reports a mutex held across an early return, a cancel function that is never called, and goroutines started in a loop with nothing waiting on them. Returns exit code `2` when it finds something.

### `go-boost bench [package]`
Runs benchmarks with memory allocation profiling (`-benchmem`):
```text
$ go-boost bench ./pkg/parser/...
BENCHMARK                           ITERATIONS   SPEED           MEMORY       ALLOCS
---------------------------------------------------------------------------------------------
BenchmarkParseAST-8                 50000        24100.00 ns/op  4096 B/op    18 allocs/op
```

### `go-boost schema [--summary] [--filter=<table_name>]`
Inspects the database schema directly in your terminal.

### `go-boost security [path] [--format=text|json|sarif]`
Scans for SQL injection, hardcoded credentials, command injection, path traversal, and weak TLS configuration. An optional directory narrows the scan. Returns exit code `2` when it finds something, so it works as a CI gate:
```text
$ go-boost security
🛡️  Running static security and vulnerability audit...
🚨 Found 1 potential security vulnerability(ies):

   [HIGH] Suspected hardcoded secret or credential in 'apiKey' (File: internal/auth/token.go:3)
        Remediation: Load secrets from environment variables or a secret manager, and rotate this value if it was ever real.
```

Use `--format=sarif` to upload the result to GitHub code scanning. Paths in the SARIF output are repository-relative, so findings map onto the right files. Code scanning is free for public repositories; for a private repository it needs GitHub Advanced Security, which is only available on a Team or Enterprise plan. The exit code works everywhere, so a private repository can gate on `go-boost security` alone without any of that.

**Adopting the scanner on an existing codebase.** A project that already has findings does not have to fix them all before the gate is useful. Record them once and the scanner will only report what is new:

```bash
go-boost security --write-baseline   # writes .go-boost-security.baseline.json
go-boost security                    # reports only findings absent from the baseline
go-boost security --no-baseline      # reports everything again
```

A finding is matched by its type, file, and message, so it survives the line moving. A finding that is not in the baseline still fails the build. Commit the baseline file and shrink it over time.

### `go-boost mock <interface>`
Generates a compiling, concurrency-safe mock for an interface and prints it to standard output. Embedded interfaces, variadics, unnamed parameters, and generics are all handled, and the output includes a compile-time assertion that the mock satisfies the interface:
```bash
$ go-boost mock UserRepository > internal/domain/user_repository_mock.go
```

An interface that embeds one from another package cannot be expanded from the AST alone; go-boost reports that instead of emitting a mock that would not compile.

### `go-boost openapi [--title=...] [--version=...]`
Scans the routes discovered in the AST and prints an OpenAPI 3.0 document to standard output. The title defaults to your module name and the version to `1.0.0`:
```bash
$ go-boost openapi --title="Store API" --version="2.1.0" > openapi.json
```

The generated document describes paths, methods, and path parameters. Request and response schemas are not inferred from handler bodies.

### `go-boost migrate [name]`
Compares the live database schema against your Go struct tags and writes timestamped up and down migrations for the columns that are missing. The name is optional and is used in the file names:
```text
$ go-boost migrate add_users_table
🔄 Comparing database schema with Go struct models...
✨ Successfully generated migration files:
   Up  : migrations/20260916103000_add_users_table.up.sql
   Down: migrations/20260916103000_add_users_table.down.sql
```

This requires a reachable database. It reports that the schema is already in sync when there is nothing to generate.

### `go-boost deadcode [path] [--format=text|json]`
Scans the AST for unreferenced functions, structs, and interfaces, matching symbols per package so that same-named types in different packages are not confused. Returns exit code `2` when it finds something:
```text
$ go-boost deadcode
🔍 Scanning AST for unreferenced/dead declarations...
⚠️ Found 2 unreferenced declaration(s):

KIND         NAME                           LOCATION
--------------------------------------------------------------------------------
func         legacyHelper                   internal/util/old.go:14
struct       UnusedConfig                   internal/config/draft.go:7
```

### `go-boost update`
An alias for `init`. Re-scans dependencies and layout, then refreshes the generated guideline block and installed skills.

---

## Exit Codes

The analysis commands are usable as CI gates:

| Code | Meaning |
| :--- | :--- |
| `0` | Success, and no findings |
| `1` | The command itself failed (bad arguments, unreadable project, tool error) |
| `2` | The command ran successfully and reported findings |

`security`, `check`, and `deadcode` return `2` when they find something, so a pipeline step fails without needing to parse output:

```yaml
- name: Security audit
  run: go-boost security --format sarif > results.sarif
```

`go-boost run` propagates the supervised process's own exit code.

## Context Architecture: Guidelines and Skills

Context is split into two tiers to optimize LLM token usage:

### 1. Guidelines (Loaded Upfront)
Stored in `AGENTS.md`, `CLAUDE.md`, and `.cursorrules`. Covers baseline rules:
- Propagating `ctx context.Context` through I/O calls and handlers.
- Wrapping errors with `fmt.Errorf("...: %w", err)` and inspecting via `errors.Is` and `errors.As`.
- Idiomatic Go naming conventions.
- Calling `app_info` and `ast_inspect` at the start of tasks.

### 2. Skills (Loaded On Demand)
`go-boost init` installs these Agent Skills into `.claude/skills/`, and the assistant loads each one only when it is relevant: `go-error-handling`, `go-table-tests`, `go-concurrency-safety`, `go-clean-architecture` (Clean or Hexagonal Architecture projects only), and `go-boost-pro`, the orchestration protocol for all 21 tools with its concurrency, clean architecture, and security and schema reference playbooks.

To add your own, place a skill folder at `.ai/skills/<name>/SKILL.md` and run `go-boost init` or `go-boost update`. A custom skill with the same name replaces the bundled `SKILL.md`; reference files ship only with the bundled skills.

---

## Support

go-boost is free and MIT licensed, with no paid tier. If it saves you time, you can support its development:

- Star the repository on [GitHub](https://github.com/wahyunoerr/go-boost) so other Go developers can find it.
- Buy the maintainer a coffee through [GitHub Sponsors](https://github.com/sponsors/wahyunoerr).

---

## License

Everything in this repository, including the CLI, the MCP server, the generated guidelines, and the bundled Agent Skills, is licensed under the [MIT License](LICENSE).
