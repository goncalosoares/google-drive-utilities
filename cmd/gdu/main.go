package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/dkGonSoa/google-drive-utilities/internal/auth"
	"github.com/dkGonSoa/google-drive-utilities/internal/driveutil"
)

func main() {
	os.Exit(run(os.Args))
}

func run(args []string) int {
	if len(args) < 2 {
		printUsage()
		return 2
	}

	switch args[1] {
	case "help", "-h", "--help":
		printUsage()
		return 0
	case "transfer-ownership":
		return runTransferOwnership(args[2:])
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", args[1])
		printUsage()
		return 2
	}
}

func printUsage() {
	fmt.Println("gdu - Google Drive utilities")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  gdu transfer-ownership [flags]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  transfer-ownership   Transfer ownership of a file/folder (optionally recursive)")
	fmt.Println()
	fmt.Println("Run `gdu transfer-ownership --help` for flags.")
}

func runTransferOwnership(args []string) int {
	fs := flag.NewFlagSet("transfer-ownership", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	var (
		clientSecretPath = fs.String("client-secret", "client_secret.json", "Path to OAuth client secret JSON (Desktop app)")
		tokenPath        = fs.String("token", "token.json", "Path to OAuth token cache JSON (will be created)")

		toEmail = fs.String("to", "", "Target owner email address (required)")

		fileIDsCSV   = fs.String("file", "", "Comma-separated file IDs to transfer")
		folderID     = fs.String("folder", "", "Folder ID to transfer")
		recursive    = fs.Bool("recursive", false, "If set, recursively transfer contents of --folder")
		dryRun       = fs.Bool("dry-run", true, "If set, only prints what would change")
		notify       = fs.Bool("notify", false, "Send notification email to the new owner")
		includeRoot  = fs.Bool("include-root", true, "When using --folder, also transfer ownership of that folder")
		concurrency  = fs.Int("concurrency", 4, "Max concurrent transfers (best-effort)")
		maxItems     = fs.Int("max-items", 0, "Optional safety cap on number of items to process (0 = unlimited)")
		includeDrives = fs.Bool("include-shared-drives", true, "Include items from shared drives where supported")
	)

	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage:")
		fmt.Fprintln(os.Stderr, "  gdu transfer-ownership --to user@example.com [--file id1,id2 | --folder folderId --recursive] [flags]")
		fmt.Fprintln(os.Stderr)
		fmt.Fprintln(os.Stderr, "Flags:")
		fs.PrintDefaults()
		fmt.Fprintln(os.Stderr)
		fmt.Fprintln(os.Stderr, "Examples:")
		fmt.Fprintln(os.Stderr, "  gdu transfer-ownership --to new.owner@company.com --file 1AbC...,9XyZ... --dry-run=false")
		fmt.Fprintln(os.Stderr, "  gdu transfer-ownership --to new.owner@company.com --folder 1F0L... --recursive --dry-run")
	}

	if err := fs.Parse(args); err != nil {
		return 2
	}

	if strings.TrimSpace(*toEmail) == "" {
		fmt.Fprintln(os.Stderr, "--to is required")
		fs.Usage()
		return 2
	}

	fileIDs := parseCSV(*fileIDsCSV)
	if len(fileIDs) == 0 && strings.TrimSpace(*folderID) == "" {
		fmt.Fprintln(os.Stderr, "one of --file or --folder is required")
		fs.Usage()
		return 2
	}
	if len(fileIDs) > 0 && strings.TrimSpace(*folderID) != "" {
		fmt.Fprintln(os.Stderr, "use either --file or --folder, not both")
		fs.Usage()
		return 2
	}

	ctx := context.Background()
	svc, err := auth.NewDriveService(ctx, *clientSecretPath, *tokenPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "auth error: %v\n", err)
		return 1
	}

	opts := driveutil.TransferOwnershipOptions{
		ToEmail:                strings.TrimSpace(*toEmail),
		DryRun:                 *dryRun,
		SendNotificationEmail:  *notify,
		Recursive:              *recursive,
		IncludeRootFolder:      *includeRoot,
		MaxConcurrency:         *concurrency,
		MaxItems:               *maxItems,
		IncludeSharedDrives:    *includeDrives,
	}

	var transferErr error
	if len(fileIDs) > 0 {
		transferErr = driveutil.TransferOwnershipFileIDs(ctx, svc, fileIDs, opts)
	} else {
		transferErr = driveutil.TransferOwnershipFolder(ctx, svc, strings.TrimSpace(*folderID), opts)
	}
	if transferErr != nil {
		fmt.Fprintf(os.Stderr, "transfer error: %v\n", transferErr)
		return 1
	}

	return 0
}

func parseCSV(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		p := strings.TrimSpace(part)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
