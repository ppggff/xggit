package main

import (
	"encoding/json"
	"strings"
	"xggit/internal/automation"
)

// Assemble only complete reads. The server still enforces its per-page
// limits and validates the cursor against the current source on each call.
func readAllPages(fetch func(string) (json.RawMessage, error)) (json.RawMessage, error) {
	const maxPages = 256
	const maxBytes = 8 << 20
	invalid := &automation.Error{Code: "invalid_response", Message: "inconsistent file or diff pages"}
	tooLarge := &automation.Error{Code: "page_limit", Message: "--all exceeds 256 pages or 8 MiB; use --cursor instead"}
	var result, source map[string]json.RawMessage
	var rows []json.RawMessage
	var patch, fragment strings.Builder
	patchOffset := 0
	var address, kind, cursor string
	var total, count, size int
	seen := map[string]bool{}
	for page := 1; page <= maxPages; page++ {
		raw, err := fetch(cursor)
		if err != nil {
			return nil, err
		}
		size += len(raw)
		if size > maxBytes {
			return nil, tooLarge
		}
		var p struct {
			Address, NextCursor, Kind string
			Total, Returned           *int
			Complete                  *bool
			Items                     []json.RawMessage
			Source                    *struct {
				Files          []json.RawMessage
				Lines          []json.RawMessage
				Patch          *string
				PartialLine    bool
				LineByteOffset int
			}
		}
		if json.Unmarshal(raw, &p) != nil || p.Address == "" || p.Total == nil || p.Returned == nil || p.Complete == nil {
			return nil, invalid
		}
		part, values := "items", p.Items
		if p.Source != nil {
			part, values = "lines", p.Source.Lines
			if p.Kind == "workspace" {
				part, values = "files", p.Source.Files
			} else if p.Source.Patch != nil {
				part = "patch"
			}
		} else if p.Items == nil {
			return nil, invalid
		}
		if page == 1 {
			address, kind, total = p.Address, part, *p.Total
			if json.Unmarshal(raw, &result) != nil {
				return nil, invalid
			}
			if p.Source != nil && json.Unmarshal(result["source"], &source) != nil {
				return nil, invalid
			}
		}
		if address != p.Address || kind != part || total != *p.Total || *p.Returned < 0 {
			return nil, invalid
		}
		n := len(values)
		switch kind {
		case "lines":
			if p.Source.LineByteOffset != fragment.Len() || (p.Source.PartialLine || fragment.Len() > 0) && len(values) != 1 {
				return nil, invalid
			}
			for i, v := range values {
				var line struct {
					Number int    `json:"number"`
					Text   string `json:"text"`
				}
				if json.Unmarshal(v, &line) != nil || line.Number != count+i+1 {
					return nil, invalid
				}
				if p.Source.PartialLine || fragment.Len() > 0 {
					if line.Text == "" {
						return nil, invalid
					}
					fragment.WriteString(line.Text)
					if p.Source.PartialLine {
						values = nil
						n = 0
					} else {
						line.Text = fragment.String()
						values[i], _ = json.Marshal(line)
						fragment.Reset()
					}
				}
			}
		case "patch":
			s := *p.Source.Patch
			if p.Source.LineByteOffset != patchOffset {
				return nil, invalid
			}
			n = strings.Count(s, "\n")
			if p.Source.PartialLine {
				if n != 0 || s == "" {
					return nil, invalid
				}
				patchOffset += len(s)
			} else {
				patchOffset = 0
				if s != "" && !strings.HasSuffix(s, "\n") {
					if !*p.Complete {
						return nil, invalid
					}
					n++
				}
			}
			patch.WriteString(s)
		}
		partial := p.Source != nil && p.Source.PartialLine
		if partial && (*p.Complete || kind != "lines" && kind != "patch") {
			return nil, invalid
		}
		count += n
		if n != *p.Returned || count > total || *p.Complete != (count == total) || *p.Complete != (p.NextCursor == "") {
			return nil, invalid
		}
		rows = append(rows, values...)
		if *p.Complete {
			if rows == nil {
				rows = []json.RawMessage{}
			}
			switch kind {
			case "items":
				result["items"], _ = json.Marshal(rows)
			case "patch":
				source["patch"], _ = json.Marshal(patch.String())
			case "lines", "files":
				source[kind], _ = json.Marshal(rows)
			}
			if source != nil {
				delete(source, "partialLine")
				delete(source, "lineByteOffset")
				delete(source, "truncated")
				delete(source, "nextCursor")
				result["source"], _ = json.Marshal(source)
			}
			delete(result, "nextCursor")
			result["complete"] = json.RawMessage("true")
			result["returned"] = result["total"]
			result["pages"], _ = json.Marshal(page)
			return json.Marshal(result)
		}
		if n == 0 && !partial || seen[p.NextCursor] {
			return nil, invalid
		}
		cursor = p.NextCursor
		seen[cursor] = true
	}
	return nil, tooLarge
}
