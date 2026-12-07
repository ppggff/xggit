package diagnostic

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

func MergeEntries(archive, current []Entry, run string) []Entry {
	entries := make(map[string]Entry, len(archive)+len(current))
	currentIDs := map[uint64]bool{}
	for _, e := range current {
		currentIDs[e.ID] = true
	}
	for _, e := range archive {
		if e.Run != run && e.Result == "running" {
			e.Result = "interrupted"
		} else if e.Run == run && e.Result == "running" && !currentIDs[e.ID] {
			e.Result = "unobserved"
		}
		entries[fmt.Sprintf("%s/%d", e.Run, e.ID)] = e
	}
	for _, e := range current {
		entries[fmt.Sprintf("%s/%d", e.Run, e.ID)] = e
	}
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Started.Equal(out[j].Started) {
			return out[i].ID < out[j].ID
		}
		return out[i].Started.Before(out[j].Started)
	})
	return out
}
func Lines(entries []Entry, now time.Time) string {
	var out strings.Builder
	for i := len(entries) - 1; i >= 0; i-- {
		_ = WriteLine(&out, entries[i], now)
	}
	return out.String()
}
func WriteLine(out io.Writer, e Entry, now time.Time) error {
	duration := e.Duration
	if e.Result == "running" {
		duration = now.Sub(e.Started)
	}
	if _, err := fmt.Fprintf(out, "%s @%s %-10s #%d", e.Started.Local().Format("01-02 15:04:05.000"), e.Run[:min(6, len(e.Run))], e.Repository, e.ID); err != nil {
		return err
	}
	if e.Parent > 0 {
		if _, err := fmt.Fprintf(out, "←%d", e.Parent); err != nil {
			return err
		}
	}
	durationText := fmt.Sprintf("%.1f ms", float64(duration.Microseconds())/1000)
	if e.Result == "interrupted" {
		durationText = "unknown"
	}
	if _, err := fmt.Fprintf(out, "  %-5s %s %-20s %11s  %s", Level(e), e.Kind, e.Operation, durationText, e.Result); err != nil {
		return err
	}
	if e.Result == "exit" {
		if _, err := fmt.Fprintf(out, " (%d)", e.ExitCode); err != nil {
			return err
		}
	}
	_, err := io.WriteString(out, "\n")
	return err
}
func ExportText(entries []Entry, now time.Time) string {
	var out strings.Builder
	_ = WriteExport(context.Background(), &out, entries, now)
	return out.String()
}

// The writer and encoder are reused for the report instead of constructing a
// temporary string for every row and another complete report for its header.
func WriteExport(ctx context.Context, out io.Writer, entries []Entry, now time.Time) error {
	encoder := json.NewEncoder(out)
	for i := len(entries) - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return err
		}
		e := entries[i]
		if err := WriteLine(out, e, now); err != nil {
			return err
		}
		if e.Detail != nil {
			if _, err := io.WriteString(out, "Git detail JSON (byte streams are base64):\n"); err != nil {
				return err
			}
			if err := encoder.Encode(e.Detail); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}
