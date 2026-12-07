package collaboration

import "xggit/internal/durablefile"

func installStorageFile(source, target string) error { return durablefile.Replace(source, target) }
func syncStorageDir(path string) error               { return durablefile.SyncDir(path) }
