---
description: Go 测试规范。写单元测试、表驱动测试、为 pkg 包补测试时遵循本文件。
globs: **/*_test.go, **/*.go
alwaysApply: false
---

# Go 测试规范

基准：[Go Wiki - TableDrivenTests](https://go.dev/wiki/TableDrivenTests)、[Google Go Style - Best Practices (Tests)](https://google.github.io/styleguide/go/best-practices)。

## 位置与命名

- 测试文件与被测代码同包：`user_test.go` 对 `user.go`
- 函数名 `Test<被测函数>_<场景>`；场景名用中文也可以，例如 `TestSanitize/非法字符被过滤`
- 把纯逻辑与 IO/外部服务拆开（如下沉到 pkg/），才能不连数据库也能测；涉及 DB/外部服务的逻辑要尽量拆出可测的纯函数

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

- 空输入 / nil、最大值截断、重复项、边界值、异常路径
- 测试不依赖网络和真实外部服务：外部调用用注入的接口/闭包替身（stub/mock）
