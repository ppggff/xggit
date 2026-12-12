// Package markdownview defines immutable, detached Markdown reading projections.
// Its accessors return values only; UI cannot reach the owner's containers.
package markdownview

import "slices"

type Owner struct {
	Repository, Page, Body, Path, Revision, Scene string
	Instance                                      uint64
}
type Heading struct {
	Title           string
	Level, Position int
}
type CodeBlock struct {
	Index               int
	Key, Mode, Language string
	Open                bool
}
type Reading struct {
	X, Y    float32
	Version uint64
}
type Labels struct {
	Clear, Details, HideDetails                             string
	Outline, Filter, FilterPlaceholder, Heading, NoHeadings string
	Graph, Source, Copy, Failed, Loading, Waiting, Image    string
	CodeCopy, CopyLabel, Copied                             string
}
type Values struct {
	WrapCode                        bool
	Owner                           Owner
	Source, InputKey, InputLifetime string
	ReadOnly                        bool
	Open                            bool
	Filter                          string
	Target                          int
	Reading                         Reading
	Labels                          Labels
}
type Snapshot struct {
	values   Values
	headings []Heading
	blocks   []CodeBlock
}

func New(values Values, headings []Heading, blocks []CodeBlock) Snapshot {
	return Snapshot{values: values, headings: slices.Clone(headings), blocks: slices.Clone(blocks)}
}
func (s Snapshot) Values() Values    { return s.values }
func (s Snapshot) HeadingCount() int { return len(s.headings) }
func (s Snapshot) Heading(index int) (Heading, bool) {
	if index < 0 || index >= len(s.headings) {
		return Heading{}, false
	}
	return s.headings[index], true
}
func (s Snapshot) CodeBlock(index int) (CodeBlock, bool) {
	for _, d := range s.blocks {
		if d.Index == index {
			return d, true
		}
	}
	return CodeBlock{}, false
}
