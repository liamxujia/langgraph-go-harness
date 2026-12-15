---
id: "why-langgraph-and-go"
number: "01"
unit: "1"
unit_title: "How an Agent Harness Runs a Task"
title: "From LangGraph to Go: How an Agent Harness Runs a Task"
author: "Liam Xu"
language: "en"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# From LangGraph to Go: How an Agent Harness Runs a Task

Building a Reliable Agent Harness in Go · Article 01 · [Unit contents](README.md) · [中文原文](../zh/01-why-langgraph-and-go.md)

Open the app on your phone, add an Americano to your cart, and pay. When your pickup number lights up, walk over to the counter and collect your coffee. Those few steps look different from inside the app. It has to show the shop’s menu and available options, calculate the price of your order, and wait for confirmation of payment. Only then can it put the drink in the barista’s queue. When the barista finishes making it, the app updates the pickup status.

Suppose the owner of a coffee shop wants to use AI to build that app. A first description of the job might read like this:

> Customers can browse the menu, choose a coffee, and place an order. Staff can see paid orders, make the drinks, and mark them ready for pickup.

A model can turn that description into code for the menu and the order endpoint. Someone still has to write the code into project files, build and run the application, and test whether a customer can place an order. If the test fails, the model needs the error before it can make an informed revision.

We’ll write a program to connect those operations. It needs to know what the model produced, whether the file was written, and what happened in the test. Each result gives the program a basis for choosing its next action. To understand how the program runs a task, we’ll follow those results from one call to the next.

Over this series we’ll build an AI app builder in Go. It will start with the owner’s requirements, generate a coffee-ordering app, and return to the same project when the owner requests a feature or reports a problem. LangGraph gives us a reference for organizing steps and passing results between them. We’ll implement each mechanism in Go when the project gives us a reason to use it.

## Writing the model’s code into a project

Start with the owner’s first request: “A customer can order a coffee.” To implement it, we need to follow a customer through an actual order.

The customer opens the menu and sees the names and prices. After choosing a drink, they select the options on its product page. The order endpoint must save both the drink and its options. Once payment succeeds, the staff page must show what to make.

Suppose the model has generated the menu page. To add it to the project, the builder needs a destination and the contents of the file. A file-writing tool can accept those two values, perform the write, and return either confirmation or the reason it failed.

A `WriteRequest` holds the two values. `Path` is the path inside the project, and `Content` is the code to write. For now, `menuRequest` fixes one possible model response so we can follow it through the program.

```go
type WriteRequest struct {
	Path    string
	Content string
}

func menuRequest() WriteRequest {
	return WriteRequest{
		Path: "menu.html",
		Content: `<h1>咖啡菜单</h1>
<form action="/orders" method="post">
  <button name="product_id" value="americano">美式 18 元</button>
</form>`,
	}
}
```

The menu offers one Americano for 18 yuan. Clicking the button submits `product_id=americano` to `/orders`. Calling `menuRequest` gives us the path and the HTML. The file still has to be written.

A model can request a write by supplying that path and content. The builder checks that the path belongs to the project and that the write is allowed, then calls the tool. After a successful write it can return the result to the model, which can generate the order endpoint or ask to read another project file. [LangGraph workflows and agents](https://docs.langchain.com/oss/python/langgraph/workflows-agents)

Here is the file tool. At this stage it accepts writes to two files: the menu page, `menu.html`, and the order endpoint, `order.go`.

```go
func writeFile(project *os.Root, request WriteRequest) error {
	if request.Path != "menu.html" && request.Path != "order.go" {
		return fmt.Errorf("不允许修改文件：%s", request.Path)
	}
	return project.WriteFile(request.Path, []byte(request.Content), 0o644)
}
```

The caller opened `project` with `os.OpenRoot`, so file operations are rooted at the project directory. After checking the filename, the function passes the contents to `WriteFile`. A return value of `nil` means the write succeeded. Otherwise the caller gets the error. The example requires Go 1.25 or later, which provides `Root.WriteFile`. [Go documentation for Root.WriteFile](https://pkg.go.dev/os#Root.WriteFile)

The builder can also offer a read tool. It takes a path and returns the file’s current contents, giving the model the code it is about to change. Both tools have a specific input, an operation, and a result. The builder connects each model request to the tool that can carry it out.

We’ll call the program that generates and maintains the project the **builder**. The coffee app handles customers’ orders. The builder develops that app. Follow Figure 1 from top to bottom to see what the builder, model, and file tool exchange during one write.

![The builder sends the requirement to the model, checks the returned write request, calls the file tool, and sends the result back to the model.](../assets/01-write-sequence.svg#en)
_Figure 1. The model requests a file write. The builder checks the request, calls the tool, and returns its result. Dashed arrows carry results back to callers._

The boxes at the top of the lanes name the participants. The lighter box inside the builder’s lane is an operation performed by that participant: checking the target path and the arguments for the write.

## Using a test result to revise the code

The builder can now save generated code. To find out whether a customer can place an order, we’ll have it run a test that submits the same request as the menu form.

The form sends the coffee identifier under `product_id`. Suppose the generated endpoint looks for `id` instead. Here is the part of `submitOrder` that reads the request.

```go
const productField = "id"

func submitOrder(w http.ResponseWriter, r *http.Request) {
	productID := r.FormValue(productField)
	if productID == "" {
		http.Error(w, "缺少 "+productField, http.StatusBadRequest)
		return
	}
	fmt.Fprint(w, productID)
}
```

For this experiment the endpoint only reads the identifier and returns it to the caller. Since the form sent `product_id`, the call to `r.FormValue("id")` returns an empty string. The endpoint responds with HTTP 400 and `缺少 id` (“missing id”).

With `httptest`, we can submit `product_id=americano` directly to the handler and inspect the HTTP response without starting a server or opening a browser. We expect status 200 and the body `americano`. Looking up the wrong field gives us 400 and the missing-field message instead. [Go httptest documentation](https://pkg.go.dev/net/http/httptest)

Now let the builder start the test and collect the result. In `TestResult`, `Passed` records whether the test passed and `Output` holds the command output. From the project directory, `runTests` runs a fixed `go test` command to compile the endpoint and test files and execute the test.

```go
type TestResult struct {
	Passed bool
	Output string
}

func runTests(dir string) (TestResult, error) {
	cmd := exec.Command("go", "test", "-count=1", "order.go", "order_test.go")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	output, err := cmd.CombinedOutput()
	result := TestResult{Passed: err == nil, Output: string(output)}
	var exitError *exec.ExitError
	if err != nil && !errors.As(err, &exitError) {
		return result, fmt.Errorf("启动测试命令：%w", err)
	}
	return result, nil
}
```

There are two useful failure paths. If the endpoint fails to compile or the assertion finds the field mismatch, the command exits with a nonzero status. The builder receives `Passed: false` and output it can use in a repair. If the `go` command itself cannot start, the function returns an `error` and the builder stops to report it. [Go command execution](https://pkg.go.dev/os/exec#Command)

## Feeding the failure into the next model call

Once the builder has the output, it must put it in the next model request. Another call with only the original requirement would tell the model nothing about the failure. `ModelInput` carries the requirement, current code, and test output together.

```go
type ModelInput struct {
	Requirement string
	Code        string
	TestOutput  string
}
```

We’ll use `fakeModel` to make the handoff visible. On its first call it returns a prepared endpoint. When the test output contains the literal `缺少 id`, it changes the lookup to `product_id`. The [initial order fixture](../code/first-builder/testdata/order.go.txt) is the endpoint shown above, with its package declaration and imports.

```go
func fakeModel(input ModelInput) WriteRequest {
	code := initialOrder
	if input.Code != "" {
		code = input.Code
	}
	if strings.Contains(input.TestOutput, "缺少 id") {
		code = strings.ReplaceAll(code,
			`const productField = "id"`,
			`const productField = "product_id"`)
	}
	return WriteRequest{Path: "order.go", Content: code}
}
```

This function follows a scripted rule. The writes and test commands run for real. We can therefore repeat the experiment and see whether the failure from one test actually reaches the next call.

The `build` function connects generation, file writes, and testing. It puts the initial requirement in the model input and works with a project directory, a repair limit, and an output writer. The same model function handles the first generation and later repairs. `maxRepairs` counts only attempts after the initial generation.

If a write fails or the test command cannot run, the full function returns an `error`. When the command runs and an assertion fails, the builder sends its output to the model on the next iteration.

```go
func build(project *os.Root, model func(ModelInput) WriteRequest, maxRepairs int, out io.Writer) error {
	if maxRepairs < 0 {
		return errors.New("修复次数不能为负数")
	}
	input := ModelInput{Requirement: "订单接口应接收页面提交的 product_id"}
	for attempt := 0; attempt <= maxRepairs; attempt++ {
		request := model(input)
		if err := writeFile(project, request); err != nil {
			return err
		}
		fmt.Fprintf(out, "第 %d 次生成：写入 %s\n", attempt+1, request.Path)
		result, err := runTests(project.Name())
		if err != nil {
			return err
		}
		if result.Passed {
			fmt.Fprintln(out, "检查通过：可以准备预览")
			return nil
		}
		fmt.Fprintln(out, "检查未通过：")
		fmt.Fprint(out, result.Output)
		if attempt == maxRepairs {
			return fmt.Errorf("修复次数已用完：%d；任务未完成", maxRepairs)
		}
		code, err := project.ReadFile("order.go")
		if err != nil {
			return err
		}
		input.Code = string(code)
		input.TestOutput = result.Output
	}
	return errors.New("任务未完成")
}
```

On each pass, `model(input)` produces a write request, `writeFile` carries it out, and `runTests` checks the new code. Only after the test has returned does the builder use `Passed` to choose between completion and repair.

A passing test ends the loop. After a failed test, if a repair is still available, the builder reads back the current file and adds its contents and the failure output to `input`. The next call to the same `model(input)` therefore sees what happened on the previous pass.

The counter starts at zero for the first generation. A `maxRepairs` value of three permits four model calls in total: the first generation and up to three repairs. Figure 2 shows where the decision and the return path sit in the loop.

![A passing test leads to preview preparation. A failed test leads back to the model for repair or ends the task when the repair allowance is exhausted.](../assets/01-builder-loop.svg#en)
_Figure 2. A successful compile and order test make the project ready for preview preparation. On failure, the remaining repair allowance determines whether the builder tries again. This diagram follows successful file operations._

The first test reports `缺少 id`. The builder passes that message back through `input.TestOutput`. The second write corrects the field and the second test passes. With zero repairs allowed, the program stops after the first failure.

The program currently reaches “ready to prepare a preview” and cleans up its temporary project. Starting the app and generating a preview come later. What we can run today is the chain from a file write through an endpoint test, failure feedback, and a second revision.

The model proposes code using the requirement, existing source, and error. The tools read and write files and run commands. The builder checks requests, calls the tools, keeps their results, and decides whether to continue. We’ll use **agent harness** for the part of the system that organizes those tools and manages execution around the model.

## Where LangGraph and Go fit

Ordinary functions, conditionals, and a loop are enough for this example. As the builder grows, it will need to schedule several tests, wait for the owner to review a preview, and resume interrupted work. We’ll need to decide what each step leaves behind, how later steps obtain it, and which conditions determine the next step.

LangGraph provides a framework and runtime for orchestrating long-running, stateful agents. In our builder, keeping state means remembering which code version is current, what the last test found, and how many repairs have been used. Later steps need those facts to pick up the work. [LangGraph overview](https://docs.langchain.com/oss/python/langgraph/overview)

In Figure 2, boxes represent work, arrows show transitions, and conditions select a path. A LangGraph graph can organize both model calls and ordinary program steps. It also supports persistence and waiting for human input. We’ll draw on those ideas to implement the mechanisms our example needs in Go. [LangGraph overview](https://docs.langchain.com/oss/python/langgraph/overview)

Go is a statically typed, garbage-collected language with support for concurrency. We can use structs to hold task data, interfaces to describe model and tool calls, and functions to process inputs and return results. A function that encounters a failure commonly returns an `error` for the caller to handle. [Go specification](https://go.dev/ref/spec) · [Handling errors in Go](https://go.dev/doc/tutorial/handle-errors)

We already have several of those pieces. `TestResult` holds a result. `writeFile` and `runTests` carry out operations. A loop and a conditional decide whether to try another repair. Starting at the endpoint error in the execution log, we can follow `input.TestOutput` to the next model input.

LangGraph supplies a reference for execution semantics. Our builder runs Go code. When several steps need the same rules for branching, looping, and passing results, we’ll put those rules into a graph runtime. In this series, a **graph harness** is an agent harness that uses such a runtime to coordinate its work.

## Giving the shop owner a version to review

As we add the menu, order storage, and staff page, we’ll give the builder a preview step. Once the required tests pass, the owner can order an Americano in the preview and inspect the preparation instructions on the staff page. Simulated payment will let the owner try the whole flow during development.

Automated tests can check behavior we specified in advance. The owner still has to judge whether the app works at the counter. An order might be stored correctly while the drink options appear too small for a busy barista to notice. The builder needs to take that feedback back to the coding step and generate a new preview.

This kind of decision during execution is often called **human-in-the-loop**. The harness presents a result, receives approval, a change request, or a cancellation, and chooses what to do next. In our example the owner’s approval of the current preview allows the builder to arrange publication. A change request goes into the next model input and leads to another preview. [Human oversight in LangGraph](https://docs.langchain.com/oss/python/langgraph/overview#core-benefits)

The owner might be serving customers and open the preview much later. If the builder keeps “waiting for review” in a process variable, an exit loses the waiting position. It needs to persist at least the task identifier, the execution position, and the project version or code snapshot being reviewed. When a decision arrives, the builder can locate the task, verify that the decision concerns the same preview, and resume at the saved position. We’ll return to storage format, write timing, and duplicate decisions when we implement recovery.

## Building the first usable version

Our first runnable experiment writes prepared code to a temporary project, compiles the endpoint, runs its test, and gives the failure to a scripted model for repair. A mismatch between two form-field names is enough to take us around the loop once.

Next we’ll make the steps explicit, then build a coffee app that can run locally. Its menu will call an endpoint that saves the order, and its staff page will handle orders with simulated payment. The model will still be scripted, while file writes, tests, and the app itself run locally. We’ll be able to order an Americano, simulate payment, mark it ready on the staff page, and follow the same order through each change of status.

Once the basic version can be tried locally, we can connect a real model and give it the requirement, current source, and test output. The builder must still check tool requests and collect results. A passing test ends the revision. A failure with a repair available starts another attempt. An exhausted allowance or a rejected tool request ends the task with a failure. Preview generation and the owner’s review will give later steps their own conditions for proceeding.

Consider the owner’s next request. A customer should be able to add an extra shot of espresso to an Americano for three yuan. The builder must read the existing project, update the drink options and price calculation, and run the tests again. The 18-yuan Americano should now cost 21 yuan with the extra shot, and the barista should see that choice in the preparation queue. The project the owner already uses is the one we need to change.

Further work will give us equally concrete questions. How can several tests run at once? What must the builder save while a particular preview awaits review? How can the owner’s cancellation stop work already in progress? Each addition should give us a runnable way to check its result.

The owner needs a working ordering app first, then a way to change it as the shop’s needs evolve. We’ve begun with a single write request. Adding tools, tests, and human feedback to that path will let the builder deliver the first version and maintain it afterwards.

The [next article](02-from-linear-agent-to-graph.md) follows a model request through a tool result and into the next call, then draws those relationships as a graph.

The [companion README](../code/first-builder/README.md#运行) contains commands and sample output for the write, test, and repair example.

Run `go run main.go` in the [example directory](../code/first-builder/). The shared example prints its original Chinese output.
