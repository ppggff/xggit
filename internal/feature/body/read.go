package body

import (
	"context"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/detailread"
	"xggit/internal/feature"
	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui/editor"
)

// Read is frozen before leaving the UI thread. A comment patch is captured
// from the same collaboration space as the page.
type Read struct {
	detailread.FileRequest
	Kind, ArtifactKind, Commit, SnapshotPatch string
}

type Result struct {
	Body     feature.BodySummary
	Content  *filecontent.Content
	Artifact []byte
	Model    *filereading.Model
	Failure  error
}

// LoadsFile keeps worker selection, result validation and installation
// on the same kind of source.
func (req Read) LoadsFile() bool { return req.Kind == "file" }
func (req Read) Operation() string {
	if req.Kind == "artifact" {
		return "generate-artifact"
	}
	return "load-file"
}
func (req Read) Load(ctx context.Context, repo *gitread.Repo, reader filecontent.Reader) Result {
	kind, artifactKind, commit, snapshotPatch := req.Kind, req.ArtifactKind, req.Commit, req.SnapshotPatch
	result := Result{Body: feature.BodySummary{Kind: kind, Revision: req.Comparison.New, Path: req.File.Path, Status: "ready"}}
	if req.LoadsFile() {
		result.Content, result.Failure = reader.Read(ctx, repo, req.FileRequest)
		if result.Content != nil {
			result.Body.SourceRevision, result.Body.SourcePath = result.Content.Revision, result.Content.Path
		}
	} else {
		if artifactKind == "comment-snapshot" {
			result.Artifact = []byte(snapshotPatch)
		} else if artifactKind == "mail-patch" {
			result.Artifact, result.Failure = repo.MailPatch(ctx, commit)
		} else {
			result.Artifact, result.Failure = repo.ComparisonExport(ctx, req.Comparison, artifactKind != "diff")
		}
		if result.Failure == nil {
			document := filebodyview.NewDocument(filebodyview.DocumentValues{Source: editor.NewBuffer(string(result.Artifact)).String(), SourcePath: "change.diff"}, editor.FilePatch{}, nil)
			result.Model, result.Failure = filereading.New(document, true)
			result.Body.Bytes = len(result.Artifact)
		}
	}
	if result.Failure != nil {
		result.Body.Status = "failed"
		result.Body.Bytes = 0
	}
	return result
}

// Matches verifies both the requested file and the actual side selected by Git.
func (req Read) Matches(repo *gitread.Repo, binding *gitread.Binding, result Result) bool {
	if result.Body.Kind != req.Kind || result.Body.Revision != req.Comparison.New || result.Body.Path != req.File.Path {
		return false
	}
	if result.Failure != nil {
		return result.Body.Status == "failed" && result.Body.Bytes == 0
	}
	if result.Body.Status != "ready" {
		return false
	}
	if req.LoadsFile() {
		v := result.Content
		if v == nil {
			return false
		}
		revision, path := detailread.FileSource(repo, req.Comparison, req.File, req.Scope, req.Side)
		return v.Revision == revision && v.Path == path && (v.Repo == repo && v.Binding == binding) && result.Body.SourceRevision == revision && result.Body.SourcePath == path
	}
	return req.Kind == "artifact" && result.Model != nil && result.Model.HasSource() && result.Model.Document().Values().SourcePath == "change.diff" && result.Body.Bytes == len(result.Artifact)
}

// Explicit consent extends the normal blob limit for this one read only.
const extendedLimit = 32 << 20

func (s State) LoadDisabled(path string) string {
	if !s.large || path == "" || s.size > extendedLimit {
		return "当前文件不支持继续加载"
	}
	return ""
}
func (p Page) canLoad() error {
	if p.Unavailable != "" {
		return fmt.Errorf("%s", p.Unavailable)
	}
	if p.Restoring || p.PrimaryBusy || p.Busy {
		return fmt.Errorf("请等待读取完成")
	}
	if why := p.State.LoadDisabled(p.Path); why != "" {
		return fmt.Errorf("%s", why)
	}
	return nil
}

type loading struct{ guard cmdkernel.Guard }

func prepareLoad(h Host, _ Address) (feature.Intent[Host], error) {
	p := h.BodyPage()
	if err := p.canLoad(); err != nil {
		return nil, err
	}
	if err := h.CaptureBody(); err != nil {
		return nil, err
	}
	if !p.Window {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	return &loading{}, nil
}
func (*loading) ReadsPage() {}
func (v *loading) Start(h Host) (feature.Start, error) {
	location, g := h.Place()
	v.guard = g
	return feature.ReadingStart("file.load", location, g), nil
}
func (v *loading) Apply(h Host, _ *cmdexec.Execution) error {
	_, g := h.Place()
	if !v.guard.Matches(g) {
		return fmt.Errorf("阅读目标已变化，请重新选择")
	}
	if err := h.BodyPage().canLoad(); err != nil {
		return err
	}
	h.Document().LoadMore(extendedLimit)
	return nil
}
