package previewresource

import "testing"

func TestMarkdownResourcePaths(t *testing.T) {
	for _, tc := range []struct{ document, url, want string }{
		{"docs/readme.md", "../images/图%20一.png?raw=1#preview", "images/图 一.png"},
		{"docs/readme.md", "/assets/logo.svg", "assets/logo.svg"},
		{"readme.md", "./images/a.png", "images/a.png"},
		{"docs/readme.md", "images/version:1.svg", "docs/images/version:1.svg"},
		{"docs/readme.md", "%252e%252e/a.png", "docs/%2e%2e/a.png"},
	} {
		got, err := ResolvePath(tc.document, tc.url)
		if err != nil || got != tc.want {
			t.Fatal(tc, got, err)
		}
	}
	for _, dest := range []string{"https://example.test/x.png", "//example.test/x.png", "file:///tmp/x.png", "data:image/png;base64,abc", "../../secret.png", "%2e%2e/%2e%2e/x.png", "%00.png", "x\\y.png", "#heading", "%xx"} {
		if got, err := ResolvePath("docs/readme.md", dest); err == nil {
			t.Fatal("unsafe destination", dest, got)
		}
	}
}
