---
id: "state-node-and-edge"
number: "04"
unit: "2"
unit_title: "グラフの実行をたどる"
title: "固定フローからグラフ定義へ：ノード、状態、接続を分ける"
author: "Liam Xu"
language: "ja"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-11-29"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# 固定フローからグラフ定義へ：ノード、状態、接続を分ける

Go で構築する信頼性の高い Agent Harness · 記事 04 · [この単元の目次](README.md) · [中国語の原文](../zh/04-from-rungraph-to-langgraph.md)

ビルダーが注文を変更するインターフェースを構築する際、まず要件をシミュレーションモデルに渡します。モデルは要求を返し、その中には対象ファイルのパスと書き込むコードが含まれます。ビルダーはその要求をファイルツールに渡し、書き込みが成功した後にテストを実行します。テストが成功すると、タスクは終了します。テストに失敗した場合でも、修正回数がまだ残っている間は、ビルダーは新たに書き込んだコードを元に戻し、それをテストの失敗出力と共にモデルに返します。前の例では同じスケジューラーを使って二つの状況を試しました。モデルが初回で正しいコードを返した場合、一度のテストで成功します。モデルが `staff.html` を変更する要求を出したとき、ファイルツールは書き込みを拒否し、プログラムはこのステップで停止します。

これらの経路を制御しているのは `runGraph` 内の `switch` です。テストに成功したらプレビューを生成するには、その処理を追加し、成功時の遷移先も変える必要があります。まずプレビューに進み、それからタスクを終了します。今は、各ステップの処理、ステップ同士のつながり、今回の実行データがすべて 1 つの関数に収まっています。

この記事では、この流れを Go の構造体 `GraphDefinition` で表します。モデルの呼び出し、ファイルへの書き込み、テストをそれぞれノードにします。グラフには各ノードの名前と関数を登録し、2 本の固定エッジで順につなぎます。テスト後の経路は、ルーティング関数がテスト結果と修正回数から選びます。`runGraph` は呼び出されるたびに新しい `State` を作り、そのタスクのテスト結果と修正回数を記録します。さらにプレビューをグラフに加え、テストに成功したら注文フォームを確認できるようにします。

## モデルの呼び出しからファイルへの書き込みまで

モデルが返すコードはどのようにしてファイルツールに届くのか？まず前のセクションの `runGraph` を見てみる。呼び出し側はモデル関数、ファイル、テストツール、そして最大で修正可能な回数を渡す。関数が終了すると、このタスクの状態と通ったパスを呼び出し側に戻す。途中でエラーが発生した場合、呼び出し側はエラーの原因も受け取ることができる。[完全な関数](../../01-agent-and-harness/code/control-flow/main.go#L128) · [第02–03編の実例を実行する](../../01-agent-and-harness/code/control-flow/README.md#运行与结果)

`runGraph` は `state` を使用して次のステップに必要なデータを保存し、`next` を使って次のループがどのブレンチに進むかを決定します。各ループの開始時に、プログラムはまず `next` をパス記録 `trace` に追加し、その後 `switch` に入ります。最初のループでは、`next` の値は `StepModel` です。以下はモデルの呼び出しとファイルの書き込みの二つのブレンチを抜き出しました。

```go
case StepModel:
	state.Request = model(state.Input)
	next = StepWrite
case StepWrite:
	if err := tools.Write(state.Request); err != nil {
		return state, trace, err
	}
	next = StepTest
```

第一行の値設定で、モデルが返す書き込み要求を `state.Request` に保存します。次の行では `next` を `StepWrite` に変更します。次のループで、プログラムは書き込みブレークに入り、ファイルツールが先ほどの要求からファイルパスとコードを読み取ることができます。もしツールが書き込みを拒否した場合、`runGraph` は直接ブレークから戻ります。書き込みが成功した場合のみ、プログラムは `next = StepTest` を実行します。

これら2つのブランチを図に描き、モデルの呼び出しとファイルの作成が2つのノードであり、`next = StepWrite`は `model`から `write`へ向かう1本のエッジに対応します。最初のコード生成にはこのエッジを通り、後でのコード修正にもこのエッジを通りますので、図では一度だけ定義するだけでよいです。今回 `order.go`に書き込むコードのバージョンが何かについては、書き込みノードを現在の `state.Request`から読み取ることができます。[ビルダーの State](../../01-agent-and-harness/code/control-flow/main.go#L90)

テストブランチに到達したら、次にこのテストの結果を見る必要があります。`runGraph` はまず結果を `state.Result` に記録し、その後 `afterTest` を呼び出します。テストが成功した場合、タスクは終了します。テストに失敗した場合は、修正回数が使い果たされたかどうかを確認して、モデルに戻って修正を続けるか、失敗で終了するかを決定します。[テストブランチのソースコード](../../01-agent-and-harness/code/control-flow/main.go#L146)

## Go でノードと接続を登録する

次に、Go言語の構造体 `GraphDefinition` を使用して、`runGraph` で見たプロセスを説明します。図ではノード名と対応する関数を表で保存しています。表内の関数は同じシグネチャを持ち、現在の状態 `State` を受け取り、`Update` を通じてこのステップによって生じる変化を返します。ここでは簡略化された `State` が使用されており、テスト結果、修正回数、ノードレポートが含まれています。[State と Update の定義](../code/graph-semantics/main.go#L18)

```go
const (
	START = "START"
	END   = "END"
)

type EdgeSpec struct {
	From string
	To   string
}

type Node func(State) Update
type Route func(State) string

type GraphDefinition struct {
	Nodes  map[string]Node
	Edges  []EdgeSpec
	Routes map[string]Route
}
```

`Nodes` により、`"write"` という名前で書き込みノードの関数を探すことができます。`Edges` 内の固定エッジには二つの名前が必要で、`From` は起点、`To` は終点です。テストでは結果に応じて次のノードを選択するため、その名前とルーティング関数を `Routes` に入れます。ルーティング関数は現在の状態を受け取り、次の名前を返します。

`model → write` を例にとると、`Edges` に書く際に、両端の `model` と `write` は `Nodes` 内で対応する関数を見つけることが必要です。`START` と `END` は例外です。前者は出発点としてのみ使用され、後者は終点としてのみ使用され、どちらも関数を登録する必要はありません。ルーティングをテストして返される名前もこの規則に従い、既に登録された作業ノードや `END` を指すことができます。

これら3つのフィールドがあれば、ビルダーによる注文インターフェースのプロセスを記述できます。今回は、注文フォームのプレビューを生成するノードも追加します。下の `firstGraph` は4つのノード関数と修正回数の上限を受け取り、その図の定義を返します。[firstGraph ソースコード](../code/graph-semantics/main.go#L49)

```go
func firstGraph(model, write, test, preview Node, maxRepairs int) GraphDefinition {
	return GraphDefinition{
		Nodes: map[string]Node{
			"model": model, "write": write, "test": test, "preview": preview,
		},
		Edges: []EdgeSpec{
			{From: START, To: "model"},
			{From: "model", To: "write"},
			{From: "write", To: "test"},
			{From: "preview", To: END},
		},
		Routes: map[string]Route{
			"test": func(state State) string { return routeAfterTest(state, maxRepairs) },
		},
	}
}
```

前の3つの固定辺に沿って、`START` から順に `model`、`write`、そして `test` へ進む。`test` に到達すると、ルーティング関数はまず `state.Result.Passed` を確認する。テストが通過したら `preview` に戻り、プレビューが生成された後、4番目の固定辺が `preview` から `END` へ向かう。テストに失敗した場合は、修正の機会がなくなると直接 `END` に戻り、まだ機会がある場合は `model` に戻る。したがって、最後の修正がテストを通過した場合でもプレビューが生成される。[ルーティング関数のソースコード](../code/graph-semantics/main.go#L79)

`Nodes["preview"]` に対応する関数は、注文フォームの HTML を返します。フォームには「アメリカ風 18 元」ボタンがあり、前のセクションで使用された注文インターフェースとフィールド名を使用しています。ボタンをクリックすると、ブラウザは `/orders` に `product_id=americano` を送信します。[プレビューノードのソースコード](../code/graph-semantics/main.go#L156)

例示プログラムはまずシミュレーションモデルノードを呼び出し、ノードレポートと図中の固定エッジを出力した後、3つの状態をテストルーティングに渡します。ルーティングが `preview` を選択した場合のみ、プログラムはその名前に基づくノード関数を呼び出し、それを呼び出して返されるフォームを出力します。モデル、書き込み、テストは依然としてシミュレーションノードを使用し、ここでは固定のテスト結果を通じて3つの動きを観察します。[例示ソースコード](../code/graph-semantics/main.go#L168) · [この記事を実行する `graph` 例示](../code/graph-semantics/README.md#运行)

```text
节点 model：模拟模型调用
START -> model
model -> write
write -> test
preview -> END
test 失败，修复 0 次 -> model
test 失败，修复 1 次 -> END
test 通过 -> preview
<form action="/orders" method="post"><button name="product_id" value="americano">美式 18 元</button></form>
```

テストに合格した行の後にフォームが付け加えられています。図中の2つの経路は最終的に `END` に到達し、合格かどうかは `state.Result.Passed` に記録されます。[LangGraph の入り口と終点](https://docs.langchain.com/oss/python/langgraph/graph-api#end-node)

![STARTから順に model、write、testに入る。テストが成功した場合は先に previewへ、その後 ENDへ。失敗し修復回数が使い果たされた場合は直接ENDへ。また、修復可能な時は右側の回り道を通ってmodelに戻ることもできる](../assets/04-first-graph.svg#ja)

_図1　モデルの呼び出し、ファイルの書き込み、テストはそれぞれ1つのボックスに分かれています。菱形内のルーティング関数は、テスト結果と修正回数に基づいて、プレビュー、修正、または終了を選択します。_

ルーティング関数では `preview` を選択し、まずこのテストの成功結果を読み取る必要があります。注文インターフェースが一度修正されたと仮定すると、テストノードは状態の `Result` を失敗から成功に変更する必要があり、`RepairCount` は依然として 1 であるべきです。テストノードはどのようにして新しいテスト結果を返すのでしょうか？次の記事ではこの更新を通じて `Update` の機能を説明します。[第 05 篇](05-state-and-update.md)
