---
id: "state-and-update"
number: "05"
unit: "2"
unit_title: "Suivre l’exécution d’un graphe"
title: "Lire State dans un nœud et renvoyer ses modifications avec Update"
author: "Liam Xu"
language: "fr"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-30"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Lire State dans un nœud et renvoyer ses modifications avec Update

Construire un Agent Harness fiable en Go · Article 05 · [Sommaire de l’unité](README.md) · [Original en chinois](../zh/05-state-and-update.md)

Après une correction de l’interface de commande, le constructeur a de nouveau exécuté les tests et a obtenu un résultat positif. À ce moment-là, l’état indique `RepairCount=1`, mais les résultats des derniers tests montrent toujours des informations d’échec avant la correction. Les étapes de test doivent remplacer les résultats antérieurs par des résultats nouveaux, afin que les vérifications suivantes sachent que l’interface a été validée.

L’option [`runGraph`](../../01-agent-and-harness/code/control-flow/main.go#L128) de l’éditeur stocke le résultat du test avec `state.Result = result`, et le nombre de corrections `state.RepairCount` reste toujours à 1. Il faut maintenant extraire les étapes de test en nœuds indépendants ; quelle valeur devraient ces nœuds retourner pour permettre à l’appelant d’en mettre à jour uniquement `Result` ?

<a id="state-replacement"></a>

## Que perd-on en renvoyant l’état complet ?

Pour observer le processus d’actualisation de manière concentrée, on conserve d’abord les résultats des tests et le nombre de corrections dans l’ancien State, puis on ajoute une liste contenant les rapports d’inspection. Les entrées du modèle et les demandes de fichiers restent dans le constructeur complet précédent, et ces éléments ne sont pas nécessaires pour cet expérience :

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

Supposons qu’un nœud de test renvoie `State{Result: result}`, et que l’appelant remplace l’ancien State par ce retour de valeur. Alors `RepairCount` deviendra 0, la valeur zéro pour `int` dans le langage Go, et les valeurs existantes comme `Reports` seront perdues. Le nœud voulait simplement mettre à jour les résultats du test, mais a également couvert des données qu’il n’avait pas traitées.

L’idée de faire que les nœuds copient l’ensemble de l’état d’entrée avant de le modifier permet également d’éviter les oublis dans cet exemple. Cependant, si deux nœuds partent du même état ancien et renvoient chacun une copie complète, l’appelant doit encore déterminer quels champs sont des résultats nouveaux et quels sont simplement les valeurs anciennes rapportées par les nœuds. Renvoyer tous les champs ne permet pas de préciser clairement ce qui a été modifié.

Par conséquent, nous définissons un type distinct pour la valeur retournée par les nœuds, appelé Update, c’est-à-dire mise à jour.

```go
type Update struct {
	Result      *TestResult
	RepairCount *int
	Reports     []string
}
```

`State.Result` stocke le résultat du test actuel. `Update.Result` est un pointeur vers `TestResult`. Dans le langage Go, une valeur zéro pour un pointeur est `nil`, ce qui signifie qu’il ne pointe pas vers aucune variable. Si `Result` est omis dans l’objet `Update` retourné par le nœud, le pointeur est `nil`, et l’appelant conserve le résultat du test original. Si le pointeur pointe vers un nouveau résultat, l’appelant remplace le résultat ancien par celui-ci.

`Update.RepairCount` utilise `*int`, car 0 est également un nombre de réparation valide. Supposons qu’une réparation ait déjà été effectuée une fois ; lorsque le nœud retourne `Update{}`, `RepairCount` devient `nil`, et l’appelant conserve le premier 1. Si le nœud veut zéroner le compteur, il peut d’abord écrire `zero := 0`, puis retourner `Update{RepairCount: &zero}`. À ce moment-là, le pointeur pointe vers la variable `zero`, l’appelant lit sa valeur 0 et l’écrit dans la prochaine état.

`Reports` suit pour l’instant une autre règle : les rapports nouveaux sont ajoutés à l’intérieur, et l’appelant les ajoute à la fin de la liste. Par conséquent, une liste vide signifie qu’il n’y a pas de nouveaux rapports, et il faudra définir une opération distincte pour vider la liste. Le chapitre spécifique sur le Reducer expliquera plus en détail pourquoi les champs nécessitent des règles différentes.

## Comment renvoyer le résultat du test à l’appelant

Le constructeur appelle [`runTests`](../../01-agent-and-harness/code/control-flow/main.go#L47) pour exécuter `go test`, afin d’obtenir les résultats des tests de l’interface de commande. L’expérience suivante indique directement un résultat passé `passed`, et nous verrons comment l’état change lorsque le nœud renvoie uniquement `Update{Result: &passed}`.

[`demoUpdate`](../code/graph-semantics/main.go#L194) envoie l'état original et cette mise à jour à `applyUpdate`, obtenant l'état suivant `after`. Ensuite, l'expérience commence à partir du même `after` et compare les résultats avec et sans la suppression de `RepairCount`, ainsi qu'avec sa définition à 0.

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

Après l'exécution, on obtient :

```text
更新：原结果="缺少 id"，新结果="ok"，修复次数=1
省略 RepairCount：1；显式写入 0：0
```

`before` conserve toujours l’ancien output d’échec, tandis que les résultats de test dans `after` ont réussi. Le `RepairCount` est égal à 1 pour les deux états, car cette Update ne l’a pas modifié. La deuxième ligne valide la raison pour laquelle `*int` a été choisi précédemment. Lorsque `RepairCount` est omis, l’appelant conserve le valeur original de 1. Lorsque `&zero` est fourni, l’appelant lit 0 explicitement dans le nœud et détermine que le nombre de réparations est 0.

`Result` suit également cette convention. Le nœud est renvoyé comme `&TestResult{Passed: false}`, indiquant que la test est échouée. L'appelant remplacera tout le `TestResult`, donc dans le nouveau résultat, `Passed` est `false`, l'`Output` omis est une chaîne vide, et l'output original sera également remplacé.

Les nœuds LangGraph renvoient également les résultats en retournant les mises à jour locales, sans avoir besoin de renvoyer l’ensemble du état à chaque fois. Les mises à jour du dictionnaire peuvent être exprimées de manière abrégée par « contient ou non ce champ » ; nos structures Go utilisent des champs optionnels pour exprimer cette même distinction. [Exemple de mise à jour d’état LangGraph](https://docs.langchain.com/oss/python/langgraph/use-graph-api)

## L’appelant applique la mise à jour

Développer `applyUpdate`. Il reçoit l'état original et une mise à jour, puis renvoie l'état après mise à jour :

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

`next := state` Copie d’abord les champs existants. Ensuite, deux vérifications traitent uniquement les mises à jour réelles : si `Result` a une valeur, le résultat de test est remplacé ; si `RepairCount` a une valeur, le comptage est remplacé. Enfin, le rapport actuel est ajouté à `next.Reports`, et l’état suivant est retourné.

Pourquoi copier séparément le structure de données et `Reports` ? Parce que les slices en Go conservent une référence à l'tableau sous-jacent. En copiant simplement le slice, les deux slices pourraient utiliser le même tableau ; en modifiant un élément via l'un des slices, l'autre pourrait également voir les changements. `append([]string(nil), state.Reports...)` prépare une stockage indépendante pour les éléments existants, permettant à la génération du nouveau état de ne pas modifier les rapports anciens. [Go slices et tableau sous-jacent](https://go.dev/blog/slices-intro)

Cette méthode de copie correspond au type actuel : les éléments de la liste sont des chaînes de caractères, et les autres champs sont également des valeurs. Lorsque nous ajouterons map, pointeurs ou structures imbriquées contenant des données variables dans le State, il faudra vérifier si ces données sont partagées ; écrire simplement `next := state` ne produira pas une copie profonde de n’importe quelle structure.

Les nœuds de test et les fonctions de routage suivantes utilisent l’état de cette tâche. Lorsque le nœud de test reçoit `State`, il garde également en mémoire le `Result` de l’échec précédent. Après un nouveau test réussi, le nœud renvoie `Update{Result: &passed}`. L’appelant utilise `applyUpdate` pour inscrire ce résultat dans l’état suivant, puis le transmet à la fonction de routage. Ainsi, `Result.Passed` lu par la fonction de routage est `true`, permettant l’entrée dans la étape de prévisualisation.

Si l’inspection des champs de commande et l’inspection de l’état de réponse sont assignées à deux nœuds, l’appelant recevra deux `Update`. Chaque nœud renverra un rapport d’inspection, et l’appelant pourra les ajouter tous deux dans `Reports`. Si les deux nœuds demandent tous deux une substitution de `Result` au même tour, l’appelant pourra détecter les conflits avant l’application de l’update. Plus tard, lorsque l’on souhaite retrouver d’où vient un rapport, il suffit de noter le nom du nœud et l’`Update` qu’il a renvoyé lors de la réception de l’update pour localiser sa source.

Le nœud de test ne contient que `Result` dans `Update`, et l'appelant se contente de remplacer le résultat du test. Le nombre de corrections `RepairCount` reste à 1, et les rapports de vérification existants dans `Reports` sont également conservés. Ensuite, lors d’une échec du test, il faut décider quel nœud être utilisé et mettre à jour le nombre de corrections avant le début des corrections. [Prochainement](06-edges-and-command.md) inclurara la sélection de la suite et le changement d’état dans la même exécution, afin de comparer l’effet de Edge et de Command.

[README associé : Expériences State et Update](../code/graph-semantics/README.md#运行) liste les commandes d'exécution, la conservation des entrées, ainsi que les méthodes de vérification pour les mises à jour à valeur zéro.
