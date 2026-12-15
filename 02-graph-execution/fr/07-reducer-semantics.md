---
id: "reducer-semantics"
number: "07"
unit: "2"
unit_title: "Suivre l’exécution d’un graphe"
title: "Comment un Reducer fusionne les changements d’état : remplacement, ajout et conflits"
author: "Liam Xu"
language: "fr"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-30"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Comment un Reducer fusionne les changements d’état : remplacement, ajout et conflits

Construire un Agent Harness fiable en Go · Article 07 · [Sommaire de l’unité](README.md) · [Original en chinois](../zh/07-reducer-semantics.md)

Le constructeur a de nouveau testé l’interface d’ordre corrigée et a obtenu de nouveaux résultats. À ce stade, `Result` dans le State doit conserver le dernier test, et les anciens résultats échoués peuvent être supprimés. Le même code d’interface doit également passer par l’inspection des champs et l’inspection de l’état de réponse. Pour voir ces deux résultats dans la prévisualisation du formulaire de commande, le constructeur doit conserver les deux rapports.

Après avoir inséré le rapport de vérification des champs dans la liste, on peut le remplacer par un rapport de vérification de l’état de réponse, et seule la dernière ligne est visible. À l’inverse, en ajoutant chaque résultat de test, les routes suivantes ne peuvent pas être déterminées directement par `Result.Passed`. Les informations stockées dans les champs déterminent comment elles reçoivent les mises à jour.

## Passer du remplacement d’un résultat à l’ajout de rapports

Les expériences précédentes ont défini trois états : `Result` stocke le résultat du test dernier, `RepairCount` stocke le nombre de réparations, et `Reports` stocke les rapports d’inspection. Le nœud retourne les résultats de cette fois via `Update`, voir [State et Update](05-state-and-update.md#state-replacement).

Pour `Result`, une mise à jour complète est effectuée. Par exemple, la valeur ancienne est `TestResult{Passed: false, Output: "缺少 id"}`, et la valeur nouvelle est `TestResult{Passed: true, Output: "ok"}`. Après l’application de la mise à jour, l’état conserve uniquement cette dernière valeur. Cela correspond bien à l’usage de “résultats d’essai récents”.

Pour `Reports`, nous voulons conserver la liste ancienne et ajouter les éléments nouveaux. Le `applyUpdate` de l'article 05 a déjà appliqué cette règle en utilisant `append`. Les valeurs anciennes des champs reçus et la fonction de calcul du nouveau valeur sont appelés Reducer. En exprimant la règle sous forme de relations, on peut la lire comme suit :

```text
覆盖：新测试结果 = 本次交回的测试结果
追加：新报告列表 = 已有报告列表 + 本次新增报告
```

LangGraph définit le Reducer en fonction du état ; si aucune spécification n’est donnée, on utilise la superposition. Par conséquent, un champ de liste ne sera pas automatiquement ajouté simplement parce que son type est une liste ; il est nécessaire d’indiquer explicitement la manière de fusion. [Description du Reducer de LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api#reducers)

Dans `Reports`, il y a déjà une trace de « démarrage de vérification ». Ensuite, deux `Update` prédéfinis simulent chacun une vérification des champs commande et une vérification de l’état de réponse, afin de générer deux rapports.

```go
state := State{Reports: []string{"开始检查"}}
updates := []Update{
	{Reports: []string{"订单字段检查：通过"}},
	{Reports: []string{"响应状态检查：通过"}},
}
```

## Que se passe-t-il si deux nœuds écrivent dans le même champ à valeur unique ?

En supposant que la vérification des champs de commande est réussie, la vérification de l’état de réponse échoue. Si les deux nœuds enregistrent leurs conclusions dans `Result`, lequel devrait être conservé ?

Si on couvre simplement en ordre décroissant, l’actualisation qui se trouve en arrière se détermine comme valeur finale. Cependant, l’ordre dans la liste ne exprime pas la règle concernant si « l’interface entière est activée ». Même si on verrouille l’opération d’attribution pour éviter que deux écritures modifient simultanément la mémoire, cela ne précise toujours pas quelle conclusion doit être adoptée.

Cela diffère de l’écriture une fois avant et une fois après la correction du même nœud de test. Ce dernier se produit en deux cycles exécutés séquentiellement, et le dernier représente bien un test mis à jour ; les deux résultats de l’un premier appartiennent à la même série de tâches, sans relation de “le cycle suivant est plus récent que le précédent”. Ici, les tâches collectées et fusionnées ensemble sont appelées un cycle ; l’article suivant expliquera comment ils sont divisés pendant l’exécution.

Dans LangGraph, si aucun Reducer n’est spécifié pour un champ, deux nœuds qui mettent à jour ce champ en même temps entraîneront le `INVALID_CONCURRENT_GRAPH_UPDATE`. [Conflit d’actualisation en même tour de LangGraph](https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CONCURRENT_GRAPH_UPDATE)

Dans l'exemple Go, `Result` et `RepairCount` reçoivent chacun au maximum un update par round. Les rapports des deux vérifications peuvent être stockés par champ, et dans cet exemple, ils sont ajoutés séparément à la même liste `Reports`.

Si l'on souhaite un regroupement automatique, chaque rapport peut indiquer le nom de la vérification avec `Name`, et si elle a été réussie avec `Passed`. La vérification des champs de commande et la vérification de l'état de réponse doivent être réussies pour que tout soit conforme.

<a id="merge-round-updates"></a>

## Comment fusionner les mises à jour d’un même tour ?

L'exemple Go définit `applyRoundUpdates`, et les `Update` reçus par chaque nœud de cette itération sont appliqués à la copie `next` du `State` au début de l’itération. Lors de la fusion réussie, la fonction renvoie `next`. Si on constate que deux nœuds écrivent tous deux `Result` ou `RepairCount`, elle renvoie l’état original et l’erreur. [Source du code de la fonction de fusion](../code/graph-semantics/main.go#L112)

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

Deux variables booléennes indiquent si la écriture du champ correspondant a été reçue lors de cette itération. Elles sont initialisées à `false` à chaque appel, ce qui ne empêche pas une nouvelle mise à jour du même champ dans la prochaine itération. Même si la valeur retournée par le deuxième nœud dans cette itération est identique à celle du premier, la deuxième écriture est toujours rejetée : la règle vérifie le nombre d'écritures, et non si les valeurs sont différentes.

La fonction d’expérience `demoReducer` transmet le `state` préparé et deux rapports à `applyRoundUpdates`. Après une fusion réussie, elle affiche `next.Reports`. [Code source d’exemple](../code/graph-semantics/main.go#L225)

```go
next, err := applyRoundUpdates(state, updates)
if err != nil {
	panic(err)
}
fmt.Printf("合并：%s\n", strings.Join(next.Reports, " | "))
```

L’« inspection initiale » reste en premier position de la liste, et deux mises à jour sont ajoutées successivement après, donc le résultat est :

```text
合并：开始检查 | 订单字段检查：通过 | 响应状态检查：通过
```

Préparez deux nouvelles mises à jour du `Result`. Utilisez les textes de sortie `A` et `B` pour les distinguer ; ici, nous ne nous intéressons pas aux résultats spécifiques des tests, mais plutôt à ce qui se passe lorsque deux valeurs sont écrites dans un même champ. La appel suivante continue de passer une `state` initialement contenant seulement « démarrage de vérification ».

```go
a, b := TestResult{Output: "A"}, TestResult{Output: "B"}
_, err = applyRoundUpdates(state, []Update{{Result: &a}, {Result: &b}})
fmt.Printf("冲突：%v\n", err)
```

`applyRoundUpdates` écrit `a` dans `next.Result`, et met `resultWritten` à `true`. Lorsqu’il traite `b`, il constate que cette itération a déjà été écrite dans `Result`, donc il retourne l’état original et l’erreur. `demoReducer` reçoit cette erreur via `err` et la affiche.

```text
冲突：同一轮有多个节点写入 Result
```

## L’ordre d’ajout influe sur la liste obtenue

Dans l'expérience Go, `updates[0]` est le rapport des champs de commande et `updates[1]` est le rapport de l'état de réponse. `applyRoundUpdates` parcourt la séquence de toutes les fois, ajoutant chaque rapport à la fin de la liste. La deuxième appel passe par `[]Update{updates[1], updates[0]}`, donc cette fois, le rapport d’état de réponse est ajouté d’abord. [Code d’échange des deux mises à jour](../code/graph-semantics/main.go#L236)

```text
交换更新顺序：开始检查 | 响应状态检查：通过 | 订单字段检查：通过
```

Lors de la composition, nous nommons le nœud de vérification des champs d'ordre `a_fields` et celui de vérification de l'état de réponse `z_status`, puis nous les connectons séparément depuis le même point de départ. Lors de la préparation de la tâche de cette étape, LangGraph génère une **traversée de tâche** pour chaque vérification en fonction de la méthode d'activation et du nom du nœud. Une fois les deux vérifications terminées, les mises à jour sont effectuées selon ces deux trajets lors de l'exécution. Comme les deux nœuds sont activés par des arêtes fixes, et que seuls les noms de nœuds diffèrent dans le trajet, le rapport contenant `a_fields` est ajouté en premier selon l'ordre du dictionnaire. [Lieu où la traversée de tâche est générée pendant l'exécution](https://github.com/langchain-ai/langgraph/blob/1.3.0/libs/langgraph/langgraph/pregel/_algo.py#L461) · [Lieu où les mises à jour de fin de tour sont appliquées](https://github.com/langchain-ai/langgraph/blob/1.3.0/libs/langgraph/langgraph/pregel/_algo.py#L241)

Dans la même figure, on modifie seulement l'ordre d'achèvement des deux nœuds, tandis que l'ordre des deux rapports reste inchangé. Les noms des nœuds sont changés en `z_fields` et `a_status`. L'inspection de l'état de réponse est toujours exécutée en premier, mais le rapport d'état de réponse apparaît en premier cette fois-ci. L’interface publique de LangGraph ne garantit pas que les mises à jour parallèles sont classées par nom de nœud. Si la page exige que le rapport des champs d'ordre soit toujours en premier, le constructeur doit spécifier clairement cet ordre lors de l'affichage. [LangGraph Branches parallèles et ordre des résultats](https://docs.langchain.com/oss/python/langgraph/graph-api-control-flow#run-graph-nodes-in-parallel)

## Que se passe-t-il si l’on ajoute une liste vide ou deux fois le même rapport ?

Partant du même état des trois rapports existants, l'expérience a appelé `applyUpdate` deux fois. Une fois avec une liste vide, l'autre fois avec un rapport de vérification des champs des commandes déjà enregistrées. [Code source des deux appels](../code/graph-semantics/main.go#L241)

```text
追加空列表后 3 条；重复追加字段报告后 4 条
```

Les trois rapports originaux ont été conservés lors des deux appels. Après le deuxième appel, « Vérification des champs de commande : passé » apparaît deux fois, car `append` les ajoute un par un, même si le contenu des rapports est identique.

Maintenant, les rapports des deux vérifications peuvent être combinés selon le plan prévu, et les conflits dans les champs à valeur unique entraînent une échec explicite. Cependant, lors de la deuxième vérification, est‑il possible de voir les rapports reçus par la première vérification ? [Prochain article](08-super-step.md) décrira, au cours d’une série complète, la relation entre l’lecture des entrées par les nœuds, la collecte des mises à jour et la génération de l’état suivant.

[README correspondant : Expériences de couverture, d’ajout et de conflit](../code/graph-semantics/README.md#运行) présente les résultats d’exécution pour la fusion des rapports, l’échange de l’ordre, les mises à jour vides et les ajouts répétés.
