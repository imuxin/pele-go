# Mermaid 语法预处理

`Prepare` 生成可交给图种解析器的 `Input`。`Detect` 使用同一预处理流程，未识别图种或预处理失败时返回两个空字符串。检测规则沿用 Pele 1.13.0（`3a2f075`）的顺序和别名。比如 `graph` 和 `flowchart` 的 `MermaidType` 为 `flowchart-v2`，`flowchart-elk` 为 `flowchart-elk`，`stateDiagram-v2` 为 `stateDiagram`。四种铁路图共享 `Type` `railroad`，各自保留 `MermaidType`。

## 源码与坐标

- `Prepare` 在预处理前按原始源码的 UTF-16 码元数检查长度，包含 BOM、换行、注释和元数据。`limit` 小于等于零时使用 `50_000`。`Detect` 直接使用预处理。`maxEdges` 小于等于零时使用 `5_000`，由各图种解析器按需执行。
- 源码开头的 UTF-8 BOM 会移除。LF、CRLF 或单独 CR 均产生物理行号。`HeaderLine` 指向第一条图语法的物理行，`Header` 保留该行的语法文字及缩进，包括 `pie showData title Pets`、`graph LR;A-->B`、`gitGraph:`。`Lines` 从头部下一物理行开始，保留各行的原缩进、尾随空白、正文空行和物理行号。末尾换行结束当前行。分号和同一行的后续语句由图种解析器解释。
- 判定头部时跳过空行和 `%%` 整行注释。正文中的整行 `%%` 注释通常移除。`agentflow` 和 `eventmodeling` 保留此类正文行，由各自语法处理。行末注释也交给图种解析器。
- `%%{…}%%` 指令可跨行，或和图语法在同一行。扫描会跳过同一物理行上的引号内容及普通注释。指令独占的行会移除。与语法共行时用空白保留后续文字的列位置。

## 配置

在空白和整行注释后的首个 `---` 可以开启前置 YAML，使用同缩进的 `---` 结束。读取块映射、序列、行内映射和序列、引号与普通标量、多行标量、YAML 注释。锚点、别名和自定义标签会产生语法诊断。`title` 用于 `Input.Title`，配置读取自 `config`。顶层的 `displayMode` 是 `config.gantt.displayMode` 的简写。

配置由低到高依次叠加调用方 `config`、前置 YAML 的 `config` 与 `displayMode` 简写、按源码顺序出现的指令。`init` 和 `initialize` 读取 JSON 对象，也接受单引号字符串。`wrap` 设置 `wrap` 为 `true`。闭合的未知指令及参数无效的 `init` 或 `initialize` 会从源码移除并跳过合并。

对象递归合并，数组和标量整体替换。对象、数组、数字和 `null` 表示为 `map[string]any`、`[]any`、`float64` 和 `nil`。调用方提供的无环 `map[string]any` 和 `[]any` 容器会递归复制，其他 Go 类型按原值传递。合并会跳过 `__proto__`、`constructor` 和 `prototype`。

## 诊断与实体

`Prepare` 和 `At` 返回可用 `errors.As` 提取的 `*syntax.Error`。`Code` 区分 `limit`、`syntax` 和 `unsupported-diagram`。有位置时，`Line` 与 `Column` 从 1 开始，列按 Unicode 码点计数，`Snippet` 包含对应物理行及 `^` 标记。`At` 接收原始 `Line`，列超出行末时指向行尾。没有位置时行和列为零。图种解析器或分派层可以补充 `Type` 和 `MermaidType`。

在解析出标签后可调用 `DecodeEntities`。它识别 Mermaid 的 `#35;`、`#quot;`，以及有分号结束的 HTML 命名和数字实体。未知实体和无效码点保留原文字。预处理保留源码里的实体拼写。

## 验证

包内测试可用 `go test ./internal/syntax` 独立运行。移植时用上游 `tests/corpus/*-docs.json` 的 522 个样例验证了检测、预处理和物理行对应关系，涵盖 33 个图种和 82 个前置 YAML 块。
