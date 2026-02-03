# google-drive-utilities

Simple Go workspace starter.

This repo now includes a small CLI called `gdu` (Google Drive Utilities).

## Quick start

Run directly:

```bash
go run ./cmd/hello
```

Build a binary:

```bash
go build -o hello ./cmd/hello
./hello
```

## Project layout

- `go.mod`: declares the module name and Go language version.
- `cmd/hello/main.go`: a tiny executable program (entrypoint is `main()`).
- `cmd/gdu/main.go`: `gdu` CLI entrypoint.
- `internal/auth`: OAuth (installed-app) authentication and token caching.
- `internal/driveutil`: Google Drive operations (ownership transfer).

## What the code does

`cmd/hello/main.go` is a standard Go executable:

- `package main` marks this as a runnable program.
- `func main()` is the entrypoint when the binary runs.
- `fmt.Println("Hello, world!")` prints a line to stdout.

## `gdu`: transfer ownership

### What it does

Transfers ownership of Google Drive files/folders to another user by calling the Google Drive API.

### Setup (one-time)

1) In Google Cloud Console:

- Create a project
- Enable **Google Drive API**
- Configure the **OAuth consent screen**
- Create OAuth **Client ID** of type **Desktop app**
- Download the JSON and save it as `client_secret.json` in the repo root (or pass `--client-secret`)

2) First run will prompt you to open a URL and paste the auth code. It will then cache a token in `token.json` (or `--token`).

### Usage

Dry-run a transfer for specific file IDs:

```bash
go run ./cmd/gdu transfer-ownership --to new.owner@company.com --file FILE_ID_1,FILE_ID_2
```

Actually transfer (no dry-run):

```bash
go run ./cmd/gdu transfer-ownership --to new.owner@company.com --file FILE_ID_1 --dry-run=false
```

Recursively transfer everything in a folder:

```bash
go run ./cmd/gdu transfer-ownership --to new.owner@company.com --folder FOLDER_ID --recursive --dry-run=false
```

### Important limitations

- Ownership transfer is restricted by Google (often requires Google Workspace; cross-domain transfers are commonly blocked).
- Items in Shared Drives don’t behave like “owned” My Drive items; this tool sets `supportsAllDrives` but API rules still apply.
- You must authenticate as an account that is allowed to transfer ownership (typically the current owner).

## Notes

The module path in `go.mod` is set to `github.com/dkGonSoa/google-drive-utilities`. If you plan to publish under a different path, update that line.