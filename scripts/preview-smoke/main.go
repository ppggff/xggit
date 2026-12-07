// preview-smoke is an opt-in native rendering check. It uses an isolated,
// hidden MyGo window and writes only to the explicitly supplied output folder.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"xggit/internal/previewrender"
)

func main() {
	out := flag.String("out", "", "required report directory")
	flag.Parse()
	if *out == "" {
		panic("-out required")
	}
	if err := os.MkdirAll(*out, 0700); err != nil {
		panic(err)
	}
	mygo.App.SetName("xggit Preview Check")
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{Title: "Preview Check", Width: 800, Height: 600, Hidden: true, Content: ui.View(func(c *ui.Context) { ui.Box(c).Fill() })})
		r := previewrender.New(win)
		go func() {
			defer mygo.App.Quit()
			defer r.Close()
			report := map[string]any{}
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(404) }))
			defer server.Close()
			for _, test := range []struct {
				name, kind, source string
				dark, invalid      bool
			}{
				{"svg-text", "svg", `<svg xmlns="http://www.w3.org/2000/svg" width="400" height="100"><rect width="400" height="100" fill="#e5f0ff"/><text x="20" y="60" font-size="28" fill="#123456">SVG 中文 Label</text></svg>`, false, false},
				{"flowchart", "mermaid", "flowchart LR\n A[读取提交] --> B{有变更?}\n B -->|是| C[显示 Diff]\n B -->|否| D[完成]", false, false},
				{"sequence-dark", "mermaid", "sequenceDiagram\n participant U as 用户\n participant G as Git\n U->>G: 读取历史\n G-->>U: 提交列表", true, false},
				{"flowchart-breaks", "mermaid", `flowchart LR
 A["监控清单<br/>指定的系统表<br/>数据库和表"] --> B["定期只读采集<br/>meta_vacuum check-row<br/>业务运行期间可执行"]
 B --> C["四项指标<br/>版本可回收率<br/>整行可删率"]`, false, false},
				{"flowchart-breaks-plus", "mermaid", `flowchart LR
 A["监控清单<br/>指定的系统表<br/>（数据库 + 表 OID）"] --> B["定期只读采集<br/>meta_vacuum check-row<br/>业务运行期间可执行"]
 B --> C["四项指标<br/>V 版本可回收率<br/>D 整行可删率<br/>H 行号空洞率<br/>F 冻结欠账"]
 C --> D["阈值判定<br/>+ 连续两周期确认<br/>+ 规模下限"]
 D --> E["输出建议报告<br/>每表一行：建议 rewrite / 暂不处理<br/>并说明由哪项指标触发"]
 E --> F["由运维排停机窗口<br/>执行 rewrite-row"]`, false, false},
				{"class", "mermaid", "classDiagram\n class Repository {\n +history()\n }\n Repository --> Commit", false, false},
				{"invalid", "mermaid", "flowchart LR\n A[broken", false, true},
				{"svg-external", "svg", `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><image href="https://example.invalid/a.png"/></svg>`, false, true},
				{"svg-css-network", "svg", `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="30"><style>@import url("` + server.URL + `/style.css");rect{fill:url("` + server.URL + `/fill.svg")}</style><rect width="100" height="30"/></svg>`, false, false},
				{"source-as-data", "mermaid", `flowchart LR
 A["&lt;script&gt;fetch('` + server.URL + `/leak')&lt;/script&gt;"] --> B`, false, false},
				{"after-error", "mermaid", "graph TD\n A --> B", false, false},
			} {
				ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
				bitmap, err := r.Render(ctx, previewrender.Request{Kind: test.kind, Source: test.source, Dark: test.dark, PixelRatio: 2})
				cancel()
				if err != nil {
					report[test.name] = map[string]any{"error": err.Error(), "expected": test.invalid}
					continue
				}
				w, h := bitmap.Size()
				img := ui.Render(func(c *ui.Context) {
					bg := ui.Hex("#fafafa")
					if test.dark {
						bg = ui.Hex("#1e1e20")
					}
					ui.Box(c).Fill().Background(bg).Children(func() { ui.Image(c, bitmap).Size(float32(w), float32(h)) })
				}, w, h, 1)
				file, e := os.Create(filepath.Join(*out, test.name+".png"))
				if e == nil {
					e = png.Encode(file, img)
					file.Close()
				}
				entry := map[string]any{"width": w, "height": h, "unexpectedSuccess": test.invalid}
				if e != nil {
					entry["writeError"] = e.Error()
				}
				report[test.name] = entry
			}
			report["networkRequests"] = requests.Load()
			b, _ := json.MarshalIndent(report, "", "  ")
			_ = os.WriteFile(filepath.Join(*out, "report.json"), b, 0600)
		}()
	})
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
}
