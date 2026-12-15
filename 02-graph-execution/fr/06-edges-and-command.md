---
id: "edges-and-command"
number: "06"
unit: "2"
unit_title: "Suivre l’exécution d’un graphe"
title: "Relier les nœuds avec Edges et renvoyer les modifications et la destination avec Command"
author: "Liam Xu"
language: "fr"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-11-29"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Relier les nœuds avec Edges et renvoyer les modifications et la destination avec Command

Construire un Agent Harness fiable en Go · Article 06 · [Sommaire de l’unité](README.md) · [Original en chinois](../zh/06-edges-and-command.md)

Le constructeur écrit l’interface de commande dans un fichier, puis exécute les tests. Le premier test échoue, et l’output indique “缺少 id” (manque d’id). Cette tâche permet de corriger une erreur ; le constructeur devrait ensuite retourner au nœud modèle pour demander la correction. Dans le diagramme, comment représenter ces deux étapes : de l’écriture aux tests, puis du test au modèle ?

## Déterminer l’étape suivante avec des arêtes fixes et conditionnelles

La connexion entre deux nœuds s’appelle une arête. Comme le test suit toujours une écriture réussie, on peut relier `write` à `test` dès la construction du graphe. C’est une **arête fixe**. Dans l’exemple Go, `firstGraph` inscrit `{From: "write", To: "test"}` dans `GraphDefinition.Edges`, ce qui fixe les deux extrémités. [L’arête fixe du graphe](../code/graph-semantics/main.go#L54)

Au sortir de `test`, le choix de l’arête dépend du résultat. Si le test réussit, on passe à `preview`. S’il échoue, on revient à `model` tant qu’il reste une tentative de correction. Sinon, on atteint `END`. C’est une **arête conditionnelle**. L’exemple Go enregistre la fonction de routage dans `Routes["test"]`. L’appelant lui transmet le `State` dans lequel le résultat du test a déjà été inscrit, et la fonction choisit la destination. [Enregistrement de la fonction](../code/graph-semantics/main.go#L60) · [Décision après le test](../code/graph-semantics/main.go#L79)

La fonction enregistrée dans `Routes["test"]` appellera `routeAfterTest(state, maxRepairs)`. `state` est l’état fourni, et `maxRepairs` est la limite de réparations définie lors de la composition.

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

En termes de LangGraph, une connexion pré-définie comme `write → test` est une arête ordinaire, tandis que celle qui fait lire l’état par la fonction de routage et sélectionne la connexion suivante est une arête conditionnelle. [Arêtes de LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api#edges)

## Quels résultats de test parviennent à la fonction de routage ?

Le message «缺少 id» est le résultat obtenu après l’exécution réelle du test de l’interface de commande. Doit-on encore que le constructeur corrige l’interface de commande même si le `go test` ne peut pas être lancé ? Dans l’exemple Go de test, la branche de test de `runGraph` obtient les résultats dans l’ordre suivant et choisit l’étape suivante. [branche de test de runGraph](../../01-agent-and-harness/code/control-flow/main.go#L146)

```go
result, err := tools.Test()
if err != nil {
	return state, trace, err
}
state.Result = result
next = afterTest(state, maxRepairs)
```

Lorsque le rapport de test de l’API de commande n’a pas d’id, `tools.Test()` met les résultats dans `result.Output`, et `result.Passed` devient `false`. La commande de test a été exécutée et les résultats ont été fournis, donc ici `err` est `nil`. `runGraph` écrit ces résultats dans l’état, puis les transmet à `afterTest` pour vérification. Dans une autre situation, si le constructeur ne trouve pas la commande `go` dans l’environnement de déploiement, `tools.Test()` renvoie une erreur de démarrage. `runGraph` retourne directement dans `if`, le chemin s’arrête à `test`, sans utiliser une seule occasion de correction. [Comment les outils de test renvoient-ils les résultats et les erreurs](../../01-agent-and-harness/code/control-flow/main.go#L47) Le message exact du test est « 缺少 id ».

Exemple de diagramme : les résultats de test avec “缺少 id” sont préalablement stockés dans `State`, à partir de cette étape de détermination du routage. Le nombre de corrections appliquées est 0, inférieur au maximum de 1, `routeAfterTest(state, 1)` renvoie `"model"`. Le constructeur doit également enregistrer cette correction. Dans l’exemple de flux de contrôle, c’est la partie appelante qui s’en charge. Après que `afterTest` a sélectionné le modèle, `runGraph` lit le fichier à corriger, puis exécute `state.RepairCount++`. [Comment préparer la réparation de runGraph](../../01-agent-and-harness/code/control-flow/main.go#L153)

## Renvoyer le nombre de corrections et le prochain nœud avec un seul Command

La fonction qui décide de tenter une correction peut renvoyer à l’appelant à la fois la destination et le nouveau compteur. L’exemple Go définit pour cela `Command`. Le champ `Goto` contient la destination et `Update` reprend le type de mise à jour partielle renvoyé par le nœud de test. Le programme `demoRoute` appelle directement `decideAfterTest` en lui passant le `State` qui contient le résultat du test ainsi que la limite de corrections. Il reçoit un `Command` en retour. [Champs de Update](05-state-and-update.md#state-replacement) · [Code de decideAfterTest](../code/graph-semantics/main.go#L94)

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

Lors du premier échec de la test, `next` devient `model`, et la fonction insère un nouveau compteur 1 dans `Update.RepairCount`. À ce moment-là, le compteur dans l’état original reste à 0. Les lignes suivantes sont extraites de `demoRoute`, pour voir quand l’appelant écrira 1 dans l’état. [code source de demoRoute](../code/graph-semantics/main.go#L205)

```go
state := State{Result: TestResult{Passed: false, Output: "缺少 id"}}
command := decideAfterTest(state, 1)
repairState := applyUpdate(state, command.Update)
fmt.Printf("开始修复：goto=%s，修复次数=%d\n", command.Goto, repairState.RepairCount)
```

```text
开始修复：goto=model，修复次数=1
```

Le `model` vient de `command.Goto`, et le 1 est la valeur écrite par `applyUpdate` dans `repairState.RepairCount`. Ainsi, le constructeur enregistre cette tentative avant d’organiser la réparation du modèle. Le programme expérimental affiche ces deux valeurs, puis compare les deux résultats avec les tests de résultat prédéfinis. [Exécuter l’expérience route](../code/graph-semantics/README.md#运行)

On peut combiner cette appel et les conditions précédentes. `decideAfterTest` appelle d’abord `routeAfterTest` pour obtenir le nom de l’étape suivante. Si la réponse est `model`, `decideAfterTest` insère le nombre de corrections et la destination dans une `Command`, qui est renvoyée à `demoRoute`. Les nœuds de LangGraph peuvent également mettre à jour leur état et indiquer la destination suivante via une `Command` au runtime. [LangGraph Command](https://docs.langchain.com/oss/python/langgraph/graph-api#update-and-goto)

## Après une tentative de correction, le test peut réussir ou échouer

Revenons maintenant à `repairState`. Une chance de réparation a été utilisée, et un nouveau test pourrait donner deux résultats. Supposons d’abord que le test indique toujours «缺少 id». L’expérience envoie le résultat de cette échec à `applyUpdate`, puis `decideAfterTest` lit l’état mis à jour.

```go
failed := TestResult{Passed: false, Output: "仍缺少 id"}
failedState := applyUpdate(repairState, Update{Result: &failed})
exhausted := decideAfterTest(failedState, 1)
```

`failedState.RepairCount` est déjà 1, donc `exhausted.Goto` est donc `END`. Partant du même `repairState`, en supposant que l'interface corrigée a passé les tests.

```go
passed := TestResult{Passed: true, Output: "ok"}
passedState := applyUpdate(repairState, Update{Result: &passed})
completed := decideAfterTest(passedState, 1)
```

Cette fois, `completed.Goto` est en mode `preview`, et par la suite, on peut terminer la tâche en suivant le bord fixe `preview → END`. En combinant ces deux résultats avec la décision initiale de lancer la correction, on peut voir quand le compteur sera mis à jour.

| État après test (un maximum de réparation une fois) | `Command.Goto` | `Command.Update.RepairCount` | Nombre de réparations après l'application |
| ---------------------------- | -------------- | ------------------------ | ---------------- |
| Première échec, 0 corrections effectuées | `model` | Pointer vers la nouvelle valeur 1 | 1 |
| Le réparation n’a toujours pas fonctionné, 1 réparation a été effectuée | `END` | `nil` | 1 |
| Après réparation, approuvé. Réparé 1 fois | `preview` | `nil` | 1 |

Seulement la première ligne doit être corrigée. Les deux dernières lignes ont ommé `Update.RepairCount`, et l'appelant conserve le valeur original de 1. Même si le nombre de corrections est épuisé, des préviews peuvent encore être générées pour les interfaces testées.

## Les deux chemins mènent à END. Comment savoir si le test a réussi ?

Regardez ensuite la ligne où le test est passé. Le routage de test choisit `preview`, le nœud de prévisualisation génère un formulaire de commande, puis on peut terminer. Par conséquent, `firstGraph` enregistre `preview → END` comme une arête fixe, tandis que la possibilité d'accéder à `preview` est décidée par le routage de test. Si, lors de la construction du réseau LangGraph, une arête fixe supplémentaire `test → preview` est enregistrée, en cas échec du test, même si `Command` choisit `model`, les corrections et la prévisualisation seront planifiées simultanément pendant l'exécution. [Arête fixe enregistrée sur le diagramme](../code/graph-semantics/main.go#L54) · [Explication de LangGraph concernant les arêtes fixes et les Command](https://docs.langchain.com/oss/python/langgraph/graph-api#update-and-goto)

Lorsque le test est passé, le chemin est `test → preview → END`. L'`Update` reçu par le nœud de preview contient uniquement `Reports`. Appliquez cette mise à jour sur `passedState`, le formulaire sera ajouté à la liste des rapports, et `Result.Passed` reste `true`. [Mise à jour retournée par le nœud de preview](../code/graph-semantics/main.go#L156)

Lorsque la réparation échoue toujours, le chemin est `test → END`. `failedState.Result.Passed` correspond à `false`, et dans `Result.Output` reste « il manque encore l’id ». Les deux chemins sont représentés par `END` pour indiquer la fin. L’appelant doit indiquer aux utilisateurs si la testation a réussi ou quelles informations ont été rapportées en cas d’échec, et ces informations peuvent être lues dans le `Result` sauvegardé à la fin.

Si les champs de commande et l’état de réponse sont vérifiés par deux nœuds, chaque nœud pourrait retourner un rapport. Comment l’appelant peut-il insérer les deux rapports dans `Reports` ? [Prochainement](07-reducer-semantics.md) commence par ces deux vérifications.
