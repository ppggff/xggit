package app

import "strconv"

func diagramModeKey(index int, key string) string { return strconv.Itoa(index) + ":" + key }
func diagramMode(p *page, index int, key string) string {
	if p.diagramModes[diagramModeKey(index, key)] == "source" {
		return "source"
	}
	return "graph"
}
func validDiagramModes(p *page, saved map[string]string) map[string]string {
	out := map[string]string{}
	if p.toc == nil {
		return out
	}
	for _, d := range p.toc.diagrams {
		key := diagramModeKey(d.Index, d.Key)
		if saved[key] == "source" && len(out) < 128 {
			out[key] = "source"
		}
	}
	return out
}
