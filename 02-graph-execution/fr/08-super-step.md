---
id: "super-step"
number: "08"
unit: "2"
unit_title: "Suivre l’exécution d’un graphe"
title: "Super-steps : lectures parallèles, application des modifications et tour suivant"
author: "Liam Xu"
language: "fr"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-12-09"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Super-steps : lectures parallèles, application des modifications et tour suivant

Construire un Agent Harness fiable en Go · Article 08 · [Sommaire de l’unité](README.md) · [Original en chinois](../zh/08-super-step.md)

Le constructeur doit effectuer les vérifications de champs et les vérifications d’état de réponse pour la même version de l’interface de commande. Aucune des deux tâches n’a besoin du résultat de l’autre, et elles peuvent commencer avec la même entrée. Après la validation de la test, nous espérons voir les rapports de ces vérifications sous le formulaire de commande. À quelle heure le constructeur doit-il soumettre les rapports à `preview` pour générer cette prévisualisation ?

Dans le rapport, il a déjà été déterminé comment les ajouts sont effectués, mais il faut encore déterminer quand ils se produisent. Si le premier test modifie State immédiatement après son retour, les tests appelés ultérieurement pourraient lire un nouveau rapport ; si les mises à jour sont collectées avant la fusion, les deux tests lireont l’état au début de cette phase. Cette différence dans l’ordre d’exécution affectera les informations que les nœuds peuvent utiliser.

## Découper l’exécution du graphe en tours

Regardons d'abord la définition de `firstGraph`. Une génération, une écriture et un test sont effectués en suivant le chemin `model → write → test`, ce qui nécessite trois étapes. Lorsque les tests sont réussis, la quatrième étape exécute `preview` pour générer un aperçu, puis on arrive à `END`. Si les tests échouent et qu'il y a encore des chances de correction, la quatrième étape retourne à `model`. [Définition de la figure et itinéraire de test](04-from-rungraph-to-langgraph.md)

Dans ce exemple, `demoRound` commence par les vérifications, et se concentre uniquement sur le cas où toutes les vérifications sont passées. La première étape consiste à vérifier les champs de commande et l’état de la réponse. Les listes `Reports` lues par les deux vérifications sont vides, et chaque partie envoie un rapport via `Update.Reports`. À la fin de la phase, le Reducer de `Reports` ajoute les deux rapports à la liste.

La deuxième round utilise le nœud `preview` précédent. Il lit les rapports d’inspection depuis le `State.Reports` fusionné et les affiche sous le formulaire de commande.

LangGraph appelle ces cycles d'exécution un Super-step. Les nœuds dans un même Super-step peuvent travailler en parallèle ; les mises à jour d’état produites lors de ce cycle sont utilisées par les cycles suivants. Le runtime de base divise chaque étape en trois phases : choix du travail à exécuter, exécution du travail et mise à jour de l’état. [LangGraph runtime](https://docs.langchain.com/oss/python/langgraph/pregel)

![Rou Qi Reports vides, deux rapports sont restitués pour chaque inspection. Après la fusion à la fin du cycle, deux rapports sont listés sous le formulaire pour l’avant-projet du cycle suivant.](../assets/08-super-step.svg#fr)

_Figure 1 : Deux vérifications lisent les entrées lors de la première itération, et les mises à jour sont combinées à la fin de chaque itération. La lecture `preview` de la deuxième itération combine les résultats._

Cette figure représente le moment où l’état est visible. Même si la vérification des champs est terminée en premier, le rapport restitué ne fera pas partie de la nouvelle entrée pour l’inspection de l’état de réponse dans la même itération. Si l’inspection de l’état de réponse nécessite effectivement les résultats de la vérification des champs, il faut les combiner en étapes exécutées dans un ordre précis.

## Observer les valeurs lues par chacune des deux fonctions

Pour imprimer cette distinction, nous continuons à utiliser les rapports fixes, sans lancer les tests réels de l’interface commande. State et Update suivent le modèle [Définition de la 05e section](05-state-and-update.md#state-replacement) : le premier `Reports` conserve les rapports existants, tandis que le second `Reports` ne ramène que le rapport ajouté cette fois-ci. Chaque fonction de vérification reçoit State, renvoie Update, et peut être représentée par le type de fonction suivant :

```go
type Check func(State) Update
```

Dans le [`demoRound`](../code/graph-semantics/main.go) correspondant, les deux vérifications affichent d'abord le nombre de rapports qu'elles ont lus, puis restituent chacune un nouveau rapport. `snapshot` est l'entrée reçue lors de cette appel.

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

## Exécuter deux vérifications concurrentes avec des goroutines

Si on appelle directement `checkField(state)`, l'appelant doit attendre que celui-ci retourne avant de passer à la ligne suivante. Go permet d’activer une **goroutine** avec l’instruction `go`, permettant ainsi à la fonction de s’exécuter indépendamment, tandis que l’appelant continue son processus. Ainsi, après que le champ de démarrage `runRound` a commencé les vérifications, on peut ensuite démarrer les vérifications du statut de réponse. [L'instruction go dans les spécifications de langage Go](https://go.dev/ref/spec#Go_statements)

`runRound(state, checkField, checkStatus)` fait passer deux fonctions de vérification dans une même itération. `checks ...Check` est une notation avec des arguments variables en Go, permettant d’introduire zéro ou plusieurs fonctions de vérification. Dans la fonction, `checks` est un tableau `[]Check`, et le cycle lance un goroutine pour chaque élément de vérification.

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

`runRound` copie l’état initial du tour et la liste de rapports pour chaque vérification. Les vérifications de champs écrivent les `Update` retournés dans `updates[0]`, tandis que les vérifications d’état de réponse écrivent dans `updates[1]`. Une fois les deux vérifications terminées, `wg.Wait()` retourne et `runRound` appelle `applyRoundUpdates` pour combiner ces deux mises à jour. [Fonction de combinaison précédente](07-reducer-semantics.md#merge-round-updates)

`demoRound` commence depuis `State{}`, et transmet deux fonctions de vérification à `runRound` :

```go
state := State{}
next, updates, err := runRound(state, checkField, checkStatus)
if err != nil {
	panic(err)
}
fmt.Printf("轮末：收集 %d 个 Update，合并后有 %d 条报告\n", len(updates), len(next.Reports))
```

Lors de cette exécution de l’expérience associée, l’état de réponse vérifie d’abord le nombre de rapports qu’il a lu. [Méthode d’exécution](../code/graph-semantics/README.md#运行)

```text
响应状态检查：读到 0 条报告
字段检查：读到 0 条报告
轮末：收集 2 个 Update，合并后有 2 条报告
```

`for range` commence d’abord l’inspection des champs selon les indices de sélection, puis l’inspection de l’état de réponse. Les deux goroutines s’exécutent séparément, et l’inspection de l’état de réponse plus tardive peut également être affichée en premier, comme dans la sortie précédente. Qui que soit le premier à être affiché, les deux inspections produisent un rapport de zéro ligne au début du cycle. Ce n’est qu’après que les deux mises à jour ont été fusionnées dans `next.Reports` que l’programme affiche la ligne « fin du cycle ».

## Transmettre le nouvel état au tour suivant

Après le premier retour vers `next`, `demoRound` appelle à nouveau `runRound`, et passe `next` à la fonction Go `previewOrderForm` correspondant à `preview`. Cette fonction transforme chaque rapport en une `<li>` et renvoie un HTML contenant le formulaire et la liste dans `Update.Reports`. [Code source de la fonction de prévisualisation](../code/graph-semantics/main.go#L156)

```go
final, _, err := runRound(next, previewOrderForm)
if err != nil {
	panic(err)
}
fmt.Println(final.Reports[len(final.Reports)-1])
```

À la fin de la deuxième round, les deux premiers éléments de `final.Reports` sont encore des rapports d’inspection, et le dernier est un aperçu juste généré. Le programme affiche ce dernier :

```html
<form action="/orders" method="post"><button name="product_id" value="americano">美式 18 元</button></form>
<ul><li>订单字段检查：通过</li><li>响应状态检查：通过</li></ul>
```

Lors de deux appels à `runRound`, `demoRound` spécifie directement les nœuds de cette étape. Regardons ensemble l’état obtenu pour les deux tours et les mises à jour restituées :

| Tour d'exécution | Nœud de cette itération | Le nœud lit `Reports` | Le Update restitué dans cette étape | Le `Reports` fusionné | Nouvelle ronde de nœuds |
| -------- | ---------------------- | -------------------- | ----------------- | ------------------ | ---------- |
| Première ronde | Vérification des champs, vérification de l’état de la réponse | Les deux sont des listes vides | Ajoutez un rapport pour chaque nouveau élément. | Deux rapports d'examen | `preview` |
| Deuxième round | `preview` | Deux rapports d'examen | Un aperçu HTML | Deux rapports et un aperçu | Aucun |

## Que se passe-t-il si l’état est mis à jour dès qu’un nœud termine ?

En comparaison, voici une façon d’appel différente. `state` est le même état vide, et les deux fonctions de vérification utilisent toujours les définitions précédentes :

```go
state = applyUpdate(state, checkField(state))
state = applyUpdate(state, checkStatus(state))
```

Après la première ligne, `state.Reports` contient un rapport. La deuxième ligne appelle à nouveau la vérification de l’état de réponse, et le nombre lu sera donc de 1. Les deux résultats pourraient finalement rester dans la liste, mais les entrées du deuxième travail ont changé.

Cette méthode convient pour un processus où l’étape deux nécessite le résultat de l’étape un. L’utiliser pour simuler « deux nœuds lire les entrées en même temps » ne correspond pas aux conventions. Les tests associés enregistreront séparément le nombre de données lues par chaque nœud dans les deux appels : après la collecte au même tour, on obtient `0、0`, et en appliquant les mises à jour successivement, on obtient `0、1`. Seulement le nombre total des rapports finaux est comparé, et cette différence ne peut être détectée.

Même si un verrou est appliqué sur la lecture et l'écriture dans l'état partagé, dès que le premier nœud renvoie un résultat, l'état est modifié et les nœuds suivants peuvent encore voir le nouveau rapport. Ici, deux goroutines lisent respectivement l'état initial, et la mise à jour n'est appliquée qu'après leur fin, de sorte que les entrées observées par les deux vérifications sont identiques. La capture d'état ne contient que `State`. Si la vérification nécessite également de lire du code depuis le disque, les deux vérifications doivent utiliser la même version du fichier.

## Aucun aperçu n’est produit si la fusion échoue

Chaque vérification a donné un rapport, et `applyRoundUpdates` peut ajouter les deux rapports dans `Reports`. Si chaque `Update` contient également un `Result`, même si celui-ci est "approbé", cela provoquera une collision, car le `Result` ne peut être écrit qu’une fois par round.

À ce moment-là, les deux vérifications ont été effectuées, mais `next` retourné par `runRound` est toujours en état de départ, et aucun des deux nouveaux rapports n’a été enregistré. `demoRound`, après recevoir une erreur, exécute `panic(err)`, ce qui fait que l’exécution totale se termine en vain à la fin de la première étape, et le `preview` de la deuxième étape ne se lance pas. `END` est le point d’arrivée spécifié par les arêtes de la figure précédente, et l’unification des erreurs ne déclenche pas une arête menant vers `END`.

Dans la version Python de LangGraph, le même conflit fait que `graph.invoke(...)` lance une exception `InvalidUpdateError` vers l'appelant. Même si l'appelant capte l'exception, cette exécution s'arrête à la fin du cycle. Les deux fonctions de vérification de ce article renvoient chacune un seul `Reports`, et à la fin du cycle, les deux rapports sont ajoutés au statut pour être lus lors du `preview` du prochain cycle. [Conflit d'écriture dans le même cycle de LangGraph](https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CONCURRENT_GRAPH_UPDATE)

Les nœuds utilisés dans ces deux tours sont directement spécifiés par `demoRound`. Pour que le runtime choisisse les nœuds suivants en suivant les arêtes du diagramme, il est nécessaire de s’assurer que tous les nœuds indiqués par chaque arête ont été enregistrés. L’article suivant inclura cette vérification dans la phase d’exécution du diagramme. 《Définir et compiler un diagramme》

## Code des exemples

- [Article 04–08 : Définition des diagrammes, mises à jour locales, routage, fusion et cycles d'exécution](../code/graph-semantics/README.md)
- [Article 02–03 : Écriture de fichiers réels et trajet de test d’interface](../../01-agent-and-harness/code/control-flow/README.md)
