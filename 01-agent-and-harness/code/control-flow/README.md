# 第 02–03 篇：控制流与执行职责

作者：Liam Xu

本例延续第 01 篇的咖啡项目字段问题，用 `Step`、`State` 和路由函数表达执行位置、数据与下一步，并通过 `Model` 和 `Tools` 分开模型、项目工具与调度代码。模型输出按固定规则生成，文件写入和 HTTP 接口测试实际执行。

对应正文：

- [第 02 篇：Agent 控制流的图表示](../../zh/02-from-linear-agent-to-graph.md)
- [第 03 篇：Agent 系统的职责划分](../../zh/03-runtime-framework-and-harness.md)

## 运行与结果

需要 Go 1.25 或更新版本，使用标准库，无模型账号、外部依赖和 `go.mod`。在本目录运行：

```sh
GOWORK=off go run main.go -model=repair
GOWORK=off go run main.go -model=correct
GOWORK=off go run main.go -model=broken -max-repairs=1
GOWORK=off go run main.go -model=outside
```

| 模拟模型 | 实际路径 | 结果 |
|---|---|---|
| `repair` | `model -> write -> test -> model -> write -> test -> done` | 修复一次，通过 |
| `correct` | `model -> write -> test -> done` | 无须修复，通过 |
| `broken`，最多修复一次 | `model -> write -> test -> model -> write -> test -> failed` | 达到修复上限，非零退出 |
| `outside` | `model -> write` | 拒绝不在允许范围内的 `staff.html`，没有运行测试，非零退出 |

`Tools.Read(path)` 按调用方提供的路径读取项目内文件；写入仍只允许 `menu.html` 和 `order.go`。模型替换为 `correct` 时，模拟函数直接返回使用 `product_id` 的代码。

每次运行使用独立临时目录，结束时清理。`testdata/` 的文件是随程序嵌入的实验输入，测试文件不在模型可写范围内。

## 本地验证

```sh
GOWORK=off go test -count=1 -v main.go main_test.go
GOWORK=off go vet main.go main_test.go
```

测试覆盖写入被拒绝后停止执行、无效配置在启动前报错，以及读取不同文件、文件缺失、路径越界和符号链接越界的情况。

## 实现边界

当前是固定步骤的顺序调度循环，直接修改一份局部状态。尚未实现通用图编译、局部 Update、Reducer、并行、子图调度、持久化、恢复、真实模型或预览服务。测试命令也没有取消或超时机制。正文中的子图是后续设计示意。

本例采用随代码提供的固定生成内容，`os.Root` 约束文件操作范围；它不提供生成代码的进程隔离。正式接入真实模型之前还需要实现受限执行环境。

代码使用 [Apache License 2.0](../LICENSE)。
