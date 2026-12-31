# QuickFTP

QuickFTP is a desktop deployment application designed for safely publishing Angular and .NET build artifacts to remote FTP and explicit FTPS (FTP over TLS) hosts. Built with **Go**, **Wails v2**, and **Svelte + TypeScript**, it emphasizes safe, journaled, rollback-capable deployments.

---

## Key Features

- **Review First**: Before anything is sent, you see every file that is new, replaced, deleted or kept. If the server changed after your review, the deployment stops before its first change.
- **Protection for Production**: Publishing to production needs its name typed, and is blocked without a backup, over plain FTP or without a certificate check, unless you record an exception with a reason.
- **Git Commit per Deployment**: Each run records the commit it was built from, and whether there were uncommitted changes.
- **Safe, Multi-Stage Deployments**:
  1. **Planning**: Discovers build outputs and precomputes local SHA-256 digests.
  2. **Backup**: Downloads and verifies an isolated remote backup snapshot before touching any live files.
  3. **Staged Upload**: Uploads the files that differ under temporary names (`.quickftp-<id>.tmp`) and checks their SHA-256 on the server. The live files stay as they are until all of them have arrived; if this step fails, the temporary files are removed again.
  4. **IIS Lock Handling (Opt-in)**: Activates `app_offline.htm` and waits for ASP.NET Core app pools to release DLL locks. The site is only offline while files are replaced, not while they are uploaded.
  5. **Promotion**: Replaces the live files, pages (`.html`) last, and reads each one again. With a backup, the old file is deleted just before the new one is renamed, so it is missing for a moment; during this step the site is a mix of old and new files.
  6. **Optional Cleanup**: Server files that are not in the build are kept. If you tick **Delete server files that are not in this build**, they are deleted after the new files are confirmed live and backups exist. Scripts, license and settings files are protected by a list you can change per project.
- **Explicit 1-Click Rollback**: Restore the last verified remote snapshot immediately if a deployment fails or is interrupted.
- **Startup Crash Recovery**: Detects interrupted deployments on launch and offers rollback, or closes the warning if nothing was changed.
- **Secure Secret Storage**: Uses Windows Credential Manager (`wincred`) on Windows to store FTP passwords securely outside SQLite.
- **Live Deployment Cockpit**: Real-time progress bar, multi-phase tracker, and scrollable build stdout/stderr terminal.
- **Project Profiles**: Supports Angular (`npm run build`, output globbing) and .NET (`dotnet publish`, output globbing).

---

## Security Architecture

QuickFTP is engineered with a defense-in-depth approach to secret handling, network transport, file integrity, and path security:

### 1. Zero Plaintext Secrets in Storage
- **Isolated Credential Store**: Passwords are **never stored in SQLite**. The database holds only profile metadata and a cryptographic target key reference (`QuickFTP/<ConnectionName>`).
- **Windows Credential Manager**: On Windows, secrets are stored in the encrypted OS-level Credential Vault via `github.com/danieljoos/wincred` with machine-level security.
- **Redacted Frontend Bridge**: When connection profiles are fetched by the UI, passwords are systematically stripped from DTOs. Passwords flow only from user input to the credential store when explicitly saving or testing.
- **Log Sanitization**: Passwords, credential blobs, and authentication tokens are strictly forbidden from appearing in logs, journals, console output, or Wails event streams.

### 2. Transport Security (FTPS Explicit / TLS 1.2+)
- **Explicit FTPS (FTP over TLS)**: Supports RFC 4217 explicit TLS upgrades.
- **Minimum TLS 1.2**: Hardened TLS configuration requiring a minimum of TLS 1.2 (`tls.VersionTLS12`).
- **Data Channel Encryption**: Protected data channels for directory listings and file payloads with TLS session caching (`tls.NewLRUClientSessionCache`).
- **Strict Certificate Verification**: TLS validation is enforced by default. Insecure skip verification is an explicit, per-connection opt-in toggle intended solely for private testing with self-signed certificates.

### 3. Path Traversal & Escape Prevention
- **Sanitized Relative Paths**: Every artifact path and remote path is passed through `safeRelative()` which normalizes slashes, cleans relative tokens, and rejects path traversal attacks (`..`, leading slashes, backslashes, drive letters, and volume paths).
- **Directory Jails**: Local build discovery strictly verifies that output files cannot escape the configured project root before collecting artifacts.
- **Isolated Per-Deployment Backups**: Remote backups are saved under isolated subdirectories (`deployment-<id>`) with restricted permissions (`0700`), preventing cross-deployment pollution or overwriting.

### 4. Cryptographic Integrity Verification (SHA-256)
- **Pre-Upload Fingerprinting**: Local artifacts are hashed with SHA-256 before any network operations take place.
- **Pre-Promotion Staging Verification**: Remote files are uploaded to uniquely tagged staging names (`.quickftp-<id>.tmp`) and verified by comparing downloaded bytes and hashes against the local SHA-256 digest before promoting to production.
- **Backup Verification**: Each downloaded backup is compared with the size in the server listing, when the server reports one, and its SHA-256 is recorded before any replacement or deletion. FTP listings carry no hashes. A rollback checks every backup file against that SHA-256 before it changes the server.

---

## Prerequisites

Before running or building QuickFTP, ensure you have the following installed:

| Tool | Minimum Version | Note |
|------|-----------------|------|
| **Go** | 1.22+ (tested on Go 1.26) | [golang.org/dl](https://go.dev/dl/) |
| **Node.js & npm** | Node 18+ (tested on Node 24) | [nodejs.org](https://nodejs.org/) |
| **Wails CLI v2** | `v2.16.0` | Install with `go install github.com/wailsapp/wails/v2/cmd/wails@latest` |
| **Microsoft Edge WebView2** | Installed by default on Windows 10/11 | [developer.microsoft.com/microsoft-edge/webview2](https://developer.microsoft.com/en-us/microsoft-edge/webview2/) |

Check your environment health at any time:
```powershell
wails doctor
```

---

## Quick Start & Development

### 1. Clone & Install Dependencies

```powershell
# Clone the repository
git clone https://github.com/your-username/quickftp.git
cd quickftp

# Install Go dependencies
go mod download

# Install frontend dependencies
cd frontend
npm install
cd ..
```

### 2. Run in Development Mode (Live Reloading)

Launch both the Go backend and Svelte frontend with hot-reload enabled:

```powershell
wails dev
```

Any changes to Go files will trigger a background rebuild, and frontend changes update instantly via Vite HMR.

---

## Building for Production

Compile a standalone, optimized Windows desktop executable:

```powershell
wails build
```

The resulting executable will be generated at:
```
build/bin/QuickFTP.exe
```

---

## User Guide

Everything is in one window. The bar at the top always shows what would be deployed where: project, connection, environment, server, folder and encryption. Click the project (`Ctrl+1`) to choose another one; its connection comes with it. Click the connection (`Ctrl+2`) to switch, for example, from test to production. Both lists can be searched by typing. Below the bar are **History** and the **Detail** pane. Output, transfers and the application log open at the bottom with `Ctrl+J`, and `Ctrl+Shift+H` shows or hides the history.

The main actions are in the menu, and those for one item are in the menu of its row (right-click, `Shift+F10`, or the three dots in the lists of projects and connections). Press `F1` for all keyboard shortcuts. No shortcut starts a deployment or a rollback, and deleting always asks first. Drag the dividers to resize the panes, or move them with the arrow keys; double-click a divider to reset it, or drag it to the edge to hide the pane.

**Which connection belongs to which project:** a project can be linked to several connections, such as development, test and production. Choose them under **Published to** in the project, or simply pick a connection for the open project, which links it. Projects you have already deployed are linked to the connections they were deployed to. A project opens with the connection you used last for it, and never with one it is not linked to. **Remove from …** in the menu of a connection removes the link; the connection and the history stay.

### 1. Managing Connections
Choose **Connection → Add connection** (`Ctrl+Shift+N`):
- **Environment**: Development, test or production. It is shown wherever the connection can be chosen. If it is not set, the review warns that the server may be a production server, because the protection for production is off.
- **Protocol**: Choose between **FTPS (recommended)** and unencrypted **FTP**.
- **Host & Port**: Server hostname/IP and control port (default: 21).
- **Credentials**: Username and password. Passwords are saved directly to the OS Credential Manager and are never displayed or stored in plain text.
- **Folder on the server**: Directory where artifacts should be placed (e.g. `/` or `/site/wwwroot`).
- **Certificate check**: Enabled by default; uncheck only if connecting to an internal server using self-signed certificates.
- **Test login**: Checks the server and the login. The folder and write access are not checked. The list shows the result of the last test; changing the server, the user or the password clears it. A refused password is sent only once, so that a test does not lock the account.

### 2. Configuring Projects
Choose **Project → Add project** (`Ctrl+N`):
- **Type**: Select **Angular** or **.NET**.
- **Project folder**: Absolute path to your local project repository.
- **Build Command**: The build script executed before artifact collection (e.g. `npm run build` or `dotnet publish -c Release`). Leave blank if you build manually.
- **Output folder**: Path relative to the project root containing the compiled distribution files (e.g. `dist/my-app`). For .NET, use `auto` with `dotnet publish -c Release`: QuickFTP detects the declared target framework and can select a single web application one folder below a solution root. Conventional framework paths are adjusted for that command. Custom commands, inherited/conditional target frameworks, and ambiguous or multi-target projects need explicit configuration. Detection is logged and does not rewrite saved profiles.
- **Publish for** (.NET): The system of the server. A portable build runs on any system, but its `runtimes` folder contains the native files of all of them, which can take hundreds of MB. Choosing one system, for example Windows 64-bit, adds `-r win-x64 --self-contained false` to the build command and leaves out the others. .NET must still be installed on the server. On IIS, choose 32-bit if the application pool allows 32-bit applications. The build log shows the size of what is published. After switching, the old `runtimes` folder stays on the server until you deploy once with **Delete server files that are not in this build**.
- **Only publish / Never publish**: Optional paths or patterns, one per line, for example `**/*.map` or `appsettings.Development.json`.
- **Never delete these files on the server**: Files that stay even if a deployment deletes everything that is not in the build. Common ones are listed from the start: scripts, license and `.config` files, `appsettings*.json`, `.env*`, `.htaccess` and `.well-known` in the server folder itself. Add your own paths, folders or patterns; upper and lower case do not matter, and `**/*.sh` covers all folders. If the build contains such a file, it is still updated; use **Never publish** to leave the server's version alone.

Names are unique. Saving a project under a name that another project uses is refused. A project or connection with deployment history cannot be deleted, because rollback needs that history.

Patterns are relative to the build output and remote deployment root. A
literal folder such as `media` or `assets/` under **Never publish** excludes its contents too. Excluded
paths are kept on the server during deployment.

Choose the type of deployment in the review:

- **Subsequent (usual)** backs up the server files except those under
  **Never publish these files**, for example large `assets` or `media` folders. A
  deployment never changes those files, so it can still be rolled back.
- **Full** also backs up the files the project never publishes. They are still not
  published. Use it when you want a complete copy of the server folder.
- **No backup** creates no local snapshot, keeps other server files, and disables
  rollback. Replacing an existing file requires the FTP server to support
  renaming over that file.

The review shows how many files, and how much, each choice backs up or leaves out.

Select a run in **History** to see its summary, files and log. A run is recorded when you start it; a build that fails is recorded too, with its output. The summary shows the commit, the approved number of files and any exception for production. Historical text logs are paginated and can be deleted per run or all at once (**Tools → Delete all deployment logs**); deleting text logs does not remove deployment records, rollback journals, or backups.

Browse, upload, download and delete files on a server in the **Server files** tab (`Ctrl+B`). Deleting there makes no backup. Uploads and downloads appear under **Transfers** at the bottom: what is moving now is on top, then questions about files that already exist, then the queue in the order in which it is worked off. **Clear finished** removes finished entries from that list and keeps queued, running and waiting ones.

For a first .NET deployment, leave include patterns empty to publish the complete output directory, including dependencies, `.deps.json`, `.runtimeconfig.json`, native runtime assets, and generated `web.config`. Include/exclude rules are optional restrictions, not a required list of DLLs.

Directory uploads validate all files first and save the queue once. **Tools → Options → Transfers at the same time** (1 to 5) sets how many files move at once; each uses its own connection. If the server allows fewer connections, QuickFTP uses fewer and says so in the application log. It counts for deployments and rollbacks too. A higher number helps with many small files, especially on a distant server: there a small file costs waiting time for the answers of the server, not bandwidth. Manual upload verification uses FTP SIZE when supported, with listing fallback; deployments check SHA-256.

A deployment with a backup does not send files that are already the same on the server. The backup reads every server file anyway, so this comparison is by content. The review cannot know it yet and lists these files as replaced; the log says how many were the same.

### 3. Running a Deployment
1. Choose the project, check the connection next to it, then choose **Review deployment…** (`Ctrl+Shift+D`).
2. Choose **Prepare**. QuickFTP builds the project, reads the server and lists every file as new, replaced, deleted or kept. The server is not changed. A cancelled preparation leaves no run; a failed one is kept in the history with its output.
3. Check the list and choose the backup. Tick **Delete server files that are not in this build** only if the files marked as deleted may go.
4. *(Optional)* For ASP.NET Core on IIS, tick **Take the site offline while files are replaced**.
5. For production, type the name of the connection. Then choose **Start deployment**. Follow the steps and the file count in the detail pane, or the output with `Ctrl+J`. The bar at the top shows the running target and **Cancel deployment**.
6. Failed, cancelled and interrupted deployments offer **Roll back…** when a verified snapshot is available. If not, the run says why. Rollback is refused when:
   - the run changed nothing on the server, for example because the build failed;
   - the connection now points to another host, port, folder or user than the run used;
   - a later run changed the same server folder and was not rolled back itself.

**When a deployment stops because something changed:** right before the start, the build and the server are compared with your list again. Nothing is written if

- a file on the server was added or removed, or a file that would be replaced or deleted has another size or time. You get the new list and decide again;
- a build file changed, or the project or the connection was edited. Prepare again then.

Files that a rule of the project protects are ignored in this comparison. If visitors upload files all the time, add that folder to **Never delete these files on the server**. After the backup, the files that will be replaced or deleted are compared once more.

**Production rules:** an exception belongs to one connection and one server. If the connection moves to another host or port, you have to decide again. The reason is saved with every run that uses it, and **Remove exception** ends it.

**Azure App Service:** if the server refuses the login or a file, the message names the usual causes: FTP publishing is switched off, or the site runs from a read-only package.

Transient staging upload failures (including FTP 426) are checked against the remote SHA-256 before recovery. A complete staging file is accepted; a confirmed missing or mismatched staging file permits up to three upload attempts. If remote verification cannot establish the outcome, deployment stops and reports both errors. Live targets are promoted only after staging verification.

### 4. Viewing History & Rollback
**History** shows the runs of the selected project. Choose above the list to see only this server or all projects instead, and press `Ctrl+F` to search.
- **Summary** shows the server, the steps, the backup folder and why a run stopped.
- **Files** lists every file that was backed up, uploaded or deleted, with its checksum.
- Failed, cancelled and interrupted runs can be rolled back from the summary.

The history is stored on this PC only.

---

## Command Reference

### Backend & Unit Tests
```powershell
# Run all Go tests
go test ./...

# Run tests for specific packages
go test ./internal/storage/...
go test ./internal/transfer/...
go test ./internal/projecthandler/...

# Run Go static analysis
go vet ./...

# Run the live FTP protocol probe (requires environment variables set)
go run ./cmd/ftp-spike
```

### Frontend Standalone
```powershell
cd frontend

# Run frontend in browser dev server (uses mock data)
npm run dev

# Check types and Svelte components
npm run check

# Run the unit tests
npm test

# Compile production frontend assets
npm run build
```

### Desktop Shell (Wails)
```powershell
# Check toolchain prerequisites
wails doctor

# Run desktop app with live reload
wails dev

# Build standalone Windows .exe
wails build

# Build with debug devtools enabled
wails build -debug
```

---

## Architecture Overview

```
quickftp/
├── app.go                      # Wails Go application bridge & DTO models
├── menu.go                     # Native menu; its commands are handled in commands.ts
├── main.go                     # Desktop window bootstrap & embedded assets
├── wails.json                  # Wails configuration
├── cmd/
│   ├── ftp-spike/              # Protocol verification probe
│   └── spike/                  # Storage & credential smoke test
├── internal/
│   ├── creds/                  # Windows Credential Manager integration
│   ├── deploy/                 # Deployment service coordinator
│   ├── projecthandler/         # Angular and .NET build runners & artifact discovery
│   ├── storage/                # SQLite engine, CRUD, and deployment journaling
│   └── transfer/               # Safe FTP/FTPS engine, staging, checksums, and rollback
└── frontend/                   # Svelte + TypeScript desktop interface
    ├── src/
    │   ├── App.svelte          # Window, dialogs and messages
    │   ├── lib/
    │   │   ├── components/     # Panes, tabs and dialogs; Workspace.svelte arranges them
    │   │   ├── workspace.ts    # Selection, layout and loading
    │   │   ├── projectLinks.ts # Which connection a project opens with
    │   │   ├── actions.ts      # What the user can do
    │   │   ├── commands.ts     # Menu commands and keyboard shortcuts
    │   │   ├── events.ts       # Backend events
    │   │   ├── stores.ts       # Data from the backend
    │   │   ├── types.ts        # Frontend DTO contracts
    │   │   └── wailsjs.ts      # Wails bridge
    │   └── styles/             # Desktop theme CSS
    └── wailsjs/                # Auto-generated Wails Go bindings
```

---

## License

MIT. The bundled fonts IBM Plex Sans and IBM Plex Mono are licensed under the SIL Open Font License 1.1.


### Export and import data

Choose **File → Export all data** to save a versioned
QuickFTP JSON backup containing all saved connections, projects (including build
commands, artifact rules and linked connections), and configuration.

Choose **File → Import all data**, confirm, and select a backup to restore it. Profiles are
merged by name: existing connections and projects keep their IDs, history and
credentials; matching names are skipped. A new project is linked to its connections
only if server, port, user and folder are the same as in the backup. Saved configuration is replaced and
applied immediately. Invalid or unsupported backups are rejected before changes;
profile inserts are transactional. Import is blocked during an active deployment.
Files larger than 10 MiB are rejected.

Passwords and credential-store keys are never exported or imported. Re-enter
passwords for new connections, especially on another machine. Deployment history,
remote/local files and deployment backup contents are excluded. Review imported
local paths, collision policies and build commands before deploying; importing
does not execute commands or contact FTP servers. The JSON includes server names,
usernames and paths, so keep it private.

To move just one profile, use **Import** and **Export** in the **Project** or
**Connection** menu. These JSON files contain
only the selected profile. Import keeps an existing profile with the same name.
Enter the password for a newly imported connection and review paths and build
commands on a newly imported project.
