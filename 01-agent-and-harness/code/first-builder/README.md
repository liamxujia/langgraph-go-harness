# 第 01 篇：把文件写入、测试和修复接起来

作者：Liam Xu

本例对应[《从 LangGraph 到 Go 语言：理解 Agent Harness 的执行机制》](../../zh/01-why-langgraph-and-go.md)。模拟模型先返回一份读取错误字段的订单代码，程序实际写入文件、运行接口测试，再把失败输出交给模拟模型。第二轮修改字段以后，接口测试通过。

## 运行

需要 Go 1.25 或更新版本，并确保 `go` 在 `PATH` 中。本例只依赖标准库，没有 `go.mod`，不调用模型服务，也不需要 API Key。

在本目录运行：

```sh
GOWORK=off go run main.go
```

输入由示例固定：菜单表单提交 `product_id=americano`，订单接口最初却读取 `id`。程序创建临时项目，写入菜单页面、订单接口和事先准备的测试，执行 `go test -count=1 order.go order_test.go`。正常结束时会清理临时项目。

实际输出的关键部分如下，省略了测试耗时和汇总行：

```text
第 1 次生成：写入 order.go
检查未通过：
    order_test.go:17: 期望状态 200，实际 400；响应：缺少 id
第 2 次生成：写入 order.go
检查通过：可以准备预览
```

模拟模型的规则写在 `fakeModel` 中：收到包含“缺少 id”的测试输出，就把读取字段改成 `product_id`。文件操作和接口测试是真实执行的，修改内容由固定规则产生。

下面的命令把首次生成以后的修复次数设为零：

```sh
GOWORK=off go run main.go -max-repairs=0
```

首次测试失败后，程序输出 `修复次数已用完：0；任务未完成`，以非零状态退出。默认允许首次生成后最多修复三次，也就是最多生成四次。

## 文件与实现范围

- `main.go`：写入请求、文件工具、测试命令、模拟模型和修复循环。
- `testdata/order.go.txt`：模拟模型首次返回的订单接口代码，由 `go:embed` 嵌入程序。
- `testdata/order_test.go.txt`：事先提供的接口测试，同样嵌入程序；文件工具不允许模型直接修改这个文件。
- `main_test.go`：修复循环及其停止、文件范围和错误处理行为的测试。

菜单页面是一个 HTML 表单；接口只读取并返回咖啡编号。接口测试使用 `httptest` 直接调用处理函数，没有启动 HTTP 服务或浏览器。输出“可以准备预览”表示程序进入成功分支，目前没有生成预览、保存订单、计算金额、处理付款或发布应用。

本例在临时目录里执行随示例提供的固定代码。`os.Root` 限制文件操作范围，但不是生成代码的执行沙箱。本单元尚未给测试命令设置取消或超时机制，遇到持续运行的命令需要由操作者停止；后续接入真实模型时，还需要实现工具请求校验和受限的执行环境。

## 本地验证

```sh
GOWORK=off go test -count=1 -v main.go main_test.go
GOWORK=off go vet main.go main_test.go
GOWORK=off go run main.go
GOWORK=off go run main.go -max-repairs=0
```

测试覆盖真实的接口失败输出进入下一次模型输入、修复后的代码写入并通过测试、修复次数上限、拒绝越界路径和指向项目外的符号链接、保护测试文件，以及区分编译失败与命令无法启动。

代码使用 [Apache License 2.0](../LICENSE)。文章正文的版权说明见正文。
