---
description: Go 测试规范。写单元测试、表驱动测试、为 pkg 包补测试时遵循本文件。
globs: backend/**/*_test.go, backend/**/*.go
alwaysApply: false
---

# Go 测试规范（backend）

基准：[Go Wiki - TableDrivenTests](https://go.dev/wiki/TableDrivenTests)、[Google Go Style - Best Practices (Tests)](https://google.github.io/styleguide/go/best-practices)。

## 位置与命名

- 测试文件与被测代码同包：`queryplan_test.go` 对 `queryplan.go`
- 函数名 `Test<被测函数>_<场景>`；场景用中文也可以（本仓库示例：`TestSanitize/子查询缺失时用重写查询兜底`）
- 这正是把纯逻辑下沉 `pkg/` 的意义：不连数据库也能测；涉及 DB/LLM 的逻辑要尽量拆出可测的纯函数

## 表驱动测试（默认写法）

```go
func TestParseResponse(t *testing.T) {
    tests := []struct {
        name    string
        content string
        wantErr bool
    }{
        {name: "纯 JSON", content: `{...}`, wantErr: false},
        {name: "非法 JSON", content: "{...}", wantErr: true},
    }
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            got, err := ParseResponse(tt.content)
            if (err != nil) != tt.wantErr {
                t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
            }
        })
    }
}
```

- 每个用例必须有 `name`，子测试用 `t.Run`
- 断言失败信息要带实际值：`t.Fatalf("got %+v, want %+v", got, want)`；比较结构体用 `reflect.DeepEqual` 或 `cmp.Diff`
- 只在需要中断时用 `t.Fatal`，单条断言用 `t.Error`

## 边界必测

- 空输入 / nil、最大值截断、重复项去重、降级路径（LLM 失败回退）、并发去重键
- 测试不依赖网络和真实模型：外部调用用注入的 `Expander`/闭包替身（参考 `queryplan.Expand` 的测试写法）
