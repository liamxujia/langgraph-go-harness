---
id: "state-and-update"
number: "05"
unit: "2"
unit_title: "グラフの実行をたどる"
title: "ノードは State を読み、今回の変更だけを Update で返す"
author: "Liam Xu"
language: "ja"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-30"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# ノードは State を読み、今回の変更だけを Update で返す

Go で構築する信頼性の高い Agent Harness · 記事 05 · [この単元の目次](README.md) · [中国語の原文](../zh/05-state-and-update.md)

注文インターフェースが一度修正された後、ビルダーで再びテストを実行し、合格した結果が得られました。この時、状態には `RepairCount=1` が記録されていますが、最新のテスト出力には修正前の失敗情報が残っています。テスト手順では、古い結果を新しい結果に置き換えて、後続の判断がインターフェースが通過したことを知るようにする必要があります。

ビルダーの [`runGraph`](../../01-agent-and-harness/code/control-flow/main.go#L128) は `state.Result = result` でこの通過したテスト結果を保存し、修復回数 `state.RepairCount` は依然として 1 です。今度はテストステップを独立したノードに抽出しましたが、ノードが何を返すべきかで、呼び出し側が `Result` のみを更新できるようにするにはどうすればよいでしょうか？

<a id="state-replacement"></a>

## 状態全体を返すと何が失われるか

更新プロセスを集中的に観察するために、まず元のStateからテスト結果と修正回数を残し、検査レポートを保存するリストを追加します。モデルの入力やファイルの要求は、前の完全なビルドエンジンで行われていますが、この実験ではそれらは必要ありません。

```go
type TestResult struct {
	Passed bool
	Output string
}

type State struct {
	Result      TestResult
	RepairCount int
	Reports     []string
}
```

テストノードが `State{Result: result}` を返したとします。呼び出し側がこの戻り値で古い State を置き換えると、 `RepairCount` は Go 言語の `int` のゼロ値 0 になり、既存の `Reports` も失われます。ノードは本来テスト結果のみを更新したいだけなのに、処理していないデータまで上書きしてしまいます。

ノードが入力状態全体をコピーしてから変更することで、この例のような見落としも防げます。しかし、2つのノードが同じ古い状態から出発し、それぞれ完全なコピーを返す場合、呼び出し側はどのフィールドが新しい結果であり、どのフィールドが単にノードが持ち帰った旧値であるかを判断する必要があります。すべてのフィールドを返すことで、実際に何が変更されたのかが明確に伝わりません。

したがって、ノードから得られる戻り値には、Updateという型を個別に定義します。これは「更新」を意味します。

```go
type Update struct {
	Result      *TestResult
	RepairCount *int
	Reports     []string
}
```

`State.Result` は現在のテスト結果を保存します。`Update.Result` は `TestResult` へのポインタです。Go言語では、ポインタのゼロ値は `nil` で、何も指すことがないことを意味します。ノードが返す `Update` で `Result` を省略した場合、このポインタは `nil` となり、呼び出し側は元のテスト結果を保持します。ポインタが新しいテスト結果を指す場合、呼び出し側はその結果で古い結果を置き換えます。

`Update.RepairCount` に `*int` を使用するのは、0自体も有効な修復回数であるからです。現在1回修復が行われていると仮定し、ノードが `Update{}` を返す際、`RepairCount` が `nil` の場合、呼び出し側は元の1を保持します。もしノードがカウントを0にしたい場合は、`zero := 0` を書き、その後 `Update{RepairCount: &zero}` を返すことができます。このときポインタは変数 `zero` を指し、呼び出し側はその値0を読み取り、次の状態に書き込みます。

`Reports` は一時的に別のルールを採用しています。これには今回追加された報告が含まれ、呼び出し側はそれらを元のリストの後ろに追加します。したがって、空のリストは新しい報告がないことを意味し、リストを空にする操作は別途定義する必要があります。後の Reducer 専門記事では、フィールドがなぜ異なるルールが必要かについて詳しく説明します。

## テスト結果を呼び出し元にどう返すか

ビルダーは [`runTests`](../../01-agent-and-harness/code/control-flow/main.go#L47) を呼び出して `go test` を実行し、オーダーインターフェースのテスト結果を得る。以下の実験では `passed` という通過結果を直接与え、ノードが `Update{Result: &passed}` のみを返す場合、状態はどのように変化するかを確認する。

[`demoUpdate`](../code/graph-semantics/main.go#L194) は元の状態とこの更新を `applyUpdate` に渡し、次の状態 `after` を得る。その後、実験は同じ `after` から始め、`RepairCount` を省略した結果と、それを 0 に設定した結果を比較する。

```go
func demoUpdate() {
	before := State{Result: TestResult{Passed: false, Output: "缺少 id"}, RepairCount: 1}
	passed := TestResult{Passed: true, Output: "ok"}
	after := applyUpdate(before, Update{Result: &passed})
	fmt.Printf("更新：原结果=%q，新结果=%q，修复次数=%d\n", before.Result.Output, after.Result.Output, after.RepairCount)
	unchanged := applyUpdate(after, Update{})
	zero := 0
	reset := applyUpdate(after, Update{RepairCount: &zero})
	fmt.Printf("省略 RepairCount：%d；显式写入 0：%d\n", unchanged.RepairCount, reset.RepairCount)
}
```

実行後に得られる結果は：

```text
更新：原结果="缺少 id"，新结果="ok"，修复次数=1
省略 RepairCount：1；显式写入 0：0
```

`before` は古い失敗出力を保持し続け、`after` のテスト結果は成功しています。二つの状態の `RepairCount` は 1 で、この Update では変更されていません。二行目では `*int` を選択した理由が確認されます。`RepairCount` を省略すると、呼び出し側は元の 1 を保持します。`&zero` を渡すと、呼び出し側はノードが明確に指定した 0 を読み取り、修復回数を 0 に設定します。

`Result` もこの規約に従います。ノードが `&TestResult{Passed: false}` として返されると、このテストは失敗したことを意味します。呼び出し側は全体の `TestResult` を置き換えるため、新しい結果の `Passed` は `false` となり、省略された `Output` は空文字列になり、元の出力も同様に置き換えられます。

LangGraphノードも局所更新を返すことで結果を返しますが、毎回全体の状態を返す必要はありません。そのディクショナル更新は「このキーが含まれるかどうか」で省略することができます。私たちのGo構造体では選択可能なフィールドを使って同じ種類の違いを表現します。[LangGraph状態更新例](https://docs.langchain.com/oss/python/langgraph/use-graph-api)

## 呼び出し元が更新を適用する

以下で `applyUpdate` を実行します。これは元の状態と更新情報を受け取り、更新後の状態を返します：

```go
func applyUpdate(state State, update Update) State {
	next := state
	next.Reports = append([]string(nil), state.Reports...)
	if update.Result != nil {
		next.Result = *update.Result
	}
	if update.RepairCount != nil {
		next.RepairCount = *update.RepairCount
	}
	next.Reports = append(next.Reports, update.Reports...)
	return next
}
```

`next := state` 既に存在するフィールドをコピーします。その後、実際に発生した更新のみを処理します：`Result` に値がある場合はテスト結果を置き換え、`RepairCount` に値がある場合はカウントを置き換えます。最後に、このレポートを `next.Reports` に追加し、次の状態を返します。

構造体をコピーした後、なぜ `Reports` を別途コピーする必要があるのか？それは Go 言語のスライスが下層の配列への参照を保持しているからです。スライスを直接コピーすると、2つのスライスが同じ配列を使用する可能性があります。一方のスライスで要素を変更すると、もう一方でも変化が見えることがあります。`append([]string(nil), state.Reports...)` は既存の要素に独立した記憶を提供し、新しい状態を生成する過程で古い報告を変更しないようにします。[Go スライスと下層配列](https://go.dev/blog/slices-intro)

このコピー方法は現在のタイプに対応しています：リスト要素は文字列であり、その他のフィールドも値です。今後 Stateに map、ポインタ、または可変データを含むネストされた構造を追加する際には、そのデータが共有されているかどうかを確認する必要があります。単に `next := state` と書くだけでは、任意の構造の深いコピーは得られません。

テストノードと後続のルーティング関数は、このタスクの状態を必要とします。テストノードが `State` を受け取ると、 `Result` には前回の失敗が記録されます。再テストが成功すると、ノードは `Update{Result: &passed}` を返します。呼び出し側は `applyUpdate` を使ってこの結果を次の状態に書き込み、その後ルーティング関数に渡します。こうすることで、ルーティング関数が読む `Result.Passed` は `true` となり、プレビューステップに進むことができます。

注文フィールドのチェックと応答状態のチェックを二つのノードに分けると、呼び出し側は二つの `Update` を受け取ることになります。二つのノードはそれぞれチェックレポートを返すため、呼び出し側はこれら二つを `Reports` に追加することができます。もし二つのノードが同じラウンドで `Result` の置換を要求した場合、呼び出し側は更新前に衝突を発見することができます。後でどのレポートがどのチェックから来たかを調べる必要があるときは、更新を受け取った時にノード名とその `Update` を記録しておけば、出所を確認できます。

テストノードでは `Update` で `Result` を入力するだけで、呼び出し側はテスト結果のみを置き換えます。修復回数 `RepairCount` は依然として 1 であり、`Reports` に既存のチェックレポートも保持されます。次に、テストが失敗した場合にはどのノードに進むかを決定し、修復を開始する前に回数を更新します。[次ページ](06-edges-and-command.md)では、後続の選択と状態の変更を同じ実行中に行い、Edge と Command の役割を比較します。

[付随のREADME：StateとUpdate実験](../code/graph-semantics/README.md#运行)には、実行コマンドと入力の保持、ゼロ値更新のチェック方法が記載されています。
