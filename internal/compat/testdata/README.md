# 文档语料来源

`corpus/` 原样收录 Pele 1.13.0 提交 `3a2f075ee0c3d914f0fad3545fc0f193693975ac` 中 `tests/corpus/` 的全部 33 份 `*-docs.json`，共 522 个文档正例。测试名 `TestDocumentationCorpus/<文件前缀>/example-NNN` 的 `NNN` 是 JSON 数组中从 1 开始的序号。[Pele 上游语料](https://github.com/obsidianmd/pele/tree/3a2f075ee0c3d914f0fad3545fc0f193693975ac/tests/corpus)

Pele 语料以 MIT 许可发布，版权归 kepano（2026）。Pele 的兼容基线为 Mermaid 12.1.0，语料包含 Mermaid 文档示例。Mermaid 以 MIT 许可发布，版权归 Knut Sveidqvist（2014–2022）。[Pele MIT 许可](../../../LICENSE) · [Mermaid MIT 许可](LICENSE.mermaid) · [Mermaid 12.1.0](https://github.com/mermaid-js/mermaid/tree/mermaid%4012.1.0)

Go 测试通过 `go:embed` 加载语料。`go test ./internal/compat` 可单独执行，`make ci` 执行完整门禁。
