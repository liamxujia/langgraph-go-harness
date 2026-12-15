---
id: "runtime-framework-and-harness"
number: "03"
unit: "1"
unit_title: "Agent Harness がタスクを実行する仕組み"
title: "エージェントの責務を分ける：ランタイム、フレームワーク、Harness"
author: "Liam Xu"
language: "ja"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-25"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# エージェントの責務を分ける：ランタイム、フレームワーク、Harness

Go で構築する信頼性の高い Agent Harness · 記事 03 · [この単元の目次](README.md) · [中国語の原文](../zh/03-runtime-framework-and-harness.md)

前回のビルダーの実行プロセスをモデル呼び出し、ファイル書き込み、テストに分け、テスト結果に基づいて完了、修正、または失敗を選択した。この回では、「エラーが見られた後に修正する」シミュレーションモデルを「最初から正しいコードを返す」モデルに変更し、モデルがこのタスクで許可されていない `staff.html` の書き込みを要求する様子を観察し、スケジューリングが引き続き進行するか、または書き込み要求がどこで拒否されるかを確認する。

モデルを変更する際、`runGraph` はどのように要件を渡し、どのように書き込み要求を得るかを知っていなければならない。モデル要求が `staff.html` に書き込まれる時、実際にファイルを書き込む入口は、このタスクが許容する範囲内かどうかを判断する必要がある。二つの変更はそれぞれモデル呼び出しの規約とツールの入口にあり；スケジューラーは依然としてツールとテスト結果に基づいて次のステップを選択する。これらのコードを通じて、実行時、開発フレームワーク、Harness の役割を区別することができる。

## モデルのインターフェースが入出力を定める

`Model`という関数型を使ってモデルを表す：

```go
type Model func(ModelInput) WriteRequest
```

[`ModelInput`](../code/control-flow/main.go#L60)には要件、現在のコード、テスト出力が含まれ、[`WriteRequest`](../code/control-flow/main.go#L20)には目標ファイルパスと内容が含まれます。この入出力形式を使用する関数は、実行プログラムに `Model` として渡すことができます。これが現在のプログラムとモデル間の呼び出し規約であり、モデル契約とも呼ばれます。

前回使用した `repair` モデルはテスト結果に基づいて修復インターフェースを提供します。代替モデルの効果を確認するため、この回は最初に正しいコードを返す `correct` モデルを使用します。[`selectModel`](../code/control-flow/main.go#L172) はモード名を対応するシミュレーションモデルにマッピングします。以下では関数と `switch` の構造を保持し、`correct` と `outside` が比較に参加する部分を集中的に示します。他のモデルについては完全なソースコードを参照してください。

```go
func selectModel(mode string) (Model, error) {
	switch mode {
	// repair 和 broken 模式见完整源码。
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

`selectModel` は関数を返します。`correct` ブレークは初期コードからフィールド名を置き換え、その後 `order.go` に書き込まれるリクエストを返します。`outside` ブレークは意図的に `staff.html` への書き込みをリクエストし、ツールが越境パスを拒否するかどうかを確認します。

前回の `repair` モデルは「缺少 id」 (idが不足している)と通知された後にコードを変更する；上記の `correct` モデルは最初から修正後の `order.go` を返し、`outside` モデルは意図的に `staff.html` に書き込まれたリクエストを返す。起動関数 `run` はまず名前に基づいてモデルを選択し、その関数を `runGraph` に渡す。`runGraph` が受け取るのはこの関数であり、モデルのステップを実行する際には `model(state.Input)` を統一して呼び出すため、`repair`、`correct` または `outside` に別々の実行ブレークポイントを追加する必要はない。テストが終了した後、ルーティング関数 `afterTest` は `state.Result.Passed` と修正回数のみを確認し、完了した場合はモデルを再呼び出すか、未完了であることを報告する。

現在のモデル契約では、1回に1つのファイルの書き込み要求のみをサポートしています。今後、実際のモデルをモデルAPI経由で呼び出す際には、API呼び出しの失敗、ストリーム出力、複数のツール要求を一度に返すような状況も処理する必要があります。モデルAPIから返されるメッセージも、プログラムが理解できるデータに変換される必要があります。この変換は、後ほど説明するモデルアダプターが担当します。

## ツールのインターフェースがプロジェクトへのアクセス方法を定める

モデルがリクエストを返した後、ファイル操作とテストコマンドはツールによって実行されます。現在のプログラムには、ファイルへの書き込み、パスによるファイルの読み込み、およびテストの実行という3つの機能が必要で、`Tools` インターフェースで表すことができます：

```go
type Tools interface {
	Write(WriteRequest) error
	Read(path string) (string, error)
	Test() (TestResult, error)
}
```

`Read` はパスを受け取り、呼び出し側は `order.go` または `menu.html` を読み取るかを明確に選択できます。実行プログラムはこれら3つの方法を使用し、各呼び出し時でプロジェクトディレクトリを再構成する必要はありません。`Tools` はインターフェースであり、呼び出し側が必要とする3つの方法を定義しています。`LocalTools` は開いているプロジェクトディレクトリの具体的なタイプです。これは `Write`、`Read` および `Test` と同じ署名を実装しているため、`runGraph` に `Tools` として渡すことができます：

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

`LocalTools.Write` を呼び出すとき、リクエストは `writeFile` に渡されます；`LocalTools.Read("order.go")` を呼び出すとき、メソッドは現在のプロジェクト内の注文インターフェースを読み込みます；`LocalTools.Test` を呼び出すとき、メソッドはプロジェクトディレクトリでテストコマンドを実行します。これらは Go 言語の `LocalTools` で定義されているメソッドです：モデルは変更内容のみを提案し、具体的な読み書きとテストはメソッド内のコードによって実行されます。

![runGraph は Tools インターフェースを通じて書き込み、読み取り、テスト方法を実行し、LocalTools がプロジェクトファイル操作とテストコマンドに呼び出しを委ねる](../assets/03-tool-dispatch.svg#ja)

*図1：ツールの方法と実際の操作との対応関係。3列は異なる呼び出しを表しており、同時に実行されることを意味するものではない。この例では、修正が必要な時に現在のコードを読み込む。*

`Tools` インターフェースではメソッドとそのパラメータが定義されていますが、どのファイルを変更できるかは指定されていません。実際に書き込み要求が `LocalTools.Write` に到達した後、そこで呼び出される `writeFile` がパスをチェックし、ファイルに書き込むかどうかを決定します。

## ランタイムが各ステップの実行を進める

前のセクションでは「モデルとツールをどのように呼び出すか」について解決しましたが、次に呼び出しの順序を決定する必要があります。`runGraph` は実行位置を `next` に保存し、対応する `switch` ブレークポイントを実行し、返される結果に基づいて次のステップを選択します。

テスト後の `afterTest` については前の記事で詳しく説明しています。それは `state.Result.Passed` と修正回数を読み取り、完了、失敗、またはモデルの再呼び出し位置を返します。この関数は注文リクエストを読むことも、コーヒーの番号が正しいかを判断することもありません。現在の `TestSubmitOrder` は `product_id=americano` を送信し、応答が HTTP 200 であり、本文が `americano` であるかをチェックします。`afterTest` はこれらのアプリケーションの合計結果、すなわち成功または失敗のみを受け取ります。

ここでは2つの呼び出しポイントを区別できます。[`order_test.go`](../code/control-flow/testdata/order_test.go.txt)は注文を送信し、HTTP応答を確認して、インターフェースの動作が要求に合致しているかを判断します。[`runTests`](../code/control-flow/main.go#L47)は`go test`を起動し、コマンドの出力と終了結果を`TestResult`にまとめ、それをスケジューラーに渡します。`Tools.Test`はテストコマンドを呼び出す入口であり、具体的なビジネスアプリケーションの断言は実行されるテストファイル内に記述されます。

![runGraph はテストツールを呼び出し、go test でビジネスアプリケーションの断言を実行し、runTests で結果を収集した後、afterTest によって完了、修正、または失敗が選択されます。コマンドが起動できない場合は直接エラーが返されます](../assets/03-test-result-routing.svg#ja)

*図 2：ビジネステストによりインターフェースが要件を満たしているかを判断し、`runTests` は終了結果と出力を収集し、`afterTest` が次のステップを選択します。コマンドが起動できない場合、直接エラーが返されます。*

今後、「未払い注文は製作キューに入れられない」というテストを追加し、テストファイルには新しい注文操作とアプリケーションが含まれる。`afterTest` は依然として成功または失敗の結果を使用でき、完了、修正、または停止を選択できる。現在の `runGraph` は `State` を保存し、モデルとツールを呼び出し、`afterTest` の結果に基づいて次のステップに進み、実行時における**実行とスケジューリング**を示している。実行ステップ、後続ノードの選択、状態の伝達などの規則を一括して管理するプログラムが、ここで言う実行時、すなわち Runtime である。

## フレームワークが呼び出し規約とアダプターを提供する

`Model`は`repair`、`correct`、および`outside`に同じ入出力形式を採用させ、`Tools`は`runGraph`に必要な方法を定義する。起動時には`correct`を使用して、最初のテストを通過させることもできる。または`outside`を使用して、`staff.html`への書き込み要求が来た際に、`LocalTools.Write`が`writeFile`を通じてその要求を拒否する様子を観察することもできる。`runGraph`はこれら二つのモデルによって呼び出し順序が変わることはなく、これらのタイプの規定により、各モデルを独立したスケジューリングコードとして記述することを避ける。

実際のモデルを接続する時、モデルアダプターを追加できます。ビルダーは、店主の要求、現在のプロジェクトコード、テスト出力からモデル入力を準備し、ファイル書き込みツールを宣言し、操作名を指定し、パラメータ構造では `path` と `content` の2つのフィールドを定義します。アダプターはこれらの情報を目標モデル APIが受け入れることができるリクエストに変換し、応答をビルダーが認識する `WriteRequest` に変換します。

OpenAI Responses APIの関数呼び出しを例にすると、応答の`output`には`type`が`function_call`の項目があり、関数名、JSON形式のパラメータ、および呼び出し識別子が含まれます。アダプターは関数名を確認し、パラメータを解析して、`path`と`content`を`WriteRequest.Path`および`WriteRequest.Content`にそれぞれ代入する必要があります。[OpenAI 関数呼び出しドキュメント](https://developers.openai.com/api/docs/guides/function-calling)

関数名がサポートされていない、パラメータが解析できない、またはパスが欠落している場合、アダプターはエラーを返すべきであり、ファイルツールに実行を続けることはできません。一つの応答には複数の関数呼び出しが含まれることがあり、ストリーム応答の場合、同じ呼び出しの JSON パラメータが段階的に届くこともあります。アダプターはこれらの断片を各呼び出しごとに集め、パラメータの受信が完了した後に、完全な書き込みリクエストを解析し検査する必要があります。途中で受け取った断片を直接ファイルツールに渡すことはできません。したがって、実際のモデルの呼び出し規約では、APIエラー、複数のツールリクエスト、およびストリーム出力中でのアセンブリと完了したリクエストも表示される必要があります。[OpenAI ストリーム関数呼び出し説明](https://developers.openai.com/api/docs/guides/function-calling#streaming)

メッセージタイプ、ツール宣言、モデルアダプター、そしてモデルとツールを実行可能なプロセスに組み立てる関数は、再利用可能な開発コンポーネントになり得ます。例えば、プロセスを作成する関数は `Model`、`Tools` および修復上限を受け取り、実行可能な実行プログラムを構成して返します。[`run`](../code/control-flow/main.go#L196) はタスクの起動関数であり、モデルを選択し、プロジェクトとテストファイルを準備し、`LocalTools` と修復上限を `runGraph` に渡して実行します。ここで準備されるのはこの例の固定されたメニューとテストファイルであり、異なるタスクで再利用可能なフレームワークのエントポートではありません。

![main のモデルパターンと修復上限を入力し、run はモデルの選択、プロジェクトの作成、メニューとテストファイルの準備を行い、最後にモデルと LocalTools を runGraph に渡す](../assets/03-run-assembly.svg#ja)

*図 3：`run` がタスクを準備し、`runGraph` を呼び出す方法。図では主要な準備手順のみが展開されています。各ステップのエラー返りは完全なソースコードを参照してください。*

それは、モデルの入出力やツールの呼び出し方法、そしてモデルとツールがどのように実行プロセスに組み込まれるかを、異なるタスクで利用できる共通の規約やコンポーネントとして整理しています。開発者は、これらの規約に従って具体的なモデルやツールを組み合わせることができ、各組み合わせごとに呼び出し順序を再設計する必要はありません。これらの呼び出し規約と再利用可能なコンポーネントによって形成される開発ツールこそが、ここで議論されているFrameworkです。

## Harness が実行中にタスクの制約を適用する

モデルとツールの定義が共通の呼び出し方法になった後、一つのタスクで何ができるかを明確にする必要があります。この例では、`menu.html` と `order.go` を更新することが許可されているため、書き込み関数は `project.WriteFile` を呼び出す前に、これら二つの許可値とリクエストパスを比較します：

```go
func writeFile(project *os.Root, request WriteRequest) error {
	if request.Path != "menu.html" && request.Path != "order.go" {
		return fmt.Errorf("不允许修改文件：%s", request.Path)
	}
	return project.WriteFile(request.Path, []byte(request.Content), 0o644)
}
```

ここで比較されるのは完全な相対パスです。シミュレーションモデルは `staff.html` に書き込むことを要求しますが、今回のタスクでは `menu.html` と `order.go` のみを変更することが許可されています。そのため、`writeFile` は書き込み前に「ファイルの変更は禁止です」と返されます。たとえファイルがプロジェクトディレクトリ内に存在しても、このタスクの許可範囲を超えることはできません。

許可されたパスについては、`os.Root` がファイル操作がプロジェクトディレクトリを超ることを防ぎ、`Root` メソッドの呼び出しは Go 標準ライブラリによって実行され、`writeFile` 内のパス比較はビルダーがこのタスクに追加した規則です。前者はどのディレクトリにアクセスできるかを制限し、後者はこの回にどのファイルを変更できるかを制限します。この例の `LocalTools.Read` は呼び出し側が指定したプロジェクト内のファイルを読み取ることができ、`LocalTools.Write` は上記の二つの書き込みパスのみを受け入れます。ビルダーはモデルの入力で「この回は `order.go` のみを変更する」と指定しても、実際の書き込みリクエストはすべて `LocalTools.Write` を通じて行われ、そこで `writeFile` がパスをチェックします。[Go ディレクトリ範囲のファイル操作](https://pkg.go.dev/os#Root)

修復回数は別のタスク制限です。起動プログラムは `-max-repairs` から上限を取得し、`runGraph` に渡します。各テスト失敗後、`afterTest` は既に使用した回数と上限を比較し、モデルの再呼び出しが可能かどうかを決定します。パス範囲は書き込みエントリで実行され、修復上限は次のステップを選択する際に実行されます。

起動時、`run` は `-model` に応じてシミュレーションモデルを選択し、一時プロジェクトを作成してテストファイルを作成します。その後、`LocalTools` と修復上限を `runGraph` に渡します。`runGraph` は状態、実行トラッキング、エラーを返し、`main` はこれらの結果を出力します。モデル、ツール、タスクの状態、運用環境を接続し、これらのコンポーネントがこのタスクの要求に従って共同で実行されるシステムを、本シリーズでは Agent Harness と呼びます。[LangChain Agent Harness 説明](https://docs.langchain.com/oss/python/langchain/overview)

このプログラムでは、`Model` と `Tools` がコンポーネントの呼び出し方法を定義し、`runGraph` が実行順序を決定し、`writeFile` が許可されないパスを拒否し、`afterTest` が上限を超える修正を阻止します。ビルダーはこれらの部分を組み合わせて、小さな Harness を形成します。後で店主の検収時に、検収対象のバージョンを保存し、店主の決定を受け入れる必要があります。そのバージョンが受け入れられるとのみ、次のリリースプロセスに進みます。

## LangGraph と LangChain の関係

Runtime、Framework、Harnessは、プログラムを観察する際に使用される役割名です。名前だけで、どのソフトウェアパッケージがどのパッケージを依存しているかを判断することはできません。公式実装を例にとると、LangGraphはグラフの実行能力を提供します。LangChainのAgentはLangGraph上に構築され、その永続実行と人工介入の能力を利用します。読者は直接LangGraphを使用することも、LangChainのAgentを通じてこれらの能力を利用することもできます。[LangGraphの概要](https://docs.langchain.com/oss/python/langgraph/overview)

これらの名称も互いに排他的な分類にはなりません。例えば、LangChain はフレームワーク層のコンポーネントと呼び出し方法を提供し、その `create_agent` は公式には設定可能な最小の Harness と呼ばれています。なぜなら、モデル、ツール、ヒントワード、ミドルウェアを実行可能な Agent に組み込んでいるからです。Go言語プログラムについて議論する際にも、どのコードが具体的にステップを推進し、モデルに適合させるか、またはタスク制限を実行するかを指摘し、役割と実際の動作を対応させます。[LangChain 概要](https://docs.langchain.com/oss/python/langchain/overview)

## 1 回の呼び出しをたどって 3 つの役割を確かめる

今では、1回のファイル変更を具体的なコードに対応させることができます。

| 実行位置 | 現在のコード | 担当していること |
|---|---|---|
| タスクの準備 | `run` | モデルを選択し、プロジェクトを開き、修復上限を設定する |
| 約定コンポーネントの呼び出し方法 | `Model`、`Tools` | モデルの入出力を定義し、ファイルの読み書きとテストコマンドを呼び出す方法；ビジネスアプリケーションの断言は `order_test.go` にあります |
| 推進ステップ | `runGraph`、`afterTest` | 現在のステップを呼び出し、結果に基づいて次のステップを決定する |
| 実際の書き込みを制御する | `writeFile` | 許可範囲を確認し、プロジェクトファイルを更新する |
| テスト結果を得る | [`runTests`](../code/control-flow/main.go#L47) | コンパイルインターフェース、テスト実行、出力の収集 |

この分担により、修正がどこに行われるかがわかります：`repair` を `correct` に変更し、`runGraph` は変更不要です。実際のモデルを接続する際、現在の `Model` は `WriteRequest` のみを返すため、モデル API の呼び出しエラーを報告できません。したがって、呼び出し仕様を拡張する必要があります。アダプターは API のリクエストと応答をその仕様で使用されるデータに変換します。修正が許可される書き込みファイルについては、`writeFile` のパス規則を変更する必要があります。修正回数は起動パラメータから入力され、引き続き修正できるかどうかは `afterTest` で判断されます。モデルの選択、実行順序、ツールの権限はそれぞれ調整可能です。

この注文インターフェースを修正することで、モデルが書き込み要求を出す方法、ツールがファイルを変更しテストを実行する方法、そして `runGraph` が結果に基づいて進める方法が明らかになります。次に、State、Node、Edgeから始めて、現在局部変数に依存して進められているプロセスを推測可能なグラフ実行ルールに整理します。

## サンプルコード

- [第 01 篇：ファイルの書き込み、テストと修復](../code/first-builder/README.md)
- [第 02–03 篇：制御フローと実行責務](../code/control-flow/README.md)
