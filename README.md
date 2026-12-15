# Learn by Doing

[English](#en) · [简体中文](#zh) · [Русский](#ru) · [Deutsch](#de) · [日本語](#ja) · [Français](#fr) · [Español](#es) · [Italiano](#it)

<a id="en"></a>
## Building a Reliable Agent Harness in Go

This series uses Go to build an AI application builder that generates and maintains a coffee-ordering app. The first unit connects file writing, testing, and repair; the second follows the same example through a graph execution.

- [Unit 01 · How an Agent Harness Runs a Task](01-agent-and-harness/en/README.md) — Articles 01–03
- [Unit 02 · Following a Graph Execution](02-graph-execution/en/README.md) — Articles 04–08

All eight articles are available in eight languages. The author has reviewed the Simplified Chinese edition; the other editions are drafts awaiting review. All editions share the same Go examples and use figures labelled in the language of the article.

Copyright © 2026 Liam Xu. [Content rights](LICENSE-CONTENT.md) · [Code license: Apache 2.0](01-agent-and-harness/code/LICENSE)

<a id="zh"></a>
## 用 Go 语言构建可靠的 Agent Harness

本系列使用 Go 语言构建一个 Agent Harness，让它接收开发需求，调用模型和工具，逐步生成并维护一款咖啡点单应用。构建过程中，Harness 将模型生成的代码交给文件工具写入项目，再运行测试。如果测试失败，Harness 会把失败结果交回模型，让模型生成修改后的代码。我们会参考 LangGraph 的设计，逐步实现图执行、状态传递和任务恢复等机制，让 Agent 能够完成多步骤的开发任务。

- [单元 01 · 先看到 Agent 与 Harness 的全貌](01-agent-and-harness/zh/README.md) — 第 01–03 篇
- [单元 02 · 读懂一次图执行](02-graph-execution/zh/README.md) — 第 04–08 篇

前两个单元的 8 篇文章均有 8 种语言版本。简体中文已经作者校对，其余版本为待校对稿。配图使用正文的语言，各版本共用同一套 Go 示例。

Copyright © 2026 Liam Xu. [正文版权](LICENSE-CONTENT.md) · [代码许可：Apache 2.0](01-agent-and-harness/code/LICENSE)

<a id="ru"></a>
## Создаём надёжный Agent Harness на Go

В этой серии мы на Go создаём AI-конструктор, который разрабатывает и поддерживает приложение для заказа кофе. В первом разделе мы связываем запись файлов, тестирование и исправление ошибок; во втором прослеживаем выполнение того же примера в графе.

- [Раздел 01 · Как Agent Harness выполняет задачу](01-agent-and-harness/ru/README.md) — статьи 01–03
- [Раздел 02 · Как выполняется граф](02-graph-execution/ru/README.md) — статьи 04–08

Все восемь статей доступны на восьми языках. Автор вычитал версию на упрощённом китайском; остальные версии — черновики, ожидающие проверки. Во всех версиях используются общие примеры на Go и иллюстрации на языке статьи.

Copyright © 2026 Liam Xu. [Права на материалы](LICENSE-CONTENT.md) · [Лицензия кода: Apache 2.0](01-agent-and-harness/code/LICENSE)

<a id="de"></a>
## Einen zuverlässigen Agent Harness in Go entwickeln

In dieser Reihe entwickeln wir mit Go einen KI-Anwendungsentwickler, der eine Kaffee-Bestell-App erstellt und weiterentwickelt. Die erste Einheit verbindet das Schreiben von Dateien, Tests und Fehlerkorrekturen; die zweite verfolgt dasselbe Beispiel bei der Ausführung eines Graphen.

- [Einheit 01 · Wie ein Agent Harness eine Aufgabe ausführt](01-agent-and-harness/de/README.md) — Artikel 01–03
- [Einheit 02 · Einen Graphdurchlauf nachvollziehen](02-graph-execution/de/README.md) — Artikel 04–08

Alle acht Artikel sind in acht Sprachen verfügbar. Die vereinfachte chinesische Fassung wurde vom Autor durchgesehen; die übrigen Fassungen sind Entwürfe und warten auf ihre Durchsicht. Alle Fassungen verwenden dieselben Go-Beispiele und Abbildungen in der jeweiligen Artikelsprache.

Copyright © 2026 Liam Xu. [Rechte an den Inhalten](LICENSE-CONTENT.md) · [Code-Lizenz: Apache 2.0](01-agent-and-harness/code/LICENSE)

<a id="ja"></a>
## Go で構築する信頼性の高い Agent Harness

このシリーズでは、コーヒー注文アプリを生成し、継続的に保守する AI アプリケーションビルダーを Go で実装します。第 1 単元ではファイルの書き込み、テスト、修正をつなぎ、第 2 単元では同じ例を使ってグラフの実行をたどります。

- [単元 01 · Agent Harness がタスクを実行する仕組み](01-agent-and-harness/ja/README.md) — 記事 01〜03
- [単元 02 · グラフの実行をたどる](02-graph-execution/ja/README.md) — 記事 04〜08

8 本の記事はすべて 8 言語で読めます。簡体字中国語版は著者による校正を終えており、その他の言語版は校正待ちの草稿です。すべての言語版で同じ Go のサンプルを使い、図のラベルは記事の言語に合わせています。

Copyright © 2026 Liam Xu. [本文の著作権](LICENSE-CONTENT.md) · [コードのライセンス：Apache 2.0](01-agent-and-harness/code/LICENSE)

<a id="fr"></a>
## Construire un Agent Harness fiable en Go

Cette série utilise Go pour construire un créateur d'applications IA qui génère et maintient une application de commande de café. La première unité relie l'écriture de fichiers, les tests et la correction ; la deuxième suit le même exemple lors de l'exécution d'un graphe.

- [Unité 01 · Comment un Agent Harness exécute une tâche](01-agent-and-harness/fr/README.md) — articles 01–03
- [Unité 02 · Suivre l'exécution d'un graphe](02-graph-execution/fr/README.md) — articles 04–08

Les huit articles sont disponibles en huit langues. L'auteur a relu la version en chinois simplifié ; les autres versions sont des brouillons en attente de relecture. Toutes les versions partagent les mêmes exemples Go et utilisent des illustrations dans la langue de l'article.

Copyright © 2026 Liam Xu. [Droits sur les contenus](LICENSE-CONTENT.md) · [Licence du code : Apache 2.0](01-agent-and-harness/code/LICENSE)

<a id="es"></a>
## Cómo construir un Agent Harness fiable en Go

Esta serie utiliza Go para construir un creador de aplicaciones con IA que genera y mantiene una aplicación de pedidos de café. La primera unidad conecta la escritura de archivos, las pruebas y la reparación; la segunda sigue el mismo ejemplo durante la ejecución de un grafo.

- [Unidad 01 · Cómo ejecuta una tarea un Agent Harness](01-agent-and-harness/es/README.md) — artículos 01–03
- [Unidad 02 · Seguir la ejecución de un grafo](02-graph-execution/es/README.md) — artículos 04–08

Los ocho artículos están disponibles en ocho idiomas. El autor ha revisado la versión en chino simplificado; las demás son borradores pendientes de revisión. Todas las versiones comparten los mismos ejemplos de Go y utilizan ilustraciones en el idioma del artículo.

Copyright © 2026 Liam Xu. [Derechos del contenido](LICENSE-CONTENT.md) · [Licencia del código: Apache 2.0](01-agent-and-harness/code/LICENSE)

<a id="it"></a>
## Costruire un Agent Harness affidabile in Go

Questa serie usa Go per costruire un creatore di applicazioni basato sull'IA, che genera e mantiene un'app per ordinare il caffè. La prima unità collega la scrittura dei file, i test e la correzione; la seconda segue lo stesso esempio durante l'esecuzione di un grafo.

- [Unità 01 · Come un Agent Harness esegue un compito](01-agent-and-harness/it/README.md) — articoli 01–03
- [Unità 02 · Seguire l'esecuzione di un grafo](02-graph-execution/it/README.md) — articoli 04–08

Tutti e otto gli articoli sono disponibili in otto lingue. L'autore ha revisionato la versione in cinese semplificato; le altre sono bozze in attesa di revisione. Tutte le versioni condividono gli stessi esempi Go e usano figure nella lingua dell'articolo.

Copyright © 2026 Liam Xu. [Diritti sui contenuti](LICENSE-CONTENT.md) · [Licenza del codice: Apache 2.0](01-agent-and-harness/code/LICENSE)
