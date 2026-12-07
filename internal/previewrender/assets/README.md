# Offline Mermaid asset

Pinned npm package: `mermaid@12.2.0` (MIT).
Source: https://registry.npmjs.org/mermaid/-/mermaid-12.2.0.tgz
Files extracted without modification:

- `package/dist/mermaid.min.js`: SHA-256 `a8a6a6f805b074a8261a2825c86f99c8054acb3b35f50bb7e24a4f9f2c3c3b9f`
- `package/LICENSE` → `MERMAID-LICENSE`: SHA-256 `ec9fb67dcb25eccc416ed56e1aab819222c805a2a4bfe4cb19e7556bf2ffde80`

The browser bundle includes its third-party license notices. Keep them when updating.
No CDN, Node.js, browser executable or local server is required at runtime.

The pinned bundle expects a browser-global esbuild namespace. MyGo Eval wraps
statements in an async function, so renderer initialization publishes that one
namespace before executing it. This compatibility adaptation is in Go; the
vendored file stays byte-for-byte identical. Recheck it when updating the bundle.

Native smoke: build `scripts/preview-smoke`, launch it as a signed macOS app
bundle with `-out <new-temp-directory>`. It creates a hidden native window,
exercises the real renderer, writes PNGs/report.json and quits. It does not read
or write xggit's daily settings. Other platforms have not been accepted yet.
