package gitread

import (
	"context"
	"errors"
	"strings"
)

type TagInfo struct {
	Name, OID, Target, TargetType, Tagger, Message string
	Annotated                                      bool
}

func (r *Repo) TagInfo(ctx context.Context, target string) (TagInfo, error) {
	ctx = r.Context(ctx)
	info := TagInfo{Name: target}
	if !strings.HasPrefix(target, "refs/tags/") && !validOID(target) {
		return info, errors.New("无效标签")
	}
	b, err := run(ctx, r.Path, 4096, "rev-parse", "--verify", "--end-of-options", target)
	if err != nil {
		return info, err
	}
	info.OID = strings.TrimSpace(string(b))
	oid := info.OID
	for depth := 0; depth < 16; depth++ {
		kind, err := run(ctx, r.Path, 4096, "cat-file", "-t", oid)
		if err != nil {
			return info, err
		}
		typ := strings.TrimSpace(string(kind))
		if typ != "tag" {
			info.Target = oid
			info.TargetType = typ
			return info, nil
		}
		raw, err := run(ctx, r.Path, 1<<20, "cat-file", "tag", oid)
		if err != nil {
			return info, err
		}
		header, message, _ := strings.Cut(string(raw), "\n\n")
		next := ""
		for _, line := range strings.Split(header, "\n") {
			if strings.HasPrefix(line, "object ") {
				next = strings.TrimPrefix(line, "object ")
			}
			if depth == 0 && strings.HasPrefix(line, "tagger ") {
				info.Tagger = strings.TrimPrefix(line, "tagger ")
			}
		}
		if depth == 0 {
			info.Annotated = true
			info.Message = message
		}
		if !validOID(next) {
			return info, errors.New("标签对象格式错误")
		}
		oid = next
	}
	return info, errors.New("标签嵌套过深")
}
func (r Ref) IsCommit() bool { return r.TargetType == "" || r.TargetType == "commit" }
