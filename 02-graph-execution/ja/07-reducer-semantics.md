---
id: "reducer-semantics"
number: "07"
unit: "2"
unit_title: "グラフの実行をたどる"
title: "Reducer による状態のマージ：上書き、追加、競合"
author: "Liam Xu"
language: "ja"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-30"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Reducer による状態のマージ：上書き、追加、競合

Go で構築する信頼性の高い Agent Harness · 記事 07 · [この単元の目次](README.md) · [中国語の原文](../zh/07-reducer-semantics.md)

ビルダーが修正された注文インターフェースを再試験し、新しい結果が得られました。この時点で、State 内の `Result` には最新のテスト結果が保存され、以前の失敗結果は上書きされるべきです。同じインターフェースコードは、フィールドチェックと応答状態チェックも受けなければなりません。注文フォームのプレビューで二つの結果を見るためには、ビルダーは二つの報告を保持する必要があります。

フィールドチェックのレポートをリストに書き込んだ後、応答状態チェックのレポートでそれを上書きすると、最後の項目のみが表示されます。逆に、各テスト結果を追加しても、後ろのルートは直接 `Result.Passed` で最近のテストが成功したかどうかを判断することはできません。フィールドがどのような情報を保存するかによって、更新を受け取る方法が決まります。

## 結果の上書きからレポートの追記へ

前の実験では3つの状態が定義されています：`Result`は最新のテスト結果を、`RepairCount`は修復回数を、`Reports`は検査報告を保存します。ノードは `Update`を通じてこの回の結果を返します。タイプについては[State と Update](05-state-and-update.md#state-replacement)を参照してください。

`Result` については、一度の更新で完全な置換が行われます。例えば、旧値が `TestResult{Passed: false, Output: "缺少 id"}` であり、新値が `TestResult{Passed: true, Output: "ok"}` であれば、更新後、状態は後者のみが保持されます。これは「最近のテスト結果」の用途に合致します。

`Reports`については、古いリストを保持しつつ、今回追加された内容も加えることを望んでいます。第05篇の`applyUpdate`では、`append`を使ってこのルールが実装されています。受け取るフィールドの旧値と今回の更新、新しい値を計算する関数を、Reducerと呼びます。ルールを関係式に書くと、次のように読むことができます：

```text
覆盖：新测试结果 = 本次交回的测试结果
追加：新报告列表 = 已有报告列表 + 本次新增报告
```

LangGraphは状態内のキーに応じて Reducer を設定します；明示的な指定がない場合は上書きが行われます。そのため、リスト型のフィールドもタイプがリストであるだけで自動的に追加されるわけではなく、マージ方法を明確に宣言する必要があります。[LangGraph Reducer 説明](https://docs.langchain.com/oss/python/langgraph/graph-api#reducers)

`Reports` には既に「チェック開始」の記録があります。以下では2つの予設 `Update` を使って、注文フィールドのチェックと応答状態のチェックについてそれぞれレポートを作成します。

```go
state := State{Reports: []string{"开始检查"}}
updates := []Update{
	{Reports: []string{"订单字段检查：通过"}},
	{Reports: []string{"响应状态检查：通过"}},
}
```

## 2 つのノードが同じ単一値フィールドに書き込むとどうなるか

注文フィールドのチェックが通過したと仮定して、応答状態のチェックが失敗した。2つのノードがそれぞれの結論を `Result` に書き込む場合、どちらを保持すべきか？

単純に順番に上書きする場合、後ろに来る更新が最終値を決定する。しかし、リスト内の順序には「全てのインターフェースが通過するか」という規則は表現されていない。代入操作にロックをかけて、2つの書き込みが同時にメモリを変更するのを防ぐとしても、どの結論を採用すべきかは依然として明確ではない。

これは、同じテストノードが修正前と修正後で一度ずつ書くという状況とは異なります。後者は2回の実行サイクルにわたって起こり、その後方の実行は実際に更新されたテストを表します。前者の2つの結果は同じ作業群に属しており、「後方のサイクルが前方のサイクルより新しい」という関係はありません。ここでは、一緒に収集され、一緒に統合される作業を「1回の実行」と呼びます。次の記事では、実行時においてそれをどのように分割するかを説明します。

LangGraphでは、フィールドにReducerが指定されていない場合、2つのノードが同じラウンドでこのフィールドを更新すると、`INVALID_CONCURRENT_GRAPH_UPDATE`が発生します。[LangGraph同ラウンド更新の衝突](https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CONCURRENT_GRAPH_UPDATE)

Goの例では、`Result`と`RepairCount`が各ラウンドで最大1つずつの更新を受け取るようにしています。2つのチェックのレポートはフィールドごとに保存でき、この例ではそれらを別々に同じ`Reports`リストに追加する方法を選択しています。

自動集計する場合、各レポートには `Name` でチェック名を、 `Passed` で通過したかどうかを記録する。注文フィールドのチェックと応答状態のチェックが両方とも通過した場合にのみ、全体的に通過とみなされる。

<a id="merge-round-updates"></a>

## 1 ラウンドの更新をどう統合するか

Goの例では `applyRoundUpdates` が定義されており、現在のラウンドで各ノードが返した `Update` をラウンドの初めの `State` のコピー `next` に適用します。マージが成功した場合、この関数は `next` を返します。もし2つのノードが `Result` を書いたり `RepairCount` を書いたりする場合、元の状態とエラーを返します。[マージ関数のソースコード](../code/graph-semantics/main.go#L112)

```go
func applyRoundUpdates(state State, updates []Update) (State, error) {
	next := state
	next.Reports = append([]string(nil), state.Reports...)
	resultWritten, repairCountWritten := false, false
	for _, update := range updates {
		if update.Result != nil {
			if resultWritten {
				return state, errors.New("同一轮有多个节点写入 Result")
			}
			next.Result = *update.Result
			resultWritten = true
		}
		if update.RepairCount != nil {
			if repairCountWritten {
				return state, errors.New("同一轮有多个节点写入 RepairCount")
			}
			next.RepairCount = *update.RepairCount
			repairCountWritten = true
		}
		next.Reports = append(next.Reports, update.Reports...)
	}
	return next, nil
}
```

2つのブール変数は、現在のラウンドで対応するフィールドの書き込みが行われたかを記録します。これらは各呼び出しの開始時に `false` となり、次のラウンドで同じフィールドを更新することを妨げません。たとえ今回のラウンドで第二ノードが返す値が第一ノードのものと完全に同じであっても、この例では二度目の書き込みは拒否されます。ルールは値が異なるかどうかではなく、書き込み数をチェックします。

実験関数 `demoReducer` は、事前に準備した `state` と2つのレポートの更新を `applyRoundUpdates` に渡します。マージが成功した後、それは `next.Reports` を出力します。[サンプルコード](../code/graph-semantics/main.go#L225)

```go
next, err := applyRoundUpdates(state, updates)
if err != nil {
	panic(err)
}
fmt.Printf("合并：%s\n", strings.Join(next.Reports, " | "))
```

初期の「開始チェック」はリストの最初の項目に残り、2つの更新が順番に後ろに追加されるため、出力結果は次のようになります：

```text
合并：开始检查 | 订单字段检查：通过 | 响应状态检查：通过
```

2つの`Result`の更新を準備してください。実験では`A`と`B`という文字でそれらを区別します；ここでは2つのテストの具体的な結果は気にせず、1つのフィールドに同時に書き込むと何が起こるかを観察します。以下の呼び出しでは、最初は「開始チェック」のみの`state`が渡されます：

```go
a, b := TestResult{Output: "A"}, TestResult{Output: "B"}
_, err = applyRoundUpdates(state, []Update{{Result: &a}, {Result: &b}})
fmt.Printf("冲突：%v\n", err)
```

`applyRoundUpdates` は `a` を `next.Result` に書き込み、`resultWritten` を `true` に設定します。`b` を処理する際、このラウンドで既に `Result` が書き込まれていることを発見し、元の状態とエラーを返します。`demoReducer` はこのエラーを `err` として受け取り、表示します。

```text
冲突：同一轮有多个节点写入 Result
```

## 追記する順序によって結果のリストが変わる

Go実験では、`updates[0]`は注文フィールドのレポート、`updates[1]`は応答状態のレポートです。`applyRoundUpdates`はスライスを最初から最後まで走査し、レポートを読み取るたびにリストの末尾に追加します。2回目の呼び出しでは`[]Update{updates[1], updates[0]}`が渡されるため、今回はまず応答状態のレポートを追加します。[2つの更新を交換するコード](../code/graph-semantics/main.go#L236)

```text
交换更新顺序：开始检查 | 响应状态检查：通过 | 订单字段检查：通过
```

構図時に、注文フィールドのチェックノードには `a_fields` と名付け、応答状態のチェックノードには `z_status` と名付け、同じ出発点からそれぞれ接続します。LangGraph はこのタスクを準備する際に、トリガー方式とノード名に基づいて各チェックに対して**タスクパス**を生成します。両方のチェックが完了すると、実行時にこれら二つのパスに従って更新が行われます。二つのノードは固定エッジでトリガーされるため、パスにはノード名のみ異なるので、辞書順に `a_fields` のレポートを先に追加します。[実行時にタスクパスが生成される位置](https://github.com/langchain-ai/langgraph/blob/1.3.0/libs/langgraph/langgraph/pregel/_algo.py#L461) · [ラウンド終了時の更新位置](https://github.com/langchain-ai/langgraph/blob/1.3.0/libs/langgraph/langgraph/pregel/_algo.py#L241)

同じ図上で2つのノードの完了順序を変更するのみで、2つのレポートの順序は変わりません。ノード名を `z_fields` と `a_status` に変更し、依然として応答状態のチェックを先に実行させ、今回は応答状態のレポートが前に表示されます。LangGraphの公開インターフェースでは、ノード名順に並んでいる並行更新を保証しません。ページが注文フィールドのレポートを常に先に表示することを要求する場合、ビルダーは表示時にこの順序を明確に指定すべきです。[LangGraph 並行分岐と結果順序](https://docs.langchain.com/oss/python/langgraph/graph-api-control-flow#run-graph-nodes-in-parallel)

## 空のリストや重複したレポートを追加するとどうなるか

既存の3つのレポートの同じ状態から、実験では2回 `applyUpdate` を呼び出しました。1回は空リストを渡し、もう1回は既に収集された注文フィールドのチェックレポートを渡しました。[2回の呼び出しのソースコード](../code/graph-semantics/main.go#L241)

```text
追加空列表后 3 条；重复追加字段报告后 4 条
```

二回の呼び出しでも元の三つのレポートが保持されました。二回目の呼び出し後、「注文フィールドのチェック：通過」が二回表示されました。これは `append` が一つ一つ追加するためで、レポートの内容が完全に同じであってもです。

現在、2つのチェックのレポートは定められた通りに統合でき、単一値フィールドの衝突も明示的に失敗する。しかし、第2のチェックが実行される際、第1のチェックで返されたレポートが見えていたはずだろうか？[次の記事](08-super-step.md)では、ノードが入力を読み込み、更新を収集し、次の状態を生成する順序を、一連の完全なサイクルを通じて説明する。

[補足 README：カバー、追加、衝突実験](../code/graph-semantics/README.md#运行)には、レポートの統合、順序の交換、空の更新、重複の追加の実行出力が記載されています。
