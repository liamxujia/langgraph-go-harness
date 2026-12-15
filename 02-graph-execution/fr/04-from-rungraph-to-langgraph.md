---
id: "state-node-and-edge"
number: "04"
unit: "2"
unit_title: "Suivre l’exécution d’un graphe"
title: "D’un enchaînement fixe à un graphe : séparer les nœuds, l’état et les connexions"
author: "Liam Xu"
language: "fr"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-11-29"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# D’un enchaînement fixe à un graphe : séparer les nœuds, l’état et les connexions

Construire un Agent Harness fiable en Go · Article 04 · [Sommaire de l’unité](README.md) · [Original en chinois](../zh/04-from-rungraph-to-langgraph.md)

Lorsque le constructeur modifie un ordre, il envoie d’abord les exigences à l’modèle de simulation. Le modèle renvoie une requête contenant le chemin du fichier cible et le code à écrire. Le constructeur transmet cette requête à l’outil de fichiers, et après l’écriture réussie, il exécute les tests. Si les tests sont réussis, la tâche se termine. Si les tests échouent mais que le nombre de corrections n’est pas épuisé, le constructeur réécrit le code juste ajouté et le soumet à nouveau au modèle avec les messages d’échec des tests. Cette fois, deux scénarios ont été testés avec le même programme de planification. Lorsque le modèle renvoie correctement le code pour la première fois, les tests passent immédiatement. Lorsque le modèle demand’une modification dans `staff.html`, l’outil de fichiers refuse l’écriture, et le processus s’arrête à ce point.

Ces chemins sont déterminés par le `switch` de `runGraph`. Pour générer un aperçu après un test réussi, il faut ajouter l’opération qui crée cet aperçu et modifier la transition : le programme passe d’abord par l’aperçu, puis termine la tâche. Pour l’instant, le travail de chaque étape, les transitions et les données de l’exécution sont réunis dans une seule fonction.

Dans cet article, nous décrirons le processus avec la structure Go `GraphDefinition`. L’appel au modèle, l’écriture du fichier et le test correspondent chacun à un nœud. Le graphe enregistre leurs noms et leurs fonctions, et deux arêtes fixes les relient dans cet ordre. Après le test, une fonction de routage choisit la suite selon le résultat et le nombre de corrections déjà tentées. À chaque appel, `runGraph` crée un nouveau `State` pour conserver le résultat du test et le compteur propres à la tâche. Nous ajouterons enfin l’aperçu au graphe pour afficher le formulaire de commande après un test réussi.

## De l’appel au modèle à l’écriture du fichier

Comment le code retourné par le modèle arrive-t-il entre les mains de l’outil de fichier ? Commençons par `runGraph` de la unité précédente. L’appelant fournit la fonction du modèle, les fichiers et l’outil de test, ainsi que le nombre maximum de corrections autorisé. À la fin de la fonction, l’état de cette tâche et le chemin parcouru sont renvoyés à l’appelant. En cas d’erreur, l’appelant peut également recevoir la cause de l’erreur. [Fonction complète](../../01-agent-and-harness/code/control-flow/main.go#L128) · [Exemple pour l’exécution des articles 02–03](../../01-agent-and-harness/code/control-flow/README.md#运行与结果)

`runGraph` stocke les données nécessaires pour chaque étape dans `state`, et utilise `next` pour déterminer le branchement de la prochaine itération. Au début de chaque itération, le programme ajoute d’abord `next` à l’enregistrement de chemin `trace`, puis entre dans `switch`. Pour la première itération, la valeur de `next` est `StepModel`. Ci-dessous, nous extraisons les deux branches : la appel du modèle et l’écriture des fichiers.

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

La première ligne affecte l’appel de écriture retourné par le modèle dans `state.Request`. La ligne suivante change `next` en `StepWrite`. Au prochain cycle, le programme entre dans la branche d’écriture, et l’outil de fichier peut lire le chemin du fichier et le code à partir de cette requête. Si l’outil refuse l’écriture, `runGraph` retourne directement depuis la branche. Seul lorsque l’écriture réussit, le programme exécute `next = StepTest`.

Dessiner ces deux branches en diagramme, l'appel du modèle et l'écriture du fichier sont deux nœuds, `next = StepWrite` correspond à une arête reliant `model` à `write`. La première génération de code utilise cette arête, tout comme la correction ultérieure de la code, donc il suffit de la définir une seule fois dans le diagramme. Quant à la version de code qui sera écrite dans `order.go`, on peut lire le nœud d'écriture depuis le `state.Request` actuel. [State du constructeur](../../01-agent-and-harness/code/control-flow/main.go#L90)

Arrivé sur la branche de test, le prochain pas consiste à observer les résultats de cette vérification. `runGraph` enregistre d’abord les résultats dans `state.Result`, puis appelle `afterTest`. Si la vérification réussit, la tâche se termine. Si elle échoue, la fonction vérifie également si le nombre de corrections nécessaires est épuisé, afin de décider s’il faut revenir au modèle pour continuer les corrections ou s’arrêter par échec. [Code source de la branche de test](../../01-agent-and-harness/code/control-flow/main.go#L146)

## Enregistrer les nœuds et leurs connexions en Go

Ensuite, utilisez la structure `GraphDefinition` en langage Go pour décrire le processus que vous avez vu précédemment dans `runGraph`. La figure utilise un tableau pour conserver les noms des nœuds et les fonctions correspondantes. Les fonctions du tableau ont le même signature, toutes recevant l’état actuel `State`, et renvoient `Update` les changements produits par cette étape. Ici, on utilise un `State` simplifié, qui contient les résultats des tests, le nombre de corrections et les rapports des nœuds. [Définition de State et d'Update](../code/graph-semantics/main.go#L18)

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

`Nodes` nous permet de trouver la fonction des nœuds d’écriture sous le nom `"write"`। Dans `Edges`, un lien fixe nécessite seulement deux noms : `From` pour le point de départ et `To` pour le point d’arrivée. Pour tester le choix du nœud suivant en fonction des résultats, nous mettons ses noms et la fonction de routage dans `Routes`. La fonction de routage reçoit l’état actuel et retourne le nom du nœud suivant.

Par exemple, avec `model → write`, on écrit dans les `Edges` ; les `model` et `write` aux deux extrémités doivent avoir des fonctions correspondantes dans les `Nodes`. Les `START` et `END` sont une exception. Le premier est utilisé uniquement comme point de départ, tandis que le second est utilisé uniquement comme point d’arrivée ; aucune fonction n’est nécessaire pour les deux. Les noms retournés par les tests de routage suivent également cette règle, et peuvent pointer vers un nœud de travail déjà enregistré ou vers `END`.

Avec ces trois champs, il est possible d’écrire le processus de modification de l’interface de commande par le constructeur. Cette fois, ajoutons un nœud pour afficher en avant-plan le formulaire de commande générée. `firstGraph` reçoit les quatre fonctions de nœuds et la limite maximale de nombreux correctifs, et renvoie la définition de ce diagramme. [code source de firstGraph](../code/graph-semantics/main.go#L49)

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

En suivant les trois côtés fixes précédents, aller de `START` vers `model`, `write` et `test` dans cet ordre. À `test`, la fonction de routage regarde d’abord `state.Result.Passed`. Si le test réussit, on retourne `preview` ; après la génération du preview, le quatrième côté fixe se dirige de `preview` vers `END`. Si le test échoue, une fois les chances de correction épuisées, on retourne directement `END`, et si des chances restent, on retourne `model`. Par conséquent, la dernière correction, si elle réussit le test, peut également générer un preview. [Source du code de la fonction de routage](../code/graph-semantics/main.go#L79)

La fonction correspondant à `Nodes["preview"]` renvoie le HTML d’un formulaire de commande. Le formulaire contient un bouton « Americano 18 $ », qui utilise les interfaces et noms de champs de l’unité précédente. Lorsque le bouton est cliqué, le navigateur envoie une requête à `/orders` avec `product_id=americano`. [Code source du nœud de preview](../code/graph-semantics/main.go#L156)

Le programme d'exemple appelle d’abord le nœud modèle simulé, affiche le rapport du nœud et les arêtes fixes sur le graphique, puis transmet trois états à le routage de test. Seul lorsque le routage choisit `preview`, le programme extrait la fonction du nœud selon ce nom, l’appelle et affiche le formulaire de retour. Le modèle, l’écriture et le test utilisent toujours des nœuds simulés, tandis que ici on observe les trois destinations à l’aide des résultats de test fixes. [Code source d’exemple](../code/graph-semantics/main.go#L168) · [Exécuter l’exemple `graph` de cette article](../code/graph-semantics/README.md#运行)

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

Le formulaire suit la ligne qui a passé les tests. Les deux chemins sur l'image arrivent tous deux à `END`, et si ils ont passé les tests, cela est enregistré dans `state.Result.Passed`. [Entrée et sortie de LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api#end-node)

![Entrer successivement par START dans model, write et test. Lorsque le test est réussi, on passe d’abord par preview pour finalement arriver à END. En cas d’échec et lorsque toutes les corrections sont utilisées, on va directement à END. De plus, on peut revenir à model en suivant la droite](../assets/04-first-graph.svg#fr)

_Figure 1 : La démarche de modèle, l’écriture de fichiers et les tests occupent chacun un rectangle. La fonction de routage dans le losange choisit une vue préliminaire, une correction ou une fin en fonction des résultats des tests et du nombre de corrections._

Il faut d’abord lire le résultat de cette test qui a réussi avant de sélectionner la fonction de routage `preview`. Supposons que l’interface des commandes ait été corrigée une fois, le nœud de test doit mettre l’état `Result` en succès au lieu d’échec, et `RepairCount` devrait toujours être 1. Comment le nœud de test peut-il retourner simplement un nouveau résultat de test ? L’article suivant expliquera l’effet de `Update` à travers cette mise à jour. [Article 05](05-state-and-update.md)
