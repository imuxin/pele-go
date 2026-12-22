# Pele Go

Pele Go 在 Go 进程内把 Mermaid 文本渲染成 SVG，也可以用 MyGo 在桌面应用中绘制同一份布局。它移植自 Pele 1.13.0，支持上游登记的 33 种图表，语法基线为 Mermaid 12.1.0。渲染核心和命令行只依赖 Go 标准库。项目使用 Go 1.27.3 或更新版本。

## 从命令行生成 SVG

在仓库根目录运行下面的命令即可生成 `flow.svg`。

```sh
go run ./cmd/pele -o flow.svg <<'MERMAID'
flowchart LR
  A[读取源码] --> B[生成 SVG]
MERMAID
```

也可以运行 `go run ./cmd/pele -theme agy-light -o flow.svg diagram.mmd` 从文件读取并指定内置主题（支持 `pele-light`、`pele-dark`、`agy-light`、`agy-dark`，或组名简写 `pele`、`agy`，默认 `pele-light`）。省略 `-o` 会把 SVG 写到标准输出。错误写到标准错误，语法诊断会尽可能指向原始输入的行、列和片段。

## 在 Go 中渲染

```go
package main

import (
	"fmt"
	"log"

	"github.com/imuxin/pele-go"
)

func main() {
	result, err := pele.Render("flowchart LR\n  A[输入] --> B[输出]")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.SVG)
}
```

`Result` 包含 SVG、画布尺寸、链接、Pele 图种 `Type` 和 Mermaid 检测名 `MermaidType`。例如 `graph TD` 对应 `flowchart` 和 `flowchart-v2`。要在多个宽度下绘制同一份源码，可先调用 `pele.Parse`，再对返回的 `*pele.Diagram` 调用 `Render` 或 `Layout`。每次布局可指定 `MaxWidth` 和文本测量函数，甘特图可用 `Options.Now` 固定当前时间。通过 `errors.As` 可取得 `*pele.Error` 的诊断字段。

`Options.Theme` 设置 SVG 的语义配色，可直接传入 `github.com/imuxin/pele-go/token/preset` 提供的只读内置主题（`preset.Light()`、`preset.Dark()`、`preset.AgyLight()`、`preset.AgyDark()`），或通过 `preset.ByID` 与 `preset.Registry()` 按 ID 或分组查找；网页也可以通过 `--pele-fg`、`--pele-surface`、`--pele-series-1` 等 CSS 变量定制。`Options.Resources` 分别控制链接和图片。宿主可用 `Options.Icons` 和 `Options.Math` 提供矢量图元，供 SVG 与 MyGo 共用。

## 在 MyGo 中显示

原生组件使用 MyGo 1.0，预发布版本的具体提交固定在 `go.mod`。在 MyGo 视图中用 `ui.Diagram(parsed)` 挂载静态图表。组件从窗口获取上下文，键名通过返回元素的 `.Key(...)` 设置。

实时预览时，在源文本变化后调用 `pele.Parse`，再在 UI 线程更新图表信号。这样调整尺寸、切换配色时就可以复用布局。

```go
package preview

import (
	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/theme"
	"github.com/imuxin/pele-go/token/preset"
	"github.com/imuxin/pele-go/ui"
)

func View(diagram *mygo.Signal[*pele.Diagram]) {
	theme.ApplyThemes(preset.Light(), preset.Dark())
	ui.DiagramFunc(func() (*pele.Diagram, ui.DiagramProps) {
		return diagram.Get(), ui.DiagramProps{Width: 480}
	}).Key("mermaid-preview")
}
```

`theme.Apply(t)` 固定窗口主题，`theme.Scoped(t).Children(fn)` 设置静态子树主题，`theme.ScopedFunc(active.Get, fn)` 支持原地切换子树主题。自定义组件在挂载时用 `read := theme.Bound()` 捕获作用域，在后续绑定内调用 `read()`。

`DiagramProps.OnLink` 接收资源策略允许的链接。`ResolveImage` 可以读取已解码的图片信号。通过 `Drawing` 传入只读布局可与 SVG 导出共享图元坐标，布局变化时请替换指针。错误恢复和响应式画布可参考[画廊源码](examples/gallery/workspace.go)。

交互画廊可编辑全部 33 类样例，切换亮暗主题，并通过 `Cmd+K` 或 `Ctrl+K` 跳转。

```sh
go run ./examples/gallery
GALLERY_SNAPSHOT_DIR=/tmp/pele-gallery go run ./examples/gallery
```

Linux 画廊的文本渲染需要 Pango 和字体。安装方式及键盘操作见[画廊说明](examples/gallery/README.md)。

## 验证与兼容范围

`make ci` 检查格式，运行 `go tool mygo vet .`，在禁用 cgo 的条件下构建普通版和 `mygo_noinspector` 版，再运行无缓存竞态测试和分层架构测试。`go test ./internal/compat` 单独重放固定版本的 522 个上游文档样例，覆盖全部图种。测试还核对类型别名、SVG 结构、几何、诊断，以及固定时钟下源码与已解析模型的重复渲染结果。可指定用例运行，例如 `go test ./internal/compat -run '^TestDocumentationCorpus$/^flowchart$/^example-007$'`。

引擎使用 Go 布局和字体测量，几何间距、连线路径和宿主字体会影响最终图像。兼容性证据和分层设计分别见[语料来源](internal/compat/testdata/README.md)与[架构说明](docs/architecture-zh.md)。
