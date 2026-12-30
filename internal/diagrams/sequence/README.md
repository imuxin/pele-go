# 时序图

`Parse` 接收 `syntax.Prepare` 提供的原始行号、正文和配置，返回可反复布局的 `scene.Model`。参与者按首次出现的顺序排列，创建和销毁声明绑定到下一条符合条件的消息。激活条按栈配对，未结束的激活延续到参与者销毁或时间线结束。语法和语义诊断提供原始行列。

每次 `Layout` 独立测量文本、确定生命线间距，再沿事件顺序放置图元。`scene.Options.MaxWidth` 可触发间距收缩与文本换行，参与者、箭头和嵌套框需要的最小几何空间可能超过指定宽度。相同的模型、选项和测量结果生成相同的绘图。

## 文档样式

宿主可通过 `pele.Options.Config` 将 `sequence.style` 设为 `"document"`。此扩展让跨列注释按文字宽度居中，使用折角标注，把分组名称与说明放在同一个标题栏，按参与者列和嵌套内容的范围绘制分组边框。消息、注释和分组按相邻事件留出间距。默认样式保持不变。

`mirrorActors` 和 `rightAngles` 仍然独立控制底部参与者与自调用转角。宿主提供的初始配置可由源码中的配置覆盖。

## 兼容范围

- 支持 `sequence` 下的 `width`、`height`、`actorMargin`、`messageMargin`、`noteMargin`、`boxMargin`、`messageAlign`、`mirrorActors`、`rightAngles`、`hideUnusedParticipants`、`showSequenceNumbers` 和 `wrap`，以及 `wrap:`、`nowrap:` 标签前缀。参与者配置 `@{...}` 支持 JSON 与简单 YAML 键值形式的 `type` 和 `alias`。
- `link`、`links`、`properties` 和 `details` 存储参与者元数据。`properties.class` 应用到参与者图形。菜单交互、`details` 的 DOM 查找、内嵌图标和数学排版属于未实现选项。
- `par_over` 沿用普通 `par` 的分段时间布局。参与者 YAML 配置暂缺块标量、锚点以及复杂 YAML 集合。`box` 和 `rect` 的填色由 `scene.ValidColor` 校验，支持命名色、十六进制、RGB、HSL、OKLCH 和 `color(srgb …)`。文字和连线使用 `scene.InkOn` 选择对比色。
- Mermaid 的 `diagramMarginX`、`diagramMarginY`、`boxTextMargin`、`bottomMarginAdj`、`activationWidth`、`noteAlign`、`wrapPadding`、`labelBoxWidth`、`labelBoxHeight` 及分别为 actor、note、message 设置字体、字号或字重的选项暂无对应实现。字体测量统一使用 `scene.Options`。

## 验证

`go test ./internal/diagrams/sequence` 直接执行预处理、解析、布局、SVG 序列化和 XML 解析。`testdata/sequence-docs.json` 固定了 Pele 1.13.0 的 38 个 Mermaid 12.1.0 文档样例。测试还覆盖箭头几何、事件时序、嵌套边界、宽度约束及相同测量下的 SVG 摘要和并发一致性。
