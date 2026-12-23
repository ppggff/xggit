package app

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/sourceread"
)

func textPosition(cursor string) (int, int, error) {
	if cursor == "" {
		return 0, 0, nil
	}
	_, tail, ok := strings.Cut(cursor, ":")
	raw, frag, split := strings.Cut(tail, ":")
	n, e := strconv.Atoi(raw)
	offset := 0
	if split {
		var err error
		offset, err = strconv.Atoi(frag)
		if err != nil || offset <= 0 {
			return 0, 0, fmt.Errorf("cursor_expired")
		}
	}
	if !ok || e != nil || n < 0 || n > 1000000000 || n == 0 && offset == 0 {
		return 0, 0, fmt.Errorf("cursor_expired")
	}
	return n, offset, nil
}

// A fragment does not advance the completed line count until its last byte.
func (p *objectGitPlan) publishTextPage(data objectData, target address.Address, src sourceread.Result, key string, start int) error {
	prefix := cmdkernel.Key([]any{p.repo.Source, target.String(), key}) + ":"
	if p.request.Cursor != "" && !strings.HasPrefix(p.request.Cursor, prefix) {
		return fmt.Errorf("cursor_expired")
	}
	next := src.NextPage
	data["total"], data["returned"], data["complete"] = src.TotalLines, next.Line-start, next.Line == src.TotalLines
	if next.Line < src.TotalLines {
		cursor := prefix + strconv.Itoa(next.Line)
		if next.ByteOffset != 0 {
			cursor += ":" + strconv.Itoa(next.ByteOffset)
		}
		data["nextCursor"] = cursor
	}
	return nil
}

func filePageKey(src sourceread.Result) string {
	return cmdkernel.Key([]any{src.Object, src.ContentDigest, src.Head})
}

func (p *objectGitPlan) readFiles(ctx context.Context, repo *gitread.Repo, data objectData, rev string) (objectData, error) {
	r := p.request
	paths := r.Paths
	batch := len(paths) != 0
	if !batch {
		paths = []string{strings.TrimPrefix(p.target.Path, "blob/")}
	}
	var files []sourceread.Result
	if r.Bytes == nil {
		limit := r.Limit
		if limit == 0 {
			limit = automation.CLISourceLines
		}
		var err error
		files, err = sourceread.ReadFiles(ctx, repo, rev, paths, limit)
		if err != nil {
			return nil, err
		}
	}
	items := make([]objectData, 0, len(paths))
	complete := true
	for i, path := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		target := p.target
		target.Path = "blob/" + path
		row := objectData{"path": path, "kind": "blob", "address": target.String(), "status": "current"}
		if !batch {
			row = data
		}
		if b := r.Bytes; b != nil {
			slice, err := sourceread.ReadBytes(ctx, repo, rev, path, b.Offset, b.Length)
			if err != nil {
				code := sourceread.Failure(err).Status
				if !batch {
					return nil, fmt.Errorf("%s", code)
				}
				row["status"], row["complete"] = code, false
			} else {
				encoded := hex.EncodeToString(slice.Data)
				if b.Format == "base64" {
					encoded = base64.StdEncoding.EncodeToString(slice.Data)
				}
				end := b.Offset + int64(len(slice.Data))
				source := objectData{"path": path, "version": rev, "offset": b.Offset, "size": slice.Size, "encoding": b.Format, "data": encoded, "eof": end == slice.Size}
				if slice.OID != "" {
					source["object"] = slice.OID
				}
				if end < slice.Size {
					source["nextOffset"] = end
				}
				row["source"], row["returned"], row["complete"] = source, len(slice.Data), true
			}
		} else {
			src := files[i]
			row["status"] = src.Status
			if src.Status == "current" {
				row["source"] = src
				if err := p.publishTextPage(row, target, src, filePageKey(src), 0); err != nil {
					return nil, err
				}
			} else {
				row["complete"] = false
			}
		}
		if row["complete"] != true {
			complete = false
		}
		items = append(items, row)
	}
	if batch {
		data["items"], data["total"], data["returned"], data["complete"] = items, len(items), len(items), complete
		if !complete {
			data["status"] = "partial"
		}
		// Each member has a standalone address, the path set is a request parameter.
		delete(data, "address")
		delete(data, "actions")
	}
	return data, nil
}
