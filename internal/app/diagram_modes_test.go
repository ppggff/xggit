package app

import "xggit/internal/feature/body"

func diagramModeKey(index int, key string) string       { return body.DiagramKey(index, key) }
func diagramMode(p *page, index int, key string) string { return p.fileBody.Diagram(index, key) }
func validDiagramModes(p *page, saved map[string]string) map[string]string {
	return p.fileBody.ValidModes(saved)
}
