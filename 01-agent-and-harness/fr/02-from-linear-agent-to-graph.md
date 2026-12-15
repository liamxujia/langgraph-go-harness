---
id: "from-linear-agent-to-graph"
number: "02"
unit: "1"
unit_title: "Comment un Agent Harness exécute une tâche"
title: "Représenter le flux de contrôle d’un agent par un graphe : appels d’outils, branches et boucles"
author: "Liam Xu"
language: "fr"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-25"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Représenter le flux de contrôle d’un agent par un graphe : appels d’outils, branches et boucles

Construire un Agent Harness fiable en Go · Article 02 · [Sommaire de l’unité](README.md) · [Original en chinois](../zh/02-from-linear-agent-to-graph.md)

Dans le dernier article, le constructeur avait déjà pu corriger les interfaces de commande de l’application de commande de café en fonction des résultats des tests. Dans cet article, nous utilisons cette même programmation pour représenter séparément la invocation du modèle, l’écriture des fichiers et les tests comme étapes d’exécution, et pour décrire clairement quelle étape sera exécutée ensuite.

Ainsi, le même programme peut s’exécuter dans l’ordre ou revenir aux étapes de modification après une échec du test. En dessinant les étapes et les relations de transition, on peut voir comment les branches et les boucles du code constituent un diagramme d’exécution.

## Quelles étapes le programme suit-il pendant une exécution ?

Une exécution réussie d’un processus de réparation génère du code d’interface, qui est enregistré dans un fichier, puis des tests sont exécutés. Une fois les problèmes identifiés lors des tests, le programme appelle à nouveau le modèle, enregistre le code modifié et effectue de nouveaux tests :

![Après échec de la première génération, écriture et test, le programme transmet le code actuel et les résultats de test à la deuxième appel de modèle, puis réécriture et test sont effectuées une nouvelle fois](../assets/02-execution-trace.svg#fr)

*Figure 1 : L’ordre d’exécution d’une exécution réelle. La colonne de gauche représente la génération initiale, tandis que la colonne de droite représente la correction apportée suite à l’échec ; les deux blocs `model` indiquent deux appels de la même fonction modèle.*

Les appels « Interface de génération » et « Interface de modification » utilisent la même fonction de modèle. La première entrée concerne principalement les exigences, tandis que la deuxième inclut également le code actuel et les sorties d’échec. La écriture du fichier et les tests ont également été exécutés deux fois, et le contenu du fichier manipulé a changé en fonction des corrections apportées.

Nous donnons des noms fixes aux trois tâches : `model` signifie l’appel du modèle, `write` signifie l’écriture du fichier, et `test` signifie la compilation et l’exécution des tests d’interface. En suivant les flèches de la figure, on peut lire le journal de cette exécution : `model → write → test → model → write → test → done`.

Si le modèle renvoie le code correct en première tentative, l’programme peut se terminer après la validation des tests ; si rien n’est corrigé, il faut signaler l’échec après avoir épuisé le nombre de corrections nécessaires. Le programme choisit donc la prochaine étape en fonction des résultats des tests et du nombre restant de corrections à effectuer.

## Représenter l’étape suivante par une valeur dans le programme

Utilisez `Step` pour indiquer la position d'exécution. Les trois premiers valeurs correspondent à l'opération réelle, et les deux dernières valeurs indiquent les sorties de succès et d'échec :

```go
type Step string

const (
	StepModel  Step = "model"
	StepWrite  Step = "write"
	StepTest   Step = "test"
	StepDone   Step = "done"
	StepFailed Step = "failed"
)
```

Le programme doit également conserver les informations qui seront utilisées dans les étapes suivantes. Les entrées du modèle, le contenu à écrire, les résultats des tests et le nombre de corrections peuvent être placés dans une même structure `State`.

```go
type State struct {
	Input       ModelInput
	Request     WriteRequest
	Result      TestResult
	RepairCount int
}
```

Ici, les trois types de données sont ceux de la précédente : [ModelInput](../code/control-flow/main.go#L60) stocke les exigences, le code actuel et les résultats des tests précédents, [WriteRequest](../code/control-flow/main.go#L20) stocke les chemins et le contenu des fichiers, et [TestResult](../code/control-flow/main.go#L42) stocke le résultat du test et l'output de la commande.

`State` regroupe les données obtenues lors de l’étape actuelle de la tâche. Par exemple, la `WriteRequest` retournée par le modèle spécifie l’écriture du code d’interface dans `order.go`. Le programme stocke cette requête dans `state.Request`, et lors de l’étape d’écriture, il lit le `Path` et le `Content` pour mettre à jour le fichier correspondant.

Après la fin de la test, le programme enregistre les résultats dans `state.Result`. Si la requête via l'interface de commande est rejetée en raison de manque de `id`, `Passed` dans les résultats sera `false`, et `Output` contiendra des informations sur l'échec. La vérification suivante lit `Passed` et le nombre de corrections pour décider si l'opération est terminée ou si une nouvelle appel à la modèle est nécessaire. Lorsque des corrections sont nécessaires, `Output` sera utilisé comme entrée pour la prochaine itération de la modèle.

Le programme actuel exécute une seule étape à la fois. Après que l’étape précédente est écrite dans une structure, l’étape suivante est lue, ce qui permet d’actualiser directement cet état local. La prochaine test est effectuée sur le résultat précédent `Result`, et cet état ne conserve pas tous les résultats historiques. Pour l’exécution en ordre dans cet article, l’étape suivante lit toujours la valeur la plus récente laissée par l’étape précédente.

Ensuite, extraire le jugement après le test en `afterTest` :

```go
func afterTest(state State, maxRepairs int) Step {
	if state.Result.Passed {
		return StepDone
	}
	if state.RepairCount >= maxRepairs {
		return StepFailed
	}
	return StepModel
}
```

Cette fonction lit les résultats obtenus et renvoie la position d'exécution suivante. Le test se termine si il réussit. Si le test échoue et que le nombre de corrections est épuisé, il se termine par une sortie d’échec. Dans les autres cas, on revient aux étapes du modèle.

Le jugement sur l’échec ou le succès du test est placé en premier, pour une raison spécifique. En supposant que la dernière correction autorisée réussit exactement, même si le nombre de corrections atteint la limite maximale, le programme doit accepter ce résultat. La limite de nombre de corrections empêche une nouvelle tentative de correction ; les tests qui ont déjà été passés permettent néanmoins la fin de cette étape de tâche.

## Exécuter chaque étape selon la position courante

C’est [`runGraph`](../code/control-flow/main.go#L128) qui est responsable de l’exécution de ces étapes. Il reçoit [Model](../code/control-flow/main.go#L107), [Tools](../code/control-flow/main.go#L109) et le nombre maximal de corrections, et les trois valeurs retournées sont l’état à la fin, l’enregistrement de la position d’exécution et les erreurs.

Regardons d’abord les deux étapes de génération et d’écriture. Les boucles et la structure `switch` de la fonction sont conservées, tandis que les branches à discuter plus tard sont omises par des commentaires. Ces deux segments de code font partie de la même fonction ; la version complète et exécutable se trouve sur le lien du code ci-dessus :

```go
func runGraph(model Model, tools Tools, maxRepairs int) (State, []Step, error) {
	state := State{Input: ModelInput{Requirement: "订单接口应接收页面提交的 product_id"}}
	var trace []Step
	if maxRepairs < 0 {
		return state, trace, errors.New("修复次数不能为负数")
	}
	next := StepModel
	for {
		trace = append(trace, next)
		switch next {
		case StepModel:
			state.Request = model(state.Input)
			next = StepWrite
		case StepWrite:
			if err := tools.Write(state.Request); err != nil {
				return state, trace, err
			}
			next = StepTest
		// StepTest、StepDone、StepFailed 和未知步骤分支见下段。
		}
	}
}
```

`next` était initialement `StepModel`. À chaque tour, les positions qui seront exécutées sont d’abord ajoutées dans `trace`, puis on entre dans la branche correspondante. `trace` est la liste de étapes stockée en mémoire pendant cette invocation ; après le retour de la fonction, l’appelant peut l’utiliser pour voir quelles positions le programme a réellement atteint. Le terme `write` dans les enregistrements indique simplement que le programme est entré dans une étape d’écriture, mais il faut regarder les erreurs retournées pour savoir si l’écriture a réussi. Les entrées actuelles du modèle, la requête à écrire et le résultat du test le plus récent sont stockés dans `state` ; `trace` ne conserve pas ces données, et `state` ne conserve pas non plus l’histoire complète de chaque tour.

La étape du modèle place la requête retournée dans `state.Request`, et only après l’écriture réussie, on définit `next` en `StepTest`. Si `tools.Write` renvoie une erreur, la fonction retourne immédiatement et ne teste pas plus un code qui n’a pas été mis à jour avec succès.

Ensuite, on déploie les tests, les corrections et les deux sorties. La fonction conserve la même structure externe, et les modèles déjà expliqués ainsi que les branches d’écriture sont représentés par des annotations :

```go
func runGraph(model Model, tools Tools, maxRepairs int) (State, []Step, error) {
	// 初始状态、参数检查和 next := StepModel 见上段。
	for {
		// trace 记录见上段。
		switch next {
		// StepModel 与 StepWrite 见上段。
		case StepTest:
			result, err := tools.Test()
			if err != nil {
				return state, trace, err
			}
			state.Result = result
			next = afterTest(state, maxRepairs)
			if next == StepModel {
				code, err := tools.Read(state.Request.Path)
				if err != nil {
					return state, trace, err
				}
				state.RepairCount++
				state.Input.Code = code
				state.Input.TestOutput = result.Output
			}
		case StepDone:
			return state, trace, nil
		case StepFailed:
			return state, trace, errors.New("修复次数已用完；任务未完成")
		default:
			return state, trace, fmt.Errorf("未知步骤：%s", next)
		}
	}
}
```

L'appel [`runTests`](../code/control-flow/main.go#L47) de [`tools.Test`](../code/control-flow/main.go#L124) dans les étapes de test exécute `go test`. Lorsqu'une assertion de test échoue, il renvoie des résultats avec `Passed=false` et `Output` ; lorsque la commande ne peut pas se démarrer, il renvoie `error` et l'exécution se termine immédiatement. `afterTest` choisit l'étape suivante en fonction de `Passed` et du nombre de corrections restantes. Si l'on veut revenir aux étapes de modèle pour effectuer des corrections, le programme lit le fichier `order.go` récemment écrit, met les code actuel et la sortie d'échec dans `state.Input`, et augmente le compteur de corrections. À la fin du branchement, `StepDone` renvoie un succès, tandis que `StepFailed` renvoie une erreur indiquant que la tâche n'est pas terminée.

Le cycle complet de génération, d’écriture, de test et de correction est illustré dans [Figure 2 du premier article](../assets/01-builder-loop.svg#fr). Ici, on montre séparément le jugement `afterTest` : il lit les résultats des tests et le nombre de corrections dans `State`, puis renvoie une `Step` indiquant la prochaine étape.

![afterTest : Selon que le test réussit ou échoue et le nombre de corrections, on renvoie StepFailed sur la gauche du nœud de décision, StepModel sur la droite, et StepDone lorsque le test réussit](../assets/02-after-test-routing.svg#fr)

*Figure 2 : Route conditionnelle après le test. `StepModel` signifie revenir à une étape existante du modèle, plutôt que de créer un nouveau nœud de modèle ; les échecs d’écriture et l’impossibilité de lancer les commandes renvoient directement une erreur, sans passer par les trois sorties normales ci-dessous.*

L'ordre d'exécution sur la figure 1 et le routage conditionnel sur la figure 2 correspondent individuellement au code précédent :

| Les relations sur l'image | Comment le programme s'exécute |
|---|---|
| Nœud de modèle en exécution | `case StepModel` appelle `model(state.Input)`, pour conserver la requête d'écriture retournée |
| Le modèle est ensuite enregistré dans un fichier | Définir `next` en `StepWrite`, et passer au branch d'écriture suivant |
| Exécuter les tests après la réussite de l’écriture | `tools.Write` ne renvoie aucune erreur, on définit donc `next` en `StepTest` |
| Terminé après la validation de l’essai | `afterTest` renvoie `StepDone`, la prochaine itération renvoie l’état, les enregistrements et `nil` |
| Correction après échec du test | `afterTest` renvoie `StepModel`, le programme complète l'entrée du modèle et augmente le nombre de corrections |
| Le nombre de réparations s'arrête lorsqu'il est épuisé | `afterTest` renvoie `StepFailed`, et la prochaine itération renvoie une erreur inachevée |

## Passer des branches écrites une à une à un graphe avec une boucle

On suppose qu’au maximum deux réparations sont autorisées, avec la génération initiale, on peut effectuer au total trois tests. Si chaque tentative est étudiée séparément, on peut dessiner un arbre : le premier test réussit et tout se termine, si cela échoue, on passe à la deuxième tentative ; si celle-ci échoue également, on passe à la troisième tentative.

![Le déploiement en arbre est corrigé au maximum deux fois, chaque test réussi se fait de gauche et les échecs se transmettent de droite pour la prochaine correction](../assets/02-unrolled-repairs.svg#fr)
*Figure 3 : Développement en arbre lors de deux réparations maximum. Trois tests utilisent le même programme de test, mais l’examen porte sur le code écrit à chaque fois.*

A chaque correction autorisée ajoutée, une nouvelle série d’appels à modèle, écritures et tests doit être ajoutée dans le arbre. Si les étapes répétées sont regroupées en un seul `StepModel`, `StepWrite` et `StepTest`, et si `StepTest` est redirigé vers `StepModel` lorsqu’un test échoue mais peut encore être corrigé, on obtient un graphe orienté cyclique. L’arbre de la Figure 3 n’a pas de cycle, tandis que les réseaux dans la Figure 4 utilisent la même série de positions d’exécution :

![Modèle, écriture, test utilisent le même groupe de nœuds, lors du échec du test mais possible réparation, le modèle est retourné sur la droite, lors du succès l’exécution se termine vers le bas, et lorsque le nombre est épuisé, un rapport d’échec est affiché sur la gauche](../assets/02-cyclic-control-flow.svg#fr)

*Figure 4 : Flux de contrôle après la fusion des étapes répétées. Les arêtes de retour permettent à un même nœud de modèle d’être exécuté plusieurs fois ; le nombre de corrections est stocké dans `State`.*

Après réutilisation du nœud, le nombre de fois et le contexte doivent être conservés. Sur la figure, il n’y a qu’un nœud `model`, mais dans les enregistrements d’exécution, plusieurs entrées `model` peuvent apparaître, chacune correspondant à une appel réelle. La première fois, il peut ne contenir que des exigences, tandis que la deuxième fois inclut le code actuel et les sorties d’échec. `State` permet aux appels du modèle de la deuxième fois d’obtenir ces nouveaux entrées ; `trace`, quant à lui, nous permet de voir que le programme retourne effectivement le modèle après les tests, avant d’être écrit et testé une nouvelle fois. La même figure peut gérer différents résultats d’exécution, et nous pouvons utiliser les enregistrements d’exécution pour distinguer chaque itinéraire réel parcouru.

## Regrouper la génération de code et les tests dans un sous-graphe

Lors de l’élaboration ultérieure du menu, des interfaces de commande et des pages pour les employés, il peut être nécessaire d’appliquer une série d’étapes telles que « générer ou modifier le code, écrire les fichiers, exécuter les tests, corriger en fonction des résultats des échecs ». Ce processus réutilisable peut être encapsulé dans un sous-système, et le flux parent transmet alors les besoins à réaliser, les fichiers permettant des modifications et les tests à exécuter pour cette fois.

Par exemple, cette appel exige la correction de l’interface de commande, permettant d’écrire dans `order.go` et d’exécuter les tests de l’interface. À l’avenir, lorsque le propriétaire demande de ajuster simultanément les menus et les montants des commandes, le flux parent pourra initier deux fois l’encodage et les tests : une fois en entrant le fichier de menu et les tests de menu, et une autre fois en entrant l’interface de commande et les tests de montants. Les deux appels utilisent les mêmes règles de génération, d’écriture, de test et de correction, mais les fichiers traités et les tests sont différents. Le sous-graphe ici représente un processus d’exécution réutilisable, mais ne correspond pas à une fonctionnalité spécifique du système de café APP.

![L'appel du flux parent pour le diagramme de codage et de test, le diagramme est arrêté à gauche du nœud de jugement tant qu’il n’est pas terminé, et continue à droite une fois terminé](../assets/02-subgraph-return.svg#fr)
*Figure 5 : Intégrer les règles de génération, d’écriture, de test et de réparation dans un nœud de sous-graphe. Le flux parent continue ou s’arrête en fonction des résultats retournés par le sous-graphe.*

Après que le processus parent lance une appel, il attend que le sous-processus renvoie les résultats. Lorsque le sous-processus termine l’encodage et les tests, le processus parent obtient les informations du fichier modifié et les résultats des tests, puis planifie les étapes de développement suivantes ; lorsque le nombre de corrections est épuisé, le sous-processus renvoie une information d’échec, et le processus parent arrête la tâche en conséquence. Le sous-processus doit encore conserver ses entrées, ses résultats de tests et le nombre de corrections à l’intérieur, tandis que le cycle est simplement placé dans des limites d’appel claires.

LangGraph permet de combiner des sous-graphes dans un graphe parent. Lorsque les graphes parent et fille partagent des champs de statut, les sous-graphes compilés peuvent être utilisés directement comme nœuds ; lorsque la structure entrée/sortie diffère, il est également possible de transformer l'entrée dans le nœud du graphe parent, appeler le sous-graphe, puis transformer le résultat reçu. Les limites spécifiques des statuts seront détaillées dans la mise en œuvre ultérieure. [Doculaire LangGraph Sous-graphes](https://docs.langchain.com/oss/python/langgraph/use-subgraphs)

## Du flux de contrôle au moteur d’exécution du graphe

Jusqu’ici, trois parties interagissant entre elles apparaissent dans le processus :

| Concept | Quoi conserver ou exécuter dans l'exemple actuel |
|---|---|
| State, état | Sauvegarder les entrées du modèle, les requêtes à écrire, les résultats de test les plus récents et le nombre de corrections, afin que les étapes suivantes puissent utiliser les informations laissées précédemment. |
| Nœud, nœud | Le nœud modèle génère une requête d'écriture, le nœud d'écriture met à jour le fichier, le nœud de test exécute les commandes et collecte les résultats |
| Bord, bord | Après la demande de génération du modèle, on entre dans l’écriture ; une fois l’écriture du fichier réussie, on entre dans le test ; les résultats du test déterminent si la tâche est terminée, si le modèle est corrigé ou si un rapport d’échec est produit. |

L’API de graphique de LangGraph décrit ces trois relations via State, Node et Edge. Dans les utilisations courantes de StateGraph, le node lit le state et renvoie une mise à jour ; en temps réel, les mises à jour sont fusionnées selon les conventions, puis les nodes suivants sont sélectionnés via des edges fixes ou conditionnelles. [LangGraph Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api)

Dans ce programme en langage Go, une boucle `switch` exécutée en ordre chronologique utilise des fonctions pour définir les opérations de nœuds et les règles de transition, et met à jour directement l’état local. Bien qu’il puisse déjà représenter des branches et des boucles, il ne comprend pas encore l’enregistrement des nœuds, la fusion des mises à jour d’état, le programmation parallèle ou la persistance. Plus tard, lors de la construction du constructeur, il sera nécessaire de modifier l’interface des commandes, ainsi que les menus et les pages du vendeur ; lorsque ces tâches doivent suivre les mêmes règles de progression, nous extrairons progressivement ces règles dans le runtime du graphe.

Le prochain article [《La répartition des responsabilités dans les systèmes d’agents : exécution, cadre et Harness》](03-runtime-framework-and-harness.md) suivra la même modification du document pour examiner séparément ce que le modèle renvoie, ce que les outils exécutent, comment le choix du prochain étape se fait pendant l’exécution, et observer à nouveau les demandes de fichiers rejetées.

[README correspondant : Flux de contrôle et parcours d'exécution](../code/control-flow/README.md) liste les méthodes d'exécution et les résultats des tests pour chaque parcours.
