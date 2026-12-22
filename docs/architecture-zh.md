# Pele Go 渲染引擎设计

移植基线为 Pele 1.13.0（`3a2f075`），对应 Mermaid 12.1.0。目标是在 Go 进程内从 Mermaid 源文本生成 SVG，并在 MyGo 1.0 的保留式界面绘制同一张图。参考实现有 33 种图表和 522 个文档样例。

## 使用路径

模块路径采用 `github.com/imuxin/pele-go`，根包名为 `pele`。`pele.Render(source, ...pele.Options)` 返回 `Result` 和 `error`。`Result` 携带 `SVG`、`Type`、`MermaidType`、`Width`、`Height` 与 `Links`。`pele.Parse` 返回可并发重复使用的 `*pele.Diagram`，后续可调用 `Layout` 获取 `scene.Drawing`，或调用 `Render` 生成 SVG。`pele.DetectType` 和 `pele.Supports` 供宿主在解析前检测输入。

`cmd/pele` 从参数指定的文件或标准输入读取源文本，可选 `-theme` 指定内置主题，向文件或标准输出写 SVG。`ui.Diagram(parsed, ...ui.DiagramProps)` 把已解析的图呈现在 MyGo 元素中。传入 `DiagramProps.Drawing` 时，组件直接使用调用方的布局，可以与 SVG 导出共享准确的图元坐标。示例画廊提供可编辑源文本、错误位置、图种选择和主题切换。

`ui.DiagramFunc` 在信号变化时读取新输入。布局缓存按模型或只读绘图指针、字体、语言以及参与布局的宽度、样式和资源策略区分。改变视口、配色或回调时保留几何数据。原生链接通过 MyGo 的 `Placer` 与画布共用同一帧的缩放和偏移。测试专用包 `internal/uitest` 负责窗口清理和响应式诊断，生产包不依赖它。

## 依赖与数据所有权

```text
cmd/pele ───► pele ───► internal/diagrams/<family> ───► internal/syntax
  │             │                  │
  │             │                  ├──► internal/graph ──► scene
  │             │                  └────────────────────► scene
  │             └──► scene ──► token
  └──► token, token/preset
examples/gallery ──► ui ──► pele, scene, theme, MyGo
                       theme ──► token, token/preset, MyGo
                       token/preset ──► token ──► Go 标准库
```

源文本限制、预处理、原始行号与分派由根包和 `internal/syntax` 管理。图种目录名沿用上游 `src/diagrams` 的短名。各图种静态接入，在自己的包里拥有模型、语法与几何。复合有向图的节点测量、分层、环路与边界交点收在 `internal/graph`。时序图、日历和坐标图有独立布局。每次布局从解析模型产生新的图元，调用者可同时以不同字体、宽度和主题绘制。

绘图契约保留具体几何、颜色语义和文本。SVG 后端负责 XML 转义、样式与链接校验、可访问名称和输出限制。MyGo 端消费相同的几何，颜色由所在子树的语义主题决定。库、CLI 和令牌层可在无窗口系统的环境下独立运行。

## 切片之间的开发契约

| 所属包 | 契约 |
| --- | --- |
| `internal/syntax` | `Line{Number int, Text string}` 保留缩进与原始行号。`Input{Type, MermaidType, Header, Title string; HeaderLine int; Lines []Line; Config map[string]any; MaxEdges int}` 中的 `Lines` 为头部之后的正文。`Prepare(source string, limit, maxEdges int, config map[string]any) (Input, error)` 与 `Detect(source string) (kind, mermaidType string)` 共用预处理。`At(line Line, column int, message string) error` 建立语法诊断。`Error{Code, Type, MermaidType, Message, Snippet string; Line, Column int}` 支持 `errors.As`。 |
| `internal/diagrams/<type>` | 每个包导出 `Parse(in syntax.Input) (scene.Model, error)`。`scene.Model` 的唯一方法为 `Layout(scene.Options) (scene.Drawing, error)`。`flowchart.Parse` 同时处理 `swimlane`，沿用上游语法并保留泳道布局。 |
| `scene` | `Options` 提供尺寸、时钟、文本测量和资源策略。`Drawing` 保存固有宽高、可访问标题及描述，并按绘制顺序保存图元。`WithResolvers` 建立本次布局的图标和公式缓存，`ExpandLabels` 将已成功求解的标签展开为普通图元。 |
| `scene` 的绘制方法 | `Rect`、`Ellipse`、`Polyline`、`Polygon`、`Label` 和 `Image` 描述几何。矩形与图片采用左上角和宽高，椭圆采用圆心和半径，文本的 y 坐标为基线，锚点为 `start`、`middle`、`end`。图元可使用 `fg`、`surface`、`series-1` 等语义色以及经校验的显式颜色。 |
| `internal/graph` | `Graph{Direction string; Nodes []Node; Edges []Edge; Groups []Group}` 实现 `scene.Model`。`Node{ID,Label,Shape,Group,Href string; Lines []string; Style scene.Style}`，`Edge{From,To,Label,Start,End string; Style scene.Style}`，`Group{ID,Label,Parent,Direction string}`。形状、连线端点和图形家族专用绘制按实际调用扩展。 |
| `token` | `Theme` 拥有图形语义颜色和调色板。`token.Default()` 返回默认亮色主题，`(*Theme).CSS(role string) string` 按语义解析。窗口投影和预设集合各自位于 `theme`、`token/preset`。 |

## 宿主扩展

图标和公式回调返回 `scene.Drawing` 和一个命中标志，使 SVG 与 MyGo 可以消费同一组矢量图元。回调返回的尺寸参与布局。公式只在上游开放数学标签的图种和文本位置求值。调用方提供的文本测量器、时钟和资源回调应与自己的并发调用方式兼容。

`scene.ResourcePolicy` 为链接和图像分别指定开关及允许的协议，在布局与写 SVG 时都生效。`LinkInfo.Internal` 表示 Mermaid 内部笔记引用，普通点击到文档片段仍属于普通链接。原生应用用 `DiagramProps.OnLink` 处理可导航的目标，用 `ResolveImage` 提供已经准备好的图片，链接与图片的外部 I/O 由宿主控制。

## 验收依据

1. 使用根包与 CLI 实际渲染，解析 SVG 树、检查有限尺寸及文案、确认确定性。来源固定的文档语料覆盖全部 33 个图种。每个图种另有贴近语法、布局和错误处理的断言。
2. 无头渲染仅依赖 Go 标准库。`internal/archtest` 守护依赖方向与共享 UI 的主题无关性。`make ci` 只读地检查 gofmt、vet、构建和无缓存竞态测试。
3. MyGo 通过 `NewTester` 驱动真实事件，检查局部主题、空态、错误恢复及渲染结果。画廊可导出 PNG 检查几何、文本和配色。
4. 文档样例的解析、各图种的语义覆盖和上游完整兼容测试是不同的证据。交付记录列明实际执行的测试与尚待验证的行为。
