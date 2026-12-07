package gitread

import "context"

func mergeListFits(files []File) bool {
	size := 0
	for _, f := range files {
		size += 192 + len(f.Path) + len(f.OldPath) + len(f.Status)
		if size > 4<<20 {
			return false
		}
	}
	return true
}

// With explicit --find-renames and only ordinary records, Git can form a
// rename only when the comparison has both a deletion and an addition.
func mergeNeedsRenames(files []File) bool {
	added, deleted := false, false
	for _, f := range files {
		switch f.Status {
		case "A":
			added = true
		case "D":
			deleted = true
		case "M":
		default:
			return true
		}
	}
	return added && deleted
}

// firstMergeSources accepts an ordinary, lexically first addition or
// modification. An addition must be compared with every possible rename source.
func firstMergeSources(files []File) ([]string, bool) {
	first := files[0]
	if first.Status != "M" && first.Status != "A" {
		return nil, false
	}
	var sources []string
	size := len(first.Path)
	for _, f := range files {
		if f.Path < first.Path {
			return nil, false
		}
		switch f.Status {
		case "A", "M":
		case "D":
			if first.Status == "A" {
				size += len(f.Path) + 9
				if size > 64<<10 {
					return nil, false
				}
				sources = append(sources, f.Path)
			}
		default:
			return nil, false
		}
	}
	return sources, true
}

// Without a rename limit or competing destinations, an unpaired addition
// cannot become a rename in the global contest. Reject any incidental matches
// from directory pathspecs as well as renames, including exact ones.
func (r *Repo) unpairedFirst(ctx context.Context, c Comparison, first File, sources []string) bool {
	if len(sources) == 0 {
		return true
	}
	want := append([]string{first.Path}, sources...)
	got, err := r.changedPaths(ctx, c, []string{"-l0"}, want)
	if err != nil || len(got) != len(want) || !sameChange(got[0], first) {
		return false
	}
	for i, f := range got[1:] {
		if f.Status != "D" || f.OldPath != f.Path || f.Path != sources[i] {
			return false
		}
	}
	return true
}

// A read may finish in a later phase of the same history.select. Keep the
// originating Git binding and trace, while the selection owns cancellation.
// Workers publish immutable data only, and can finish without a consumer.
type mergeFileRead struct {
	cancel context.CancelFunc
	done   chan struct{}
	files  []File
	err    error
}

func startMergeFileRead(task, selection context.Context, read func(context.Context) ([]File, error)) *mergeFileRead {
	work, cancel := context.WithCancel(context.WithoutCancel(task))
	result := &mergeFileRead{done: make(chan struct{}), cancel: cancel}
	stop := context.AfterFunc(selection, cancel)
	go func() {
		defer close(result.done)
		defer cancel()
		defer stop()
		if err := selection.Err(); err != nil {
			result.err = err
			return
		}
		result.files, result.err = read(work)
	}()
	return result
}

func (r *mergeFileRead) stop() {
	r.cancel()
	<-r.done
}

func (r *mergeFileRead) wait(ctx context.Context) ([]File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-r.done:
		return r.files, r.err
	}
}
