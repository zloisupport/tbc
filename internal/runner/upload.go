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

func Upload(
	ctx context.Context,
	client *terabox.Client,
	args []string,
	dest string,
	opts *terabox.UploadOptions,
) error {
	upFiles := []terabox.UploadFile{}
	dest = util.GetAbsPath(client.GetCwd(), dest)

	for _, file := range args {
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
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if err != nil {
					return err
				}
				if d.IsDir() {
					return nil
				}
				rel, err := filepath.Rel(parent, p)
				if err != nil {
					return err
				}
				rel = filepath.ToSlash(rel) // Reprise/sub/a.txt
				upFiles = append(upFiles, terabox.UploadFile{
					LocalPath: p, // полный локальный путь
					RemoteDir: path.Join(dest, path.Dir(rel)),
					FileName:  path.Base(rel),
				})
				return nil
			})
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
			continue
		} else {
			upFiles = append(upFiles, terabox.UploadFile{
				LocalPath: file,
				RemoteDir: dest,
				FileName:  info.Name(),
			})
		}
	}

	if len(upFiles) == 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		return fmt.Errorf("No files found to upload.")
	}
	return client.UploadContext(ctx, upFiles, opts)
}
