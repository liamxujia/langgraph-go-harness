---
id: "super-step"
number: "08"
unit: "2"
unit_title: "グラフの実行をたどる"
title: "スーパーステップ：並列読み取り、更新の反映、次のラウンド"
author: "Liam Xu"
language: "ja"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-12-09"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# スーパーステップ：並列読み取り、更新の反映、次のラウンド

Go で構築する信頼性の高い Agent Harness · 記事 08 · [この単元の目次](README.md) · [中国語の原文](../zh/08-super-step.md)

ビルダーは、同じバージョンの注文インターフェースのフィールドチェックと応答状態チェックを行う準備ができています。これら二つの作業は互いの結果を必要とせず、同じ入力から始めることができます。テストが通過した後、点単フォームの下にこれら二つのチェックのレポートが表示されることを期待しています。このプレビューを生成するために、ビルダーはいつ `preview` にレポートを渡すべきでしょうか？

前回の報告がどのように追加されるかはすでに決定されていますが、今度は追加がいつ起こるかが決定されなければなりません。もし最初のチェックが戻った直後にStateを書き換えると、後から呼び出されるチェックは新しい報告を読み取る可能性があります。一方、すべての更新が集まってから統合すると、二つのチェックが読み取るのはこのラウンドの開始時の状態になります。実行順序のこの違いによって、ノードが利用できる情報が変わることになります。

## グラフの実行をラウンドに分ける

前に定義された `firstGraph` を見てみましょう。 `model → write → test` の流れで一度の生成、書き込み、テストを完了させるには3回のステップが必要です。テストが成功すると、4回目の実行で `preview` を生成し、その後 `END` に到達します。テストに失敗し、修正の機会がある場合は、4回目の実行で再び `model` に戻ります。[図定義とテストルート](04-from-rungraph-to-langgraph.md)

この記事の `demoRound` はチェックを開始し、二つのチェックがすべて通過した場合のみを実演します。第一ラウンドでは、注文フィールドのチェックと応答状態のチェックが行われます。両方で読み取られた `Reports` は空リストであり、それぞれ `Update.Reports` でレポートを一つずつ返します。ラウンド終了時に、`Reports` の Reducer を使用して二つのレポートをリストに追加します。

第二ラウンドは前回の `preview` ノードを使用します。それはマージされた `State.Reports` から検査レポートを読み取り、各レポートを注文フォームの下に表示します。

LangGraphはこのような実行ステップをSuper-stepと呼びます。同じSuper-step内のノードは並行して作業でき、このステップで生成される状態更新は次のステップに利用されます。底層の実行環境では、各ステップを実行する作業の選択、実行、状態更新の3段階に分けます。[LangGraph実行環境](https://docs.langchain.com/oss/python/langgraph/pregel)

![ルンチュウ Reports が空で、2つのチェックにそれぞれ1つの報告が返されました。ルン末の統合後、次のルンのプレビューはフォームの下に2つの報告が表示されます。](../assets/08-super-step.svg#ja)

_図 1　2つのチェックが最初のラウンドで入力を読み取り、実行中にラウンド終了時に統合更新されます。2回目の `preview` 読み取りでは統合結果がまとめられます._

この図は、状態が確認可能になるタイミングを示しています。フィールドのチェックが先に完了しても、返される報告書は同じラウンドの応答状態チェックの新しい入力にはなりません。もし応答状態チェックに実際にフィールドのチェック結果が必要な場合は、両者を順序立てて実行するステップとして結びつけるべきです。

## 2 つの関数がそれぞれ何を読み取ったかを確かめる

この違いを表示するために、実際の注文インターフェースのテストを行わずに、固定レポートを使用し続けます。State と Update は [第 05 篇の定義](05-state-and-update.md#state-replacement) に従います：前者の `Reports` は既存のレポートを保存し、後者の `Reports` は今回追加されたレポートのみを返します。各チェック関数は State を受け取り、Update を返すため、以下の関数型で表すことができます：

```go
type Check func(State) Update
```

対応する [`demoRound`](../code/graph-semantics/main.go)では、2つのチェックがまず自分が読んだレポートの数を出力し、その後それぞれ新しいレポートを1つずつ返します。`snapshot` はこの呼び出しで受け取った入力です：

```go
checkField := func(snapshot State) Update {
	fmt.Printf("字段检查：读到 %d 条报告\n", len(snapshot.Reports))
	return Update{Reports: []string{"订单字段检查：通过"}}
}
checkStatus := func(snapshot State) Update {
	fmt.Printf("响应状态检查：读到 %d 条报告\n", len(snapshot.Reports))
	return Update{Reports: []string{"响应状态检查：通过"}}
}
```

## goroutine を使って 2 つの検査を並行実行する

`checkField(state)`を直接呼び出す場合、呼び出し側はその戻り値が返されるのを待ってから次の行を実行する必要があります。Goでは `go`文によって **goroutine**を起動でき、関数を独立して実行させることができ、呼び出し側は次の処理を続けることができます。このように、`runRound`がフィールドチェックを開始した後、応答状態チェックを開始することができます。[Go言語規格の go文](https://go.dev/ref/spec#Go_statements)

`runRound(state, checkField, checkStatus)` は、同じラウンドに2つのチェック関数を割り当てます。`checks ...Check` はGoの可変引数記法で、0個または複数のチェック関数を渡すことができます。関数内では、`checks` は `[]Check` スライスであり、ループが各項目のチェックごとにgoroutineを開始します。

```go
func runRound(state State, checks ...Check) (State, []Update, error) {
	updates := make([]Update, len(checks))
	var wg sync.WaitGroup
	wg.Add(len(checks))
	for i, check := range checks {
		snapshot := state
		snapshot.Reports = append([]string(nil), state.Reports...)
		go func() {
			defer wg.Done()
			updates[i] = check(snapshot)
		}()
	}
	wg.Wait()
	next, err := applyRoundUpdates(state, updates)
	return next, updates, err
}
```

`runRound`は各チェックに対して、ルールの初期状態とそのレポートリストをコピーします。フィールドチェックから返される `Update` は `updates[0]` に、応答状態チェックから返されるものは `updates[1]` に書き込まれます。両方のチェックが終了した後、`wg.Wait()` が返され、`runRound` が `applyRoundUpdates` を呼び出してこれら二つの更新を統合します。[前の統合関数](07-reducer-semantics.md#merge-round-updates)

`demoRound` は `State{}` から始まり、2つのチェック関数を `runRound` に渡します：

```go
state := State{}
next, updates, err := runRound(state, checkField, checkStatus)
if err != nil {
	panic(err)
}
fmt.Printf("轮末：收集 %d 个 Update，合并后有 %d 条报告\n", len(updates), len(next.Reports))
```

この回の実験では、応答状態チェックで自分が読んだレポート数を先に出力します。[実行方法](../code/graph-semantics/README.md#运行)

```text
响应状态检查：读到 0 条报告
字段检查：读到 0 条报告
轮末：收集 2 个 Update，合并后有 2 条报告
```

`for range` はスライスインデックスに基づいてフィールドチェックを実行し、その後応答状態チェックを実行します。2つのgoroutineがそれぞれ実行され、後方の応答状態チェックが先に出力されることもあります。どちらが先に出力されても、2つのチェックは初期の0件のレポートを見ることになります。2つの更新が `next.Reports` に統合された後で、プログラムは「終了」の行を出力します。

## 新しい状態を次のラウンドに渡す

第一ラウンドで `next` を返した後、`demoRound` は再び `runRound` を呼び出し、`next` を `preview` に対応する Go 関数 `previewOrderForm` に渡す。この関数は各レポートを `<li>` として作成し、`Update.Reports` でフォームとリストが含まれた HTML を返す。[プレビュー関数のソースコード](../code/graph-semantics/main.go#L156)

```go
final, _, err := runRound(next, previewOrderForm)
if err != nil {
	panic(err)
}
fmt.Println(final.Reports[len(final.Reports)-1])
```

第二ラウンドの終了時、`final.Reports`の最初の二項目はまだチェックレポートであり、最後の一項目は新しく生成されたプレビューです。プログラムはこの最後の項目を出力します：

```html
<form action="/orders" method="post"><button name="product_id" value="americano">美式 18 元</button></form>
<ul><li>订单字段检查：通过</li><li>响应状态检查：通过</li></ul>
```

`runRound` を二回呼び出したとき、`demoRound` は直接そのラウンドのノードを指定しました。二回の状態と返された更新を一緒に見てみましょう：

| 実行ラウンド | このラウンドのノード | ノードが読んだ `Reports` | このラウンドで返還されたUpdate | 統合後の `Reports` | 次のラウンドのノード |
| -------- | ---------------------- | -------------------- | ----------------- | ------------------ | ---------- |
| 第1ラウンド | フィールドチェック、レスポンスステータスチェック | どちらも空のリストです | 各新規項目に一つずつ報告を追加する | 2つの検査報告書 | `preview` |
| 第二ラウンド | `preview` | 2つの検査報告書 | プレビューHTML | 2つの報告と1つのプレビュー | 無 |

## 各ノードが戻るたびに状態を更新するとどうなるか

対比すると、以下は異なる呼び出し方法です。`state` は同じ空状態であり、2つのチェック関数は以前の定義を使用しています：

```go
state = applyUpdate(state, checkField(state))
state = applyUpdate(state, checkStatus(state))
```

第一行が完了すると、`state.Reports`には1つのレポートが存在します。第二行で応答状態をチェックすると、読み取る数は1になります。両方の結果は最終的にリストに残る可能性がありますが、第二項目の入力は変わっています。

この書き方は、第2ステップが第1ステップの結果を必要とする順序的なプロセスに適しています。これを使って「同じラウンドで2つのノードが入力を読み取る」とシミュレートすると、規定に反します。対応するテストでは、2種類の呼び出しで各ノードが読み取った数を別々に記録し、`0、0`となり、順番に更新を適用すると`0、1`になります。最終的な報告の総数のみを比較すると、この違いは発見できません。

共有状態の読み書きにロックをかけても、最初のノードが返信すると状態が変更されるため、後続のノードは新しい報告を見ることがあります。ここでは2つのgoroutineがそれぞれ初期状態を読み取り、全て終了した後に更新を適用するため、2つのチェックで得られる入力は一致します。スナップショットには `State` のみが含まれます。チェックがディスクからコードを読み取る場合も、2つのチェックは同じバージョンのファイルを使用する必要があります。

## 統合に失敗するとプレビューは生成されない

2つのチェックでそれぞれレポートを提出し、`applyRoundUpdates` を使って2つのレポートを `Reports` に追加できます。2つの `Update` がそれぞれ `Result` を記述している場合、どちらも「通過」と記載しても、 `Result` は1回のみの書き込みを受け付けるため、衝突が発生します。

この時点で二つのチェックが完了しましたが、`runRound` から返される `next` はまだ初期状態のままで、二つの新しいレポートは記録されません。`demoRound` がエラーを受け取った後、`panic(err)` を実行し、全体的な実行は第一ラウンドの終わりに失敗して終了します。第二ラウンドの`preview`は起動されません。`END` は前の図で辺が指定した終点であり、エラーを合併しても`END`へ向かう辺は生成されません。

Python版LangGraphでは、同じ衝突により`graph.invoke(...)`が呼び出し側に`InvalidUpdateError`を投げる。呼び出し側が例外をキャプチャしても、この実行はラウンド終了時に停止する。この記事の2つのチェック関数はそれぞれ1つの`Reports`を返すだけで、ラウンド終了時に2つのレポートを状態に追加し、次のラウンドの`preview`読み込みに供する。[LangGraph同ラウンド書き込み衝突](https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CONCURRENT_GRAPH_UPDATE)

これら2回の実行でどのノードが使用されるかは、`demoRound` によって直接指定されます。実行時に図中のエッジに沿って次のノードを選択するためには、各エッジが指すノードが登録されている必要があります。次の記事では、このチェックを図のコンパイル段階で行います。「図の定義とコンパイル」

## サンプルコード

- [第 04–08 篇：図の定義、局所更新、ルーティング、マージと実行サイクル](../code/graph-semantics/README.md)
- [第 02–03 篇：実際のファイル書き込みとインターフェーステストのトレース](../../01-agent-and-harness/code/control-flow/README.md)
