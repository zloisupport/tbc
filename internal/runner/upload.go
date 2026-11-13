package runner

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"tbc/internal/terabox"
	"tbc/internal/util"
)

// PlannedUpload is a file selected for upload together with its size on disk.
type PlannedUpload struct {
	terabox.UploadFile
	Size int64
}

// PlanUpload expands files and directories into the exact list of files that
// will be uploaded, preserving the relative structure of selected folders.
func PlanUpload(ctx context.Context, args []string, dest string) ([]PlannedUpload, error) {
	upFiles := []PlannedUpload{}

	for _, file := range args {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		info, err := os.Stat(file)
		if err != nil {
			reason := strings.SplitN(err.Error(), ":", 2)
			if len(reason) > 1 {
				fmt.Fprintf(os.Stderr, "%s: %s\n", file, reason[1])
			} else {
				fmt.Fprintln(os.Stderr, err)
			}
			continue
		}

		if info.IsDir() {
			root := filepath.Clean(file)
			parent := filepath.Dir(root)

			err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
				if err := ctx.Err(); err != nil {
					return err
				}
				if err != nil {
					return err
				}
				if d.IsDir() {
					return nil
				}
				size := int64(0)
				if info, err := d.Info(); err == nil {
					size = info.Size()
				}
				rel, err := filepath.Rel(parent, p)
				if err != nil {
					return err
				}
				rel = filepath.ToSlash(rel) // Reprise/sub/a.txt
				upFiles = append(upFiles, PlannedUpload{
					UploadFile: terabox.UploadFile{
						LocalPath: p, // полный локальный путь
						RemoteDir: path.Join(dest, path.Dir(rel)),
						FileName:  path.Base(rel),
					},
					Size: size,
				})
				return nil
			})
			if err != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				fmt.Fprintln(os.Stderr, err)
			}
			continue
		}

		upFiles = append(upFiles, PlannedUpload{
			UploadFile: terabox.UploadFile{
				LocalPath: file,
				RemoteDir: dest,
				FileName:  info.Name(),
			},
			Size: info.Size(),
		})
	}

	if len(upFiles) == 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("No files found to upload.")
	}
	return upFiles, nil
}

// UploadPlanned uploads an already expanded upload plan.
func UploadPlanned(
	ctx context.Context,
	client *terabox.Client,
	planned []PlannedUpload,
	opts *terabox.UploadOptions,
) error {
	if len(planned) == 0 {
		return fmt.Errorf("No files found to upload.")
	}

	upFiles := make([]terabox.UploadFile, len(planned))
	for i := range planned {
		upFiles[i] = planned[i].UploadFile
	}
	return client.UploadContext(ctx, upFiles, opts)
}

func Upload(
	ctx context.Context,
	client *terabox.Client,
	args []string,
	dest string,
	opts *terabox.UploadOptions,
) error {
	dest = util.GetAbsPath(client.GetCwd(), dest)
	planned, err := PlanUpload(ctx, args, dest)
	if err != nil {
		return err
	}
	return UploadPlanned(ctx, client, planned, opts)
}
