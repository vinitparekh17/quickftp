# QuickFTP Agent Guide

## What this project is

QuickFTP is a Go deployment tool for publishing Angular and .NET build artifacts to FTP or explicit FTPS hosts. The desktop shell is built on Wails v2 with a Svelte + TypeScript frontend.

The module is `quickftp` and targets Go 1.26.5. SQLite uses the pure-Go `modernc.org/sqlite` driver. On Windows, saved connection passwords use Windows Credential Manager; non-Windows builds use an in-memory credential store for development and tests.

## What is implemented

- `internal/storage`: SQLite open, versioned migrations (`migrations.go`, tracked by `user_version`), AppData paths, connection and project persistence, deployment journal records, pending-deployment queries, list/delete CRUD operations.
- `internal/creds`: credential-store interface with Windows Credential Manager and non-Windows in-memory implementations.
- `internal/projecthandler`: Angular and .NET build runners, output discovery (also for `-r <runtime>`), artifact include/exclude and server keep rules, and streamed stdout/stderr callbacks.
- `internal/transfer`: FTP and explicit FTPS client, recursive listing, binary file operations, journaled deployment, local per-deployment backups, checksum verification, uncertain-operation reconciliation, stale-file deletion, and explicit rollback.
- `internal/source`: reads the git commit of a build and whether there were uncommitted changes.
- `internal/deploy`: `Service` connects saved profiles, credentials, handlers, and the transfer engine. `Prepare` builds and compares without changing the server, `Execute` carries out what was approved, `Rollback` undoes a run. The rules for production are in `production.go`.
- `app.go` & `main.go`: Wails v2 runtime shell binding Go backend methods to the desktop UI, providing DTO conversions, background deployment lifecycle, and real-time event streaming (`deploy:started`, `deploy:phase`, `deploy:log`, `deploy:prepared`, `deploy:complete`, `deploy:error`, `deploy:cancelled`). `deployment.go` holds the prepared review until the user starts it.
- `menu.go`: native menu. It only shows the shortcuts; the page handles the keys, because Wails passes every key to it. `menu_test.go` checks that `commands.ts` knows every command and shortcut.
- `frontend/`: Svelte 5 + TypeScript UI in one window, without pages or a sidebar:
  - Target bar with two pickers, project and connection, that also shows server, folder, environment and encryption. While a deployment runs it shows that target and the pickers are off. `Picker.svelte` is the shared list with search.
  - History and Detail panes with a movable divider. The detail pane has Summary, Files, Log and Server files, and shows the review before a deployment.
  - Output, transfers and application log at the bottom; recovery bar for interrupted deployments.
  - `workspace.ts` holds selection and layout, `actions.ts` what the user can do, `commands.ts` menu commands and keys, `events.ts` backend events, `projectLinks.ts` which connection a project opens with.
- `cmd/ftp-spike`: opt-in live protocol probe for login, listing, upload, download, rename, and delete. It requires `QUICKFTP_FTP_HOST`, `QUICKFTP_FTP_USERNAME`, and `QUICKFTP_FTP_PASSWORD`; optional variables are `QUICKFTP_FTP_PORT`, `QUICKFTP_FTP_PROTOCOL` (`ftp` or `ftps_explicit`), `QUICKFTP_FTP_TLS_VERIFY`, and `QUICKFTP_FTP_REMOTE_ROOT`.

Deployment order is deliberate: review and approve the list of files, compare build and server with it again, snapshot and verify the current remote files, upload all files that differ to temporary names, verify their SHA-256, only then replace targets with pages last, then remove files that are not in the build only if `Options.DeleteExtra` is set. Backups are written below the configured backup root in a `deployment-<id>` directory. IIS `app_offline.htm` handling is opt-in through `deploy.Options`; it applies to ASP.NET Core hosted on IIS.

## Roadmap & Execution Status

The application architecture spans four core milestones. The desktop shell and complete UI (Phases 3 & 4) are implemented and functional. Versioned migrations and crash recovery (Phase 2) are done; hardening against live FTP servers (Phase 1) remains the active focus.

| Phase | Milestone | Status | Primary Goal |
|-------|-----------|--------|--------------|
| **Phase 1** | Live Protocol & Cancellation Hardening | *In progress* | Prove real FTP/FTPS behavior, enforce mid-transfer cancellation, and verify IIS lock release. |
| **Phase 2** | Storage & Recovery Maturation | **Done** | Versioned SQLite migrations and the crash-recovery contract. |
| **Phase 3** | Wails Shell & Event Bridge | **Done** | Initialized Wails v2 runtime, exposed Go backend bindings, and streamed build/transfer progress events. |
| **Phase 4** | Desktop Frontend Implementation | **Done** | Built TypeScript screens for Connections, Projects, Deployment execution, Startup Recovery, and History. |

### Phase 1 — Live Protocol & Cancellation Hardening *(In Progress / Next)*

- Stand up integration tests against a controlled FTP and explicit FTPS server, covering TLS verification, protected data transfers, passive mode, server-specific rename behavior, connection loss, and permissions.
- Review cancellation and timeout behavior during active FTP data transfers. The FTP library's operations are synchronous; passing a context to dial does not make an in-progress transfer fully cancellable. Investigate wrapping data-channel reads so cancellation closes the underlying connection.
- Test `IISOfflinePage` against the intended IIS hosting mode and confirm whether a configured ASP.NET Core deployment needs it.
- Validate `cmd/ftp-spike` against real servers and document any server-specific quirks discovered.

### Phase 2 — Storage & Recovery Maturation *(Completed)*

- `storage.migrations` holds ordered steps; each commits together with its `user_version`. A database from a newer version is refused.
- Recovery contract: rollback is explicit, with no automatic resume or rollback. Interrupted runs are shown on launch and can be rolled back, or closed without touching the server. Every rollback attempt is stored in `rollbacks`; the original failure reason is kept.
- Still open: undoing a *completed* run, and rollback progress in the UI.

### Phase 3 — Wails Shell & Event Bridge *(Completed)*

- Initialized Wails v2 runtime (`app.go`, `main.go`, `wails.json`).
- Exposed connection and project CRUD through Wails bindings, returning typed DTOs.
- Progress-event bridge streaming build output (`deploy:log`) and transfer lifecycle events (`deploy:started`, `deploy:phase`, `deploy:complete`, `deploy:error`) in real time.

### Phase 4 — Desktop Frontend Implementation *(Completed)*

- One-window workspace that replaced the earlier sidebar and pages. Tested in Chromium at 900×600 and 1920×1080 against the real backend and an FTP server; not yet run on Windows.

## Working conventions

- Keep project-specific build/artifact logic in `internal/projecthandler`; keep remote operations and deployment ordering in `internal/transfer`.
- Do not retry a failed upload, rename, or delete blindly. Inspect remote state first because the server may have completed an operation before its reply was lost.
- Never edit a released entry in `storage.migrations`; append a new step.
- A run's server is the target saved in its `deployments` row, not the connection profile, which can be edited. `MarkRemoteWrite` must succeed before a run's first change to the server.
- There is no way to deploy without a review, for any environment. `Engine.Deploy` only takes a `transfer.Review`, and `Service.Execute` compares the build and the server with it before a run is recorded. `changes` in `review.go` decides which differences count; the check after the backup only looks at files that will be replaced or deleted.
- Manual transfers run strictly in the order they were added (`queue.go`): a worker takes a place in the `Gate` first and a job after that. The transfers list shows the same order.
- Every manual transfer borrows its own connection (`FTPClient.Lane`), because one control connection moves one file at a time. A server that refuses another connection gets fewer. A refused login is remembered and not sent for every waiting file.
- A deployment works on several files at once (`Engine.each`), each on its own lane. Whatever it does after the review goes through `each` or `once`, because its lanes may be all the connections that the server allows. The live site may only change after every file of the run is staged and verified.
- A build file is only left out as "already the same" if this run's backup has the same SHA-256. Never decide that by size or time.
- `dropStaged` removes temporary files of a stopped run, but never one whose replacement has started: it can be the only new copy.
- `Occupied` decides whether an upload would replace a file. A file only counts as missing if SIZE and a recent listing agree; never drop one of the two.
- The review starts with the backup mode `without_excluded` (Subsequent). It must stay possible to roll back such a run, so nothing may ever write to or delete an excluded path.
- A preparation is not a run: it is only recorded if it fails. Cancelling it leaves nothing behind.
- The rules for production are enforced in `Service.check`. The frontend only shows them. An exception needs a reason and counts for one host and port.
- Rollback rules live in `transfer.CheckRollback` and `deploy.Service.PlanRollback`. The frontend shows `canRollBack` and `rollbackBlocked`; it must not decide by itself.
- Once a live file is deleted for replacement, the rename must finish; see `Engine.putInPlace`. Do not make that step cancellable.
- UI text may only claim what was checked. Do not call replacement atomic.
- No keyboard shortcut may start a deployment, a rollback or a remote deletion without a question. Ask with `ask()` in `workspace.ts`, not `confirm()`; the focus starts on Cancel. In the review, Enter only starts a deployment to production after its name was typed.
- `DeleteExtra` must never delete a file that `projecthandler.KeepMatcher` protects. Projects without a saved `keep` list use `DefaultKeep`; `projectRules.ts` shows the same list, and a test compares them.
- Never repeat a refused login; it can lock the account.
- `project_connections` links projects to connections. It only helps to choose: a deployment never depends on it, and a run's target is what its row says. Never select a connection by itself that is not linked to the project.
- Motion only uses opacity and transform, takes at most 200 ms, and never delays an action. Use `press()` for choices that can be undone and `onclick` for everything that changes a server or deletes something. An element that fades must not react any more, and opening something again must create a new instance (`{#key}`).
- The look is indigo on cool off-white, never pinkish: neutral colours must not have more red than green. It has rounded panes on a tinted window, pills for results and environments, IBM Plex Sans for text and headings (`--sans`) and IBM Plex Mono for paths, commands and logs (`--mono`), only in the weights 400 and 600. Both are bundled and loaded in `main.ts` before the first screen. They were chosen because I, l and 1 look different in server names and all digits are equally wide; a replacement needs both. `--gold` is only for decoration. No cards, charts or pictures that do not help to deploy.
- Every colour is a variable at the top of `global.css`; no pure white. `--chrome` is repeated in `index.html` and `main.go` for the first frame. Text needs a contrast of 4.5 on every surface.
- New components use Svelte 5 runes. The window must stay usable at 900×600; server and environment are never cut off.
- Do not delete or replace a remote file until its backup is present and verified. Keep each deployment's backup path isolated.
- Never log passwords or credential blobs. The FTP spike performs real writes and deletes a uniquely named probe; a failed run may leave a probe file on the server.
- `cmd/spike` is an older storage/credential smoke program. It writes a sample connection and credential, so do not run it casually against a user's normal profile.
- Prefer focused tests with temporary SQLite databases and mock `transfer.Client` implementations. Do not require a live server for unit tests.

### Security conventions

- **Zero plaintext secrets**: Never store connection passwords in SQLite or JSON files. On Windows, delegate to Windows Credential Manager (`creds.Store`); for tests, use `store_other.go` in-memory.
- **Redacted DTOs**: Never return passwords from backend DTOs to the frontend or over Wails events.
- **Path traversal prevention**: All local and remote paths must be normalized and checked with `safeRelative()` to prevent `..` and drive escapes.
- **Transport security**: Default to explicit FTPS with TLS 1.2+ and certificate verification. Only bypass certificate validation if explicitly configured by the user.

## Useful commands

### Backend & Tests
```powershell
go test ./...
go vet ./...
go build ./...
go run ./cmd/ftp-spike
```

### Desktop & Frontend
```powershell
# Run desktop app in live-reloading dev mode
wails dev

# Build production Windows executable (build/bin/QuickFTP.exe)
wails build

# Typecheck and build frontend standalone
cd frontend
npm run check
npm test
npm run build
```

If the default Go build cache is inaccessible in the environment, set `GOCACHE` to a writable temporary or workspace directory for the command, then remove that generated cache afterward.
