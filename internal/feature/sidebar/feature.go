package sidebar

import "xggit/internal/feature"

// Feature is what the sidebar has moved out of the application so far.
func Feature() feature.Feature[feature.Host] {
	return feature.Feature[feature.Host]{
		Name:  "sidebar",
		Parts: []feature.Part{feature.NewPart("AppPageSidebar", Restore)},
	}
}
