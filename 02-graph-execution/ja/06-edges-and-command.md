---
id: "edges-and-command"
number: "06"
unit: "2"
unit_title: "グラフの実行をたどる"
title: "Edges でノードをつなぎ、Command で更新と遷移先を返す"
author: "Liam Xu"
language: "ja"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-11-29"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Edges でノードをつなぎ、Command で更新と遷移先を返す

Go で構築する信頼性の高い Agent Harness · 記事 06 · [この単元の目次](README.md) · [中国語の原文](../zh/06-edges-and-command.md)

ビルダーは注文インターフェースをファイルに書き込み、その後テストを実行する。最初のテストで失敗し、「缺少 id」 (idが欠落している)という出力が出る。このタスクでは一度修正が許可される。ビルダーは次にモデルノードに戻り、修正を要求すべきだ。図の中で、書き込みからテストへ、そしてテストからモデルへという二つのパスをどのように表現するか？

## 固定エッジと条件付きエッジで次のステップを決める

ノードから次のノードへの接続をエッジと呼びます。ファイルへの書き込みに成功したら必ずテストを実行するので、グラフを組み立てる時点で `write` と `test` をつなげます。これが**固定エッジ**です。Go の例では `firstGraph` が `GraphDefinition.Edges` に `{From: "write", To: "test"}` を登録し、始点と終点を定めます。[グラフ内の固定エッジ](../code/graph-semantics/main.go#L54)

`test` からどのエッジをたどるかは、テスト結果が出てから決まります。成功なら `preview` に進みます。失敗したときは、修正できる回数が残っていれば `model` に戻り、使い切っていれば `END` に進みます。これが**条件付きエッジ**です。Go の例では `Routes["test"]` にルーティング関数を登録します。呼び出し元からテスト結果を記録済みの `State` を渡すと、その関数が今回の遷移先を選びます。[ルーティング関数の登録](../code/graph-semantics/main.go#L60) · [テスト後の分岐](../code/graph-semantics/main.go#L79)

`Routes["test"]` に登録された関数は `routeAfterTest(state, maxRepairs)` を呼び出します。`state` は渡される状態、`maxRepairs` は構成時に指定された修復回数の上限です。

```go
func routeAfterTest(state State, maxRepairs int) string {
	if state.Result.Passed {
		return "preview"
	}
	if state.RepairCount >= maxRepairs {
		return END
	}
	return "model"
}
```

LangGraphの用語で言えば、`write → test`のような事前に決められた経路の接続は普通のエッジであり、ルーティング関数が状態を読み取り次の接続を選ぶのは条件エッジです。[LangGraphのエッジ](https://docs.langchain.com/oss/python/langgraph/graph-api#edges)

## どのテスト結果をルーティング関数に渡すか

始めの「缺少 id」は、注文インターフェースのテストを実際に実行した後の出力です。構築器が `go test` すら起動できない場合でも、モデルが注文インターフェースを修正する必要がありますか？実際にテストを実行する Go 例では、`runGraph` のテストブランチが以下の順序で結果を取得し、次のステップを選択します。[runGraph のテストブランチ](../../01-agent-and-harness/code/control-flow/main.go#L146)

```go
result, err := tools.Test()
if err != nil {
	return state, trace, err
}
state.Result = result
next = afterTest(state, maxRepairs)
```

注文インターフェースのテストレポートに「缺少 id」と表示された場合、`tools.Test()`は出力を`result.Output`に送り、`result.Passed`を`false`に設定する。テストコマンドは実行され、結果が得られているため、ここでの`err`は`nil`である。`runGraph`はこの結果を状態に記録し、`afterTest`に判断を委ねる。別のケースでは、ビルダーが実行環境で`go`コマンドを見つけられない場合、`tools.Test()`は起動エラーを返す。`runGraph`は`if`内で直接返却し、パスは`test`で停止し、修正の機会は一切使われない。[テストツールはどのようにして結果とエラーを返すのか](../../01-agent-and-harness/code/control-flow/main.go#L47)

図例では、「缺少 id」テスト結果を事前に `State` に入れており、ルート判断の段階から始まります。使用された修正回数は 0で、上限 1よりも少ないため、`routeAfterTest(state, 1)` は `"model"` を返します。ビルダーはこの修正を記録する必要があります。制御流の例では、これは呼び出し側が担当します。`afterTest` でモデルを選択した後、`runGraph` は修正すべきファイルを読み出し、`state.RepairCount++` を実行します。[runGraph の修正準備方法](../../01-agent-and-harness/code/control-flow/main.go#L153)

## 修正回数と遷移先を 1 つの Command で返す

修正するかどうかを決める関数は、遷移先と新しい回数をまとめて呼び出し元に返すこともできます。Go の例ではそのために `Command` を定義します。`Goto` に遷移先を格納し、`Update` にはテストノードが返す部分更新と同じ型を使います。実験プログラム `demoRoute` は `decideAfterTest` を直接呼び出し、テスト結果を記録した `State` と修正回数の上限を渡して、`Command` を受け取ります。[Update のフィールド](05-state-and-update.md#state-replacement) · [decideAfterTest のソース](../code/graph-semantics/main.go#L94)

```go
type Command struct {
	Update Update
	Goto   string
}

func decideAfterTest(state State, maxRepairs int) Command {
	next := routeAfterTest(state, maxRepairs)
	if next != "model" {
		return Command{Goto: next}
	}
	repairCount := state.RepairCount + 1
	return Command{Update: Update{RepairCount: &repairCount}, Goto: next}
}
```

最初のテストが失敗した時、`next` は `model` となり、関数は `Update.RepairCount` に新しいカウント値 1 を入力します。この時、元の状態のカウントは依然として 0 です。以下の行は `demoRoute` から抜粋したもので、呼出し側がいつ状態に 1 を書き込むかを示しています。[demoRoute ソースコード](../code/graph-semantics/main.go#L205)

```go
state := State{Result: TestResult{Passed: false, Output: "缺少 id"}}
command := decideAfterTest(state, 1)
repairState := applyUpdate(state, command.Update)
fmt.Printf("开始修复：goto=%s，修复次数=%d\n", command.Goto, repairState.RepairCount)
```

```text
开始修复：goto=model，修复次数=1
```

`model` は `command.Goto` から、1 は `applyUpdate` が `repairState.RepairCount` に書き込んだ値です。これにより、ビルダーはモデルの修復を手配する前にこの試行を記録しています。実験プログラムはこれら二つの値を出力し、その後予め設定されたテスト結果を用いて二つの結果を比較します。[route 実験を実行](../code/graph-semantics/README.md#运行)

この呼び出しを以前の条件と一緒に見ることができます。`decideAfterTest` は先に `routeAfterTest` を呼び出し、次の名前を取得します。返される値が `model` の場合、`decideAfterTest` は新しい修正回数と行き先を `Command` に含めて `demoRoute` に返します。LangGraph のノードも `Command` を通じて状態更新と次の行き先を実行環境に送ることができます。[LangGraph の Command](https://docs.langchain.com/oss/python/langgraph/graph-api#update-and-goto)

## 同じ修正処理でもテストは成功することも失敗することもある

現在、`repairState`に戻ります。一度の修復の機会が使われたため、再テストすると二つの結果が得られるかもしれません。まず、テストが「缺少 id」と報告されると仮定します。実験はこの失敗の結果を`applyUpdate`に渡し、`decideAfterTest`が更新された状態を読み取るようにします。

```go
failed := TestResult{Passed: false, Output: "仍缺少 id"}
failedState := applyUpdate(repairState, Update{Result: &failed})
exhausted := decideAfterTest(failedState, 1)
```

`failedState.RepairCount` は既に 1 であり、`exhausted.Goto` はしたがって `END` です。同じ `repairState` から、修復後のインターフェースがテストに合格したと仮定します。

```go
passed := TestResult{Passed: true, Output: "ok"}
passedState := applyUpdate(repairState, Update{Result: &passed})
completed := decideAfterTest(passedState, 1)
```

この回の `completed.Goto` は `preview` であり、その後固定辺 `preview → END` を通ってタスクを終了できます。これら二つの結果と最初に修復を開始した決定を合わせると、いつ更新数が変更されるかがわかります。

| テスト後の状態（最大1回の修正） | `Command.Goto` | `Command.Update.RepairCount` | 使用後の修復回数 |
| ---------------------------- | -------------- | ------------------------ | ---------------- |
| 初回の失敗、0回の修正 | `model` | 新値1を指す | 1 |
| 修復後も依然として失敗し、1回修復した | `END` | `nil` | 1 |
| 修復後、承認されました。1回修復しました。 | `preview` | `nil` | 1 |

最初の行のみを修正する必要があります。後の2行では `Update.RepairCount` は省略され、呼び出し側は元の1を保持します。修正回数がすでに使い果たされていても、テストが通ったインターフェースではプレビューを生成できます。

## どちらの経路も END に達する。テストの成否はどう分かるか

テストが成功した行の次に見てみる。テストルーチンは `preview` を選択し、プレビューノードは注文フォームを生成し、その後は終了する。したがって、`firstGraph` は `preview → END` を固定辺として登録し、 `preview` に入るかどうかはテストルーチンが決定する。LangGraphの構築時に追加で固定辺 `test → preview` を登録した場合、テストが失敗すると、`Command` が `model` を選択しても、実行時には修正とプレビューを同時に実行される。[図中に登録された固定辺](../code/graph-semantics/main.go#L54) · [LangGraphにおける固定辺とCommandの説明](https://docs.langchain.com/oss/python/langgraph/graph-api#update-and-goto)

テストが成功した時、パスは `test → preview → END` です。プレビューノードから返される `Update` は `Reports` のみです。この更新を `passedState` に適用すると、フォームが報告リストに追加され、`Result.Passed` は依然として `true` になります。[プレビューノードからの更新](../code/graph-semantics/main.go#L156)

修正した後でも失敗した場合、パスは `test → END` です。`failedState.Result.Passed` は `false`、`Result.Output` には「idがまだ不足している」という情報が残っています。両方のパスは `END` で終了を表しています。呼出し側は、テストが成功したか失敗したか、失敗時には何が報告されたかを、最後に保存された `Result` から読み取ることができます。

注文フィールドと応答状態がそれぞれ2つのノードでチェックされる場合、各ノードは報告を1つずつ返す可能性があります。呼び出し側はどのようにして2つの報告を `Reports` に記録することができるのか？[次の記事](07-reducer-semantics.md)ではこれら2つのチェックについて説明します。
