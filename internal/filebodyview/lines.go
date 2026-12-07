package filebodyview

// CommentLines maps compact patch-buffer indices to one-based file lines.
// Full-patch buffers use the same mapping, including inserted/deleted lines.
func CommentLines(d Document, old bool) []int {
	p, ok := d.Patch()
	if !ok {
		return nil
	}
	out := []int{}
	for _, h := range p.Hunks {
		n := h.NewStart
		if old {
			n = h.OldStart
		}
		for _, s := range h.Lines {
			if len(s) == 0 || s[0] == '\\' {
				continue
			}
			if old && s[0] == '+' || !old && s[0] == '-' {
				continue
			}
			out = append(out, n)
			n++
		}
	}
	return out
}
