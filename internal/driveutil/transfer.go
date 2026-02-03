package driveutil

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"google.golang.org/api/drive/v3"
	"google.golang.org/api/googleapi"
)

type TransferOwnershipOptions struct {
	ToEmail               string
	DryRun                bool
	SendNotificationEmail bool

	Recursive         bool
	IncludeRootFolder bool

	MaxConcurrency int
	MaxItems       int

	IncludeSharedDrives bool
}

func TransferOwnershipFileIDs(ctx context.Context, svc *drive.Service, fileIDs []string, opts TransferOwnershipOptions) error {
	if len(fileIDs) == 0 {
		return nil
	}
	if opts.MaxConcurrency <= 0 {
		opts.MaxConcurrency = 1
	}

	sem := make(chan struct{}, opts.MaxConcurrency)
	var wg sync.WaitGroup

	errCh := make(chan error, len(fileIDs))
	for _, id := range fileIDs {
		fileID := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			if err := transferOne(ctx, svc, fileID, opts); err != nil {
				errCh <- err
			}
		}()
	}

	wg.Wait()
	close(errCh)

	var outErr error
	for err := range errCh {
		outErr = errors.Join(outErr, err)
	}
	return outErr
}

func TransferOwnershipFolder(ctx context.Context, svc *drive.Service, folderID string, opts TransferOwnershipOptions) error {
	if folderID == "" {
		return errors.New("empty folder id")
	}
	if opts.MaxConcurrency <= 0 {
		opts.MaxConcurrency = 1
	}

	var processed int64
	checkCap := func() error {
		if opts.MaxItems <= 0 {
			return nil
		}
		if atomic.LoadInt64(&processed) >= int64(opts.MaxItems) {
			return fmt.Errorf("max-items cap reached (%d)", opts.MaxItems)
		}
		return nil
	}

	// Collect all items first to make output stable and keep recursion simple.
	var items []string
	if opts.IncludeRootFolder {
		items = append(items, folderID)
	}

	if opts.Recursive {
		childIDs, err := listFolderRecursive(ctx, svc, folderID, opts)
		if err != nil {
			return err
		}
		items = append(items, childIDs...)
	}

	if err := checkCap(); err != nil {
		return err
	}

	sem := make(chan struct{}, opts.MaxConcurrency)
	var wg sync.WaitGroup
	errCh := make(chan error, len(items))

	for _, id := range items {
		fileID := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			if err := checkCap(); err != nil {
				errCh <- err
				return
			}
			atomic.AddInt64(&processed, 1)

			if err := transferOne(ctx, svc, fileID, opts); err != nil {
				errCh <- err
			}
		}()
	}

	wg.Wait()
	close(errCh)

	var outErr error
	for err := range errCh {
		outErr = errors.Join(outErr, err)
	}
	return outErr
}

func listFolderRecursive(ctx context.Context, svc *drive.Service, rootFolderID string, opts TransferOwnershipOptions) ([]string, error) {
	var out []string

	// BFS over folders; include both folders and files in out.
	queue := []string{rootFolderID}
	seenFolders := map[string]bool{rootFolderID: true}

	for len(queue) > 0 {
		folderID := queue[0]
		queue = queue[1:]

		pageToken := ""
		for {
			q := fmt.Sprintf("'%s' in parents and trashed = false", folderID)
			call := svc.Files.List().Q(q).
				Fields("nextPageToken, files(id, name, mimeType, owners(emailAddress))")

			if opts.IncludeSharedDrives {
				call = call.SupportsAllDrives(true).IncludeItemsFromAllDrives(true)
			}
			if pageToken != "" {
				call = call.PageToken(pageToken)
			}

			resp, err := call.Context(ctx).Do()
			if err != nil {
				return nil, err
			}

			for _, f := range resp.Files {
				out = append(out, f.Id)

				if f.MimeType == "application/vnd.google-apps.folder" {
					if !seenFolders[f.Id] {
						seenFolders[f.Id] = true
						queue = append(queue, f.Id)
					}
				}
			}

			if resp.NextPageToken == "" {
				break
			}
			pageToken = resp.NextPageToken
		}
	}

	return out, nil
}

func transferOne(ctx context.Context, svc *drive.Service, fileID string, opts TransferOwnershipOptions) error {
	// Fetch file metadata to print nice output + skip no-op.
	getCall := svc.Files.Get(fileID).Fields("id, name, mimeType, owners(emailAddress)")
	if opts.IncludeSharedDrives {
		getCall = getCall.SupportsAllDrives(true)
	}
	f, err := getCall.Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("get %s: %w", fileID, err)
	}

	if len(f.Owners) > 0 && f.Owners[0].EmailAddress == opts.ToEmail {
		fmt.Printf("skip (already owned): %s (%s)\n", f.Name, f.Id)
		return nil
	}

	fmt.Printf("transfer: %s (%s) -> %s\n", f.Name, f.Id, opts.ToEmail)
	if opts.DryRun {
		return nil
	}

	perm := &drive.Permission{
		Type:         "user",
		Role:         "owner",
		EmailAddress: opts.ToEmail,
	}

	create := svc.Permissions.Create(fileID, perm).
		TransferOwnership(true).
		SendNotificationEmail(opts.SendNotificationEmail)
	if opts.IncludeSharedDrives {
		create = create.SupportsAllDrives(true)
	}

	if _, err := create.Context(ctx).Do(); err != nil {
		var gerr *googleapi.Error
		if errors.As(err, &gerr) {
			// Common cases:
			// - 403: cannot transfer outside domain / not permitted / not owner
			// - 400: badRequest for unsupported item types or constraints
			return fmt.Errorf("transfer %s: http %d: %s", fileID, gerr.Code, gerr.Message)
		}
		return fmt.Errorf("transfer %s: %w", fileID, err)
	}

	return nil
}
