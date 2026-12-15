---
id: "runtime-framework-and-harness"
number: "03"
unit: "1"
unit_title: "How an Agent Harness Runs a Task"
title: "Who Does What in an Agent: Runtime, Framework, and Harness"
author: "Liam Xu"
language: "en"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
code_verified_at: "2026-09-25"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Who Does What in an Agent: Runtime, Framework, and Harness

Building a Reliable Agent Harness in Go · Article 03 · [Unit contents](README.md) · [中文原文](../zh/03-runtime-framework-and-harness.md)

Our builder calls a model, writes a file, and runs a test. The result determines whether it finishes, repairs, or reports failure. This time we’ll swap the model that repairs an error for one that produces the correct endpoint on its first call. Then we’ll use a model that asks to write `staff.html`, a file outside this task’s write allowance. We can follow how far execution gets in each case.

To accept a different model, `runGraph` needs a stable way to pass in a requirement and receive a write request. To refuse `staff.html`, the component that actually writes the file needs a rule about allowed paths. The scheduler can still use the results of tools and tests to choose a successor. These distinct places in the code give us a way to talk about a runtime, a framework, and a harness.

## What goes into a model call and what comes back

We represent a model with the function type `Model`.

```go
type Model func(ModelInput) WriteRequest
```

[`ModelInput`](../code/control-flow/main.go#L60) contains the requirement, current source, and test output. [`WriteRequest`](../code/control-flow/main.go#L20) contains a destination path and file contents. Any function with this signature can be passed to the executor as a `Model`. The signature is the current contract between the program and its model.

The previous article used the `repair` model, which changes the endpoint after it sees a test failure. The `correct` model lets us observe a first-pass success. [`selectModel`](../code/control-flow/main.go#L172) maps a mode name to a scripted model. This excerpt keeps the function and its switch and shows the two modes we’ll compare.

```go
func selectModel(mode string) (Model, error) {
	switch mode {
	// The full source also includes repair and broken.
	case "correct":
		return func(ModelInput) WriteRequest {
			code := strings.ReplaceAll(initialOrder,
				`const productField = "id"`,
				`const productField = "product_id"`)
			return WriteRequest{Path: "order.go", Content: code}
		}, nil
	case "outside":
		return func(ModelInput) WriteRequest {
			return WriteRequest{Path: "staff.html", Content: initialOrder}
		}, nil
	default:
		return nil, fmt.Errorf("未知模拟模型：%s", mode)
	}
}
```

The return value of `selectModel` is a function. The `correct` branch replaces the field name in the initial source and returns a request to write `order.go`. The `outside` branch requests `staff.html` so we can observe the file tool rejecting an out-of-scope write.

The `repair` model waits until it sees `缺少 id` (“missing id”). The `correct` model supplies the corrected `order.go` immediately, and `outside` supplies the disallowed destination. At startup, `run` selects the function and passes it to `runGraph`. The model step always calls `model(state.Input)`. The scheduler needs no mode-specific branch. After a test, `afterTest` reads the pass flag and repair count to choose completion, another call, or failure.

Today’s model contract returns one write request per call. A real model API introduces call errors, streamed output, and responses with several tool requests. Its messages also need to be converted into data the builder recognizes. That conversion belongs in a model adapter.

## How tools reach the project

After the model returns a request, the tools perform file operations and run the test command. The current program needs to write a file, read a file by path, and run tests. The `Tools` interface describes those operations.

```go
type Tools interface {
	Write(WriteRequest) error
	Read(path string) (string, error)
	Test() (TestResult, error)
}
```

The caller can pass `order.go` or `menu.html` to `Read`. It can use all three methods without assembling project paths at each call site. `LocalTools` holds the open project directory and supplies matching `Write`, `Read`, and `Test` methods. That makes it a concrete implementation we can pass to `runGraph`.

```go
type LocalTools struct{ Project *os.Root }

func (t LocalTools) Write(request WriteRequest) error {
	return writeFile(t.Project, request)
}
func (t LocalTools) Read(path string) (string, error) {
	code, err := t.Project.ReadFile(path)
	return string(code), err
}
func (t LocalTools) Test() (TestResult, error) {
	return runTests(t.Project.Name())
}
```

`LocalTools.Write` passes the request to `writeFile`. A call to `LocalTools.Read("order.go")` reads the endpoint in this project. `LocalTools.Test` starts the test command in the project directory. The model proposed a change. These Go methods perform the reads, writes, and tests.

![runGraph calls Write, Read, or Test through Tools. LocalTools dispatches the call to the corresponding file operation or test command.](../assets/03-tool-dispatch.svg#en)

_Figure 1. Each column follows a different tool call. The repair path reads the current code after a test fails. The columns do not imply concurrent execution._

The interface defines the available methods and their parameters. To decide whether a particular file may change, we must follow the call into `LocalTools.Write` and then into the path check in `writeFile`.

## How the runtime advances execution

Having a way to call each component leaves one question open: which component runs now? `runGraph` keeps the execution position in `next`, enters the corresponding switch branch, and uses the result to choose a successor.

After a test, `afterTest` reads `state.Result.Passed` and the repair count. It knows nothing about how to submit an order or which coffee identifier is valid. Those checks belong to `TestSubmitOrder`, which submits `product_id=americano` and expects HTTP 200 with the body `americano`. The routing function receives the combined pass or fail result of those assertions.

There are two different calls to follow. [The endpoint test](../code/control-flow/testdata/order_test.go.txt) submits the order and checks the HTTP response. [`runTests`](../code/control-flow/main.go#L47) starts `go test`, collects the output and exit result into a `TestResult`, and returns it to the scheduler. `Tools.Test` is the entry point for running the command. The business assertions live in the test file the command executes.

![runGraph calls the test tool. The command executes the business assertions and runTests collects the result. A command startup error returns immediately. Otherwise afterTest chooses the next step.](../assets/03-test-result-routing.svg#en)

_Figure 2. The endpoint test checks the requirement. The runner collects the command’s output and exit result. The routing function uses the result to select a successor._

Suppose we add a test that an unpaid order cannot enter the preparation queue. Its operations and assertions belong in the test file. The scheduler can continue using a pass or fail result. In this example `runGraph` keeps the state, invokes models and tools, and advances to the step selected by `afterTest`. We use **runtime** for the code that executes steps, selects their successors, and carries state forward.

## What a framework can make reusable

The `Model` contract gives `repair`, `correct`, and `outside` the same calling convention. `Tools` defines the methods the executor needs. Switching to `correct` gives us a passing first test. Switching to `outside` lets us watch a write to `staff.html` get rejected. Both runs use the same scheduler and the same ordering rules.

To connect a real provider, the builder could gather the owner’s requirement, current source, and test output, then declare a file-writing tool whose parameters are `path` and `content`. An adapter would encode that material in the provider’s request format and turn its response into the builder’s `WriteRequest`.

For example, an OpenAI Responses API response can contain a `function_call` item in `output`, with a function name, JSON-encoded arguments, and a call identifier. The adapter checks the name, parses the arguments, and maps `path` and `content` to `WriteRequest.Path` and `WriteRequest.Content`. [OpenAI function calling](https://developers.openai.com/api/docs/guides/function-calling)

An unsupported function, unparseable arguments, or a missing path should produce an adapter error before the file tool runs. One response can contain several calls. In a stream, even the JSON for one call can arrive in fragments. The adapter needs to associate fragments with their call, wait for completion, then parse and validate the request. A contract for real models must express errors, multiple calls, and the difference between a call being assembled and one ready to execute. [Streaming function calls](https://developers.openai.com/api/docs/guides/function-calling#streaming)

Message types, tool declarations, adapters, and assembly functions can all be reusable components. An assembly function might take a `Model`, `Tools`, and a repair limit and return a callable executor. Our [`run`](../code/control-flow/main.go#L196) serves a narrower purpose. It selects a model, prepares this project and its specific menu and test files, and invokes `runGraph` with `LocalTools` and the repair limit.

![main supplies the model mode and repair limit. run selects the model, creates the project, prepares the menu and tests, and passes the model and LocalTools to runGraph.](../assets/03-run-assembly.svg#en)

_Figure 3. The main steps in preparing one task. The source also shows where each preparation step can return an error._

A **framework** makes calling conventions and components available across tasks. It can define how to exchange model messages, how to call tools, and how to assemble them into a runnable process. Developers can then supply new models and tools without rewriting a scheduler for every combination.

## Where the harness enforces task limits

A common calling convention still leaves the permissions for this task to be decided. Our builder allows changes to `menu.html` and `order.go`. The write function compares the requested path to those two names before calling `project.WriteFile`.

```go
func writeFile(project *os.Root, request WriteRequest) error {
	if request.Path != "menu.html" && request.Path != "order.go" {
		return fmt.Errorf("不允许修改文件：%s", request.Path)
	}
	return project.WriteFile(request.Path, []byte(request.Content), 0o644)
}
```

The check compares the entire relative path. The model’s request for `staff.html` reaches `writeFile`, which returns `不允许修改文件` (“file modification is not allowed”) before writing. A path can be inside the project and still fall outside this task’s grant.

For an allowed path, `os.Root` confines the file operation to its root according to the Go API. The filename comparison adds a task-specific limit on what may change inside that root. `LocalTools.Read` can read a project file selected by the caller, while `LocalTools.Write` accepts only the two allowed names. The prompt may tell the model to change only `order.go`, but each actual write request must still pass through the tool’s check. [Rooted file operations in Go](https://pkg.go.dev/os#Root)

The repair limit acts at a different point. Startup reads `-max-repairs` and passes it to `runGraph`. After a failed test, `afterTest` compares the used allowance with the limit before permitting another model call. One limit acts on a write, the other on a transition.

At startup `run` selects a model, creates a temporary project, installs the test file, and passes the local tools and repair limit to the executor. On return, `main` prints the state, trace, and error. We use **agent harness** for the system that connects the model, tools, task state, and execution environment and makes them work together under the task’s rules. [LangChain’s agent harness](https://docs.langchain.com/oss/python/langchain/overview)

Here the contracts belong to `Model` and `Tools`, scheduling to `runGraph`, path enforcement to `writeFile`, and repair limits to `afterTest`. Together they form a small harness. Adding owner review will require it to retain the version awaiting review and receive the owner’s decision. Only approval for that version should enable the later publication step.

## How LangGraph and LangChain fit together

Runtime, framework, and harness describe responsibilities. To determine which package depends on another, look at the implementation. LangGraph supplies graph execution. LangChain agents are built on LangGraph and use features such as durable execution and human oversight. Developers can use LangGraph directly or use those capabilities through a LangChain agent. [LangGraph overview](https://docs.langchain.com/oss/python/langgraph/overview)

One product can serve several of these roles. LangChain offers framework components and also describes `create_agent` as a configurable minimal harness. It assembles a model, tools, a prompt, and middleware into an executable agent. We’ll use the same concrete approach in Go, identifying the code that advances a step, adapts a model, or enforces a task constraint. [LangChain overview](https://docs.langchain.com/oss/python/langchain/overview)

## Following one change through the system

For a change to the order endpoint, the responsibilities line up with these pieces of code.

| Point in the run | Code | Responsibility |
|---|---|---|
| Prepare the task | `run` | Select the model, open the project, and supply the repair limit. |
| Define component calls | `Model`, `Tools` | Specify model inputs and outputs and the methods for file access and testing. The business assertions live in `order_test.go`. |
| Advance execution | `runGraph`, `afterTest` | Call the current step and choose a successor from its result. |
| Enforce write permissions | `writeFile` | Check the allowed paths before changing a file. |
| Obtain the test result | [`runTests`](../code/control-flow/main.go#L47) | Compile the endpoint, run its test, and collect the output. |

This tells us where to make a change. Switching from `repair` to `correct` requires no change to `runGraph`. A real provider can return an API error, so its integration requires extending today’s contract, which returns only a `WriteRequest`. The adapter then translates requests and responses. Changing which files the task may write means changing the rule in `writeFile`. The repair limit comes from startup, and `afterTest` decides whether another attempt is allowed.

We’ve followed a change from the model’s proposed write through the tool’s file operation, the endpoint test, and the executor’s next decision. Next we’ll take the state, nodes, and edges that are implicit in local variables and make their execution rules explicit.

## Companion code

- [Article 01: file writes, endpoint tests, and repairs](../code/first-builder/README.md)
- [Articles 02–03: control flow and execution responsibilities](../code/control-flow/README.md)

Run `go run main.go -model=correct` in the [example directory](../code/control-flow/). The shared example prints its original Chinese output.
