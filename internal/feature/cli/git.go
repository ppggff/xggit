package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/refname"
	"xggit/internal/repocatalog"
	"xggit/internal/searchterm"
	"xggit/internal/sourceread"
)

type Repository struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Alias     string           `json:"alias"`
	Source    string           `json:"sourceId"`
	Location  string           `json:"location"`
	Kind      repocatalog.Kind `json:"type"`
	Opened    bool             `json:"opened"`
	Active    bool             `json:"active"`
	Worktrees []string         `json:"worktrees,omitempty"`
	Multiple  bool             `json:"-"`
}

// Traversal is a detached, immutable history range. No live page,
// session or repository list is held while the read runs in the background.
type Traversal interface {
	Refreshed(context.Context, *gitread.Repo) (gitread.Query, *historyread.Repository, error)
}

type GitPlan struct {
	Request      automation.ObjectRequest
	Target       address.Address
	Repo         Repository
	Binding      SourceBinding
	Runner       *gitread.Binding
	View         string
	Source, Root *sourceread.Reference
	History      Traversal
}

func GitAddress(repo Repository, path string) address.Address {
	a := address.Address{Repo: repo.Alias, Space: "git", Path: path}
	if repo.Multiple {
		a = a.With("source", repo.Source)
	}
	if len(repo.Worktrees) > 1 {
		a = a.With("worktree", repo.Location)
	}
	return a
}

func (p *GitPlan) Read(ctx context.Context) (Data, error) {
	ctx = gitread.WithBinding(ctx, p.Runner)
	repo, err := gitread.Open(ctx, p.Binding.Location)
	if err != nil {
		return nil, err
	}
	if repo.Identity() != p.Binding.Identity {
		return nil, fmt.Errorf("source_changed")
	}
	t, r := p.Target, p.Request
	kind, path, _ := strings.Cut(t.Path, "/")
	data := Data{"repository": p.Repo, "address": t.String(), "kind": kind, "actions": []string{"read", "resolve"}}
	resolve := func(rev string) (string, error) {
		if rev == "" {
			rev = "HEAD"
		}
		if strings.HasPrefix(rev, "-") || strings.ContainsAny(rev, ":{} \n\t") || strings.Contains(rev, "..") {
			return "", fmt.Errorf("invalid revision")
		}
		if rev != "HEAD" && !strings.HasPrefix(rev, "refs/") && !historyread.FixedRevision(rev) {
			refs, e := repo.Refs(ctx)
			if e != nil {
				return "", e
			}
			matches := 0
			for _, ref := range refs {
				if refname.Label(ref.Name) == rev {
					matches++
				}
			}
			if matches > 1 {
				return "", fmt.Errorf("ambiguous revision; use refs/heads/ or refs/tags/")
			}
		}
		return repo.Resolve(ctx, rev)
	}
	if t.Start > 0 && kind != "blob" && kind != "diff" && kind != "blame" {
		return nil, fmt.Errorf("line range requires a file")
	}
	if (r.Action == "open" || r.Action == "mark") && kind != "commit" && kind != "blob" && kind != "diff" && kind != "head" && kind != "blame" {
		return nil, fmt.Errorf("unsupported target for open")
	}
	if r.Action == "mark" && t.Start == 0 {
		return nil, fmt.Errorf("mark requires a line range")
	}
	page := func(total int, key string) (int, int, error) {
		return ObjectListPage(data, r, total, 30, cmdkernel.Key([]any{p.Repo.Source, p.Target.String(), key}))
	}
	switch kind {
	case "", "info":
		data["head"], data["branch"] = repo.Head, repo.Branch
		data["relations"] = Data{"history": t.Child("commits").String(), "head": t.Child("head").String(), "tree": t.Child("tree").String()}
	case "branches", "refs", "tags", "worktrees", "stashes":
		if kind == "worktrees" {
			trees, e := repo.Worktrees(ctx)
			data["items"] = trees
			return data, e
		}
		refs, e := repo.Refs(ctx)
		if kind == "stashes" {
			refs, e = repo.Stashes(ctx)
		}
		if e != nil {
			return nil, e
		}
		rows := []Data{}
		for _, ref := range refs {
			if kind == "tags" && ref.Kind != "tag" || kind == "branches" && ref.Kind == "tag" {
				continue
			}
			row := Data{"name": ref.Name, "oid": ref.OID, "kind": ref.Kind}
			if ref.Kind == "tag" {
				row["targetType"], row["objectOID"] = ref.TargetType, ref.ObjectOID
			}
			if ref.IsCommit() {
				row["address"] = t.Child("commit/" + ref.OID).String()
			} else {
				row["address"] = t.Child("tag/"+strings.TrimPrefix(ref.Name, "refs/tags/")).With("oid", ref.ObjectOID).String()
			}
			rows = append(rows, row)
		}
		i, j, e := page(len(rows), cmdkernel.Key(rows))
		if e != nil {
			return nil, e
		}
		data["items"] = rows[i:j]
	case "commits":
		q, _, e := p.History.Refreshed(ctx, repo)
		if e != nil {
			return nil, e
		}
		if t.Get("ref") != "" {
			oid, e := resolve(t.Get("ref"))
			if e != nil {
				return nil, e
			}
			q.Tips = []string{oid}
		}
		if v := t.Get("path"); v != "" {
			if !automation.CLISourcePath(v) {
				return nil, fmt.Errorf("invalid path")
			}
			q.Path = v
			q.Follow = t.Get("follow") == "true"
		}
		if v := t.Get("query"); v != "" {
			q.Text = v
			q.Kind, q.Regexp = "提交信息", false
		}
		if v := t.Get("expr"); v != "" {
			ts, err := searchterm.Parse(v, nil)
			if err != nil {
				return nil, err
			}
			q.Kind, q.Text, q.Regexp = gitread.ExpressionKind, gitread.EncodeTerms(ts), false
		}
		data["filter"] = FilterDescription(q)
		if len(q.Tips) == 0 {
			data["items"] = []string{}
			data["complete"] = true
			return data, nil
		}
		idx, e := repo.HistoryIndex(ctx, q)
		if e != nil {
			return nil, e
		}
		i, j, e := page(idx.Len(), cmdkernel.Key(q))
		if e != nil {
			return nil, e
		}
		items := []Data{}
		if j > i {
			rows, _, e := idx.Read(ctx, i, j-i)
			if e != nil {
				return nil, e
			}
			for _, co := range rows {
				items = append(items, Data{"oid": co.OID, "subject": co.Subject(), "parents": co.Parents, "author": co.Author, "address": t.Child("commit/" + co.OID).String()})
			}
		}
		data["items"], data["order"], data["filters"] = items, q.Order, q.Filters
	case "commit", "head", "branch", "tag":
		if kind == "branch" {
			path = "refs/heads/" + path
		}
		if kind == "tag" {
			if strings.ContainsAny(path, " ~^:?*[\\") || strings.Contains(path, "..") || strings.Contains(path, "@{") {
				return nil, fmt.Errorf("invalid tag")
			}
			name := "refs/tags/" + path
			info, err := repo.TagInfo(ctx, name)
			if err != nil {
				return nil, err
			}
			if expected := t.Get("oid"); expected != "" && info.OID != expected {
				return nil, fmt.Errorf("source_changed")
			}
			if info.TargetType != "commit" {
				p.Target = t.With("oid", info.OID)
				data["address"], data["name"] = p.Target.String(), name
				data["oid"], data["objectOID"], data["targetType"] = info.Target, info.OID, info.TargetType
				data["annotated"] = info.Annotated
				for key, text := range map[string]string{"tagger": info.Tagger, "message": info.Message} {
					if len(text) > automation.CLISourceBytes {
						text = strings.ToValidUTF8(text[:automation.CLISourceBytes], "")
						data["truncated"] = true
					}
					data[key] = text
				}
				return data, nil
			}
			path = info.Target
		}
		oid, e := resolve(path)
		if e != nil {
			return nil, e
		}
		co, e := repo.Commit(ctx, oid)
		if e != nil {
			return nil, e
		}
		p.Target = t.Child("commit/" + oid)
		data["address"], data["oid"], data["message"], data["parents"], data["author"] = p.Target.String(), oid, co.Message, co.Parents, co.Author
		data["actions"] = []string{"read", "resolve", "open"}
		data["relations"] = Data{"files": t.Child("diff").With("commit", oid).String(), "tree": t.Child("tree").With("rev", oid).String()}
	case "tree", "blame":
		oid, e := resolve(t.Get("rev"))
		if e != nil {
			return nil, e
		}
		p.Target = t.With("rev", oid)
		data["address"] = p.Target.String()
		data["oid"] = oid
		if kind == "tree" {
			files, e := repo.Tree(ctx, oid)
			if e != nil {
				return nil, e
			}
			items := []Data{}
			for _, f := range files {
				if path != "" && !strings.HasPrefix(f.Path, path+"/") {
					continue
				}
				items = append(items, Data{"path": f.Path, "size": f.Size, "address": t.Child("blob/"+f.Path).With("rev", oid).String()})
			}
			i, j, e := page(len(items), oid)
			if e != nil {
				return nil, e
			}
			data["items"] = items[i:j]
		} else {
			if !automation.CLISourcePath(path) {
				return nil, fmt.Errorf("invalid file")
			}
			if r.Action == "open" {
				if t.Start > 0 {
					return nil, fmt.Errorf("blame open does not support a line range")
				}
				return data, nil
			}
			rows, e := repo.Blame(ctx, oid, path)
			if e != nil {
				return nil, e
			}
			if t.Start > 0 {
				if t.End > len(rows) {
					return nil, fmt.Errorf("lines_unavailable")
				}
				rows = rows[t.Start-1 : t.End]
			}
			i, j, e := page(len(rows), oid)
			if e != nil {
				return nil, e
			}
			data["items"] = rows[i:j]
		}
	case "blob", "blobs", "diff", "workspace":
		g := automation.GitRequest{Repository: p.Repo.ID, Path: path, Side: t.Get("side"), Start: t.Start, End: t.End}
		if kind == "workspace" {
			g.Scope = path
			g.Path = ""
			if g.Scope == "" {
				g.Scope = "all"
			}
		} else if path != "" && !automation.CLISourcePath(path) {
			return nil, fmt.Errorf("invalid file")
		}
		if kind == "blob" || kind == "blobs" {
			if kind == "blob" && path == "" {
				return nil, fmt.Errorf("file path required")
			}
			if t.Get("version") != "" {
				g.Version = t.Get("version")
				if g.Version != "index" && g.Version != "worktree" {
					return nil, fmt.Errorf("invalid version")
				}
			} else {
				oid, e := resolve(t.Get("rev"))
				if e != nil {
					return nil, e
				}
				g.Old, g.New = oid, oid
				p.Target = t.With("rev", oid)
				data["oid"] = oid
			}
			if kind == "blobs" || r.Bytes != nil {
				rev := g.New
				if g.Version != "" {
					rev = strings.ToUpper(g.Version)
				}
				data["address"] = p.Target.String()
				return p.readFiles(ctx, repo, data, rev)
			}
		}
		if kind == "diff" {
			scope, e := automation.DiffScope(t.Get("old"), t.Get("new"))
			if e != nil {
				return nil, e
			}
			if scope != "" {
				if repo.Bare {
					return nil, fmt.Errorf("capability_unavailable")
				}
				g.Scope = scope
				data["scope"], data["head"], data["includesUntracked"] = scope, repo.Head, false
				data["relations"] = Data{"untracked": GitAddress(p.Repo, "workspace/untracked").String()}
			} else if commit := t.Get("commit"); commit != "" {
				g.Commit, err = resolve(commit)
				if err != nil {
					return nil, err
				}
				co, e := repo.Commit(ctx, g.Commit)
				if e != nil {
					return nil, e
				}
				if len(co.Parents) > 0 {
					g.Parent = 1
				}
				if t.Get("parent") != "" {
					g.Parent, e = strconv.Atoi(t.Get("parent"))
					if e != nil || g.Parent < 1 || g.Parent > len(co.Parents) {
						return nil, fmt.Errorf("invalid parent")
					}
				}
				p.Target = t.With("commit", g.Commit)
			} else if t.Get("old") != "" && t.Get("new") != "" {
				g.Old, err = resolve(t.Get("old"))
				if err != nil {
					return nil, err
				}
				g.New, err = resolve(t.Get("new"))
				if err != nil {
					return nil, err
				}
				p.Target = t.With("old", g.Old).With("new", g.New)
			} else {
				return nil, fmt.Errorf("diff needs commit or old and new")
			}
		}
		data["address"] = p.Target.String()
		if g.Path == "" && kind == "diff" && r.Action != "open" {
			c := gitread.Comparison{Old: g.Old, New: g.New, Scope: g.Scope}
			if g.Commit != "" {
				co, e := repo.Commit(ctx, g.Commit)
				if e != nil {
					return nil, e
				}
				c.New = g.Commit
				c.Old = repo.EmptyTree
				if g.Parent > 0 {
					c.Old = co.Parents[g.Parent-1]
				}
			}
			files, e := repo.Changes(ctx, c)
			if e != nil {
				return nil, e
			}
			key := c.Old + c.New
			if g.Scope != "" {
				c.Old, c.New = t.Get("old"), t.Get("new")
				key = cmdkernel.Key([]any{repo.Head, files})
			}
			i, j, e := page(len(files), key)
			if e != nil {
				return nil, e
			}
			items := []Data{}
			for _, f := range files[i:j] {
				loc := p.Target
				loc.Path = "diff/" + f.Path
				items = append(items, Data{"path": f.Path, "oldPath": f.OldPath, "stats": f.Stats, "status": f.Status, "ref": loc.String(), "address": loc.String()})
			}
			data["items"], data["old"], data["new"] = items, c.Old, c.New
			return data, nil
		}
		if kind == "diff" && g.Start == 0 && g.Side == "" && r.Action == "read" {
			g.Patch = true
		}
		if kind == "workspace" {
			g.Cursor = r.Cursor
		}
		input := sourceread.Target{GitRequest: g, PagePatch: g.Patch}
		if kind == "diff" && g.Scope != "" {
			input.WorktreeHead = &repo.Head
		}
		linesPage := !g.Patch && g.Path != "" && g.Start == 0 && r.Action == "read"
		if linesPage || g.Patch {
			input.LineLimit = r.Limit
			if input.LineLimit == 0 {
				input.LineLimit = automation.CLISourceLines
			}
			input.LineOffset, input.LineByteOffset, err = textPosition(r.Cursor)
			if err != nil {
				return nil, err
			}
		} else if kind != "workspace" && r.Cursor != "" {
			return nil, fmt.Errorf("cursor_expired")
		}
		src := sourceread.Read(ctx, p.Runner, p.Binding.Location, p.Binding.Identity, input, r.Around)
		if src.Status != "current" {
			return nil, fmt.Errorf("%s", src.Status)
		}
		if kind == "workspace" {
			data["total"], data["returned"], data["complete"] = src.TotalFiles, len(src.Files), src.NextCursor == ""
			if src.NextCursor != "" {
				data["nextCursor"] = src.NextCursor
			}
		}
		if linesPage {
			if err := p.publishTextPage(data, p.Target, src, filePageKey(src), input.LineOffset); err != nil {
				return nil, err
			}
		}
		binaryPatch := false
		if g.Patch {
			raw := string(src.PatchData)
			// Git emits a binary notice outside hunks. Its text is readable,
			// but the corresponding file cannot be opened as a text reader.
			binaryPatch = strings.Contains(raw, "\nBinary files ") || strings.Contains(raw, "\nGIT binary patch\n")
			src.PatchData = nil
			lines := strings.SplitAfter(raw, "\n")
			if lines[len(lines)-1] == "" {
				lines = lines[:len(lines)-1]
			}
			page := sourceread.TextPage{Line: input.LineOffset, ByteOffset: input.LineByteOffset, Limit: input.LineLimit, Bytes: automation.CLISourceBytes}
			part, next, e := page.Project(lines, true)
			if e != nil {
				return nil, e
			}
			src.NextPage, src.TotalLines = next, len(lines)
			src.Patch = strings.Join(part, "")
			src.Truncated = next.Line < len(lines)
			src.LineByteOffset, src.PartialLine = page.ByteOffset, next.ByteOffset > 0
			digest := cmdkernel.Key([]any{src.Head, collaboration.Hash(raw)})
			if err := p.publishTextPage(data, p.Target, src, digest, input.LineOffset); err != nil {
				return nil, err
			}
		}
		p.Source, p.Root = src.FileRef, src.RootRef
		if g.Path == "" && kind == "diff" {
			p.Source = src.RootRef
		}
		if p.Source != nil && !binaryPatch {
			data["actions"] = []string{"read", "open", "resolve"}
		}
		data["source"] = src
	default:
		return nil, fmt.Errorf("unsupported Git resource %q", kind)
	}
	return data, nil
}
