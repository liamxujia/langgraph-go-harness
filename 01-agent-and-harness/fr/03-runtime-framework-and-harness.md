---
id: "runtime-framework-and-harness"
number: "03"
unit: "1"
unit_title: "Comment un Agent Harness exécute une tâche"
title: "Comment se répartissent les rôles entre moteur d’exécution, framework et Agent Harness"
author: "Liam Xu"
language: "fr"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-25"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Comment se répartissent les rôles entre moteur d’exécution, framework et Agent Harness

Construire un Agent Harness fiable en Go · Article 03 · [Sommaire de l’unité](README.md) · [Original en chinois](../zh/03-runtime-framework-and-harness.md)

Dans l’article précédent, le processus d’exécution du constructeur a été divisé en appels de modèle, écriture de fichiers et tests, et en fonction des résultats, il choisit entre terminer, corriger ou échouer. Cet article remplace le modèle simulé où les corrections ne sont effectuées qu’après la détection des erreurs par un modèle qui renvoie le code correct dès la première fois, puis fait demander au modèle d’écrire `staff.html`, ce qui n’est pas autorisé pour cette tâche, afin d’observer si la planification peut continuer et où la demande d’écriture est rejetée.

Lors du changement de modèle, `runGraph` doit savoir comment transmettre les exigences et comment obtenir les requêtes d'écriture. Lorsque les requêtes de modèle sont écrites dans `staff.html`, il faut vérifier si l'entrée d'écriture du fichier est dans les limites autorisées pour cette tâche. Deux changements se situent respectivement dans les conventions d'appel du modèle et l'entrée des outils ; le planificateur choisit ensuite la prochaine étape en fonction des outils et des résultats de test. En suivant ces codes, nous pouvons distinguer les responsabilités de l'exécution, du framework de développement et de Harness.

## L’interface du modèle définit les entrées et les sorties

Utilisez le type de fonction `Model` pour représenter un modèle :

```go
type Model func(ModelInput) WriteRequest
```

[`ModelInput`](../code/control-flow/main.go#L60) contient les exigences, le code actuel et les résultats des tests, tandis que [`WriteRequest`](../code/control-flow/main.go#L20) contient les chemins et le contenu des fichiers cibles. Une fonction qui utilise cette forme d'entrée et de sortie peut être transmise comme `Model` au programme d'exécution. C’est la convention d’appel entre le programme actuel et le modèle, que l’on peut également appeler le contrat du modèle.

Le modèle `repair` utilisé dans le article précédent fournira une interface de réparation basée sur les résultats des tests. Afin d’observer l’effet du modèle de substitution, cet article utilise plutôt le modèle `correct` qui renvoie correctement le code dès la première fois. [`selectModel`](../code/control-flow/main.go#L172) associe le nom de mode au modèle simulé correspondant. La structure de fonctions et de `switch` est conservée pour mettre en évidence les `correct` et `outside` comparés dans cet article, tandis que les autres modes peuvent être consultés dans le code source complet :

```go
func selectModel(mode string) (Model, error) {
	switch mode {
	// repair 和 broken 模式见完整源码。
	case "correct":
		return func(ModelInput) WriteRequest {
			code := strings.ReplaceAll(initialOrder,
				`const productField = "id"`,
				`const productField = "product_id"`)
			return WriteRequest{Path: "order.go", Content: code}
		}, nil
	case "outside":
		return func(ModelInput) WriteRequest {
			return WriteRequest{Path: "staff.html", Content: initialOrder}
		}, nil
	default:
		return nil, fmt.Errorf("未知模拟模型：%s", mode)
	}
}
```

`selectModel` renvoie une fonction. La branche `correct` remplace les noms de champs dans le code initial, puis renvoie la requête écrite dans `order.go`. La branche `outside`, quant à elle, demande délibérément d’écrire dans `staff.html` afin de vérifier si l’outil refuse les chemins out of bounds.

Dans le modèle `repair` de l’article précédent, le code n’est modifié qu’après recevoir le message “缺少 id” (manque d’id). Le modèle `correct` renvoie dès la première fois `order.go` corrigé, tandis que le modèle `outside` renvoie délibérément la requête écrite dans `staff.html`. La fonction d’exécution `run` sélectionne d’abord le modèle en fonction du nom, puis envoie la fonction renvoyée à `runGraph`. `runGraph` reçoit cette fonction et appelle uniformément `model(state.Input)` lors de l’exécution des étapes du modèle, sans nécessiter de branches d’exécution distinctes pour `repair`, `correct` ou `outside`. À la fin des tests, la fonction de routage `afterTest` ne regarde que `state.Result.Passed` et le nombre de corrections effectuées, afin de choisir si la tâche est terminée, de réappeler le modèle ou de signaler qu’elle n’est pas terminée.

Le contrat de modèle actuel ne permet que l’envoi d’une seule requête d’écriture de fichier à la fois. Plus tard, lors des appels au modèle réel via l’API du modèle, il sera nécessaire de gérer les échecs d’appel API, l’affichage en flux continu, ainsi que les requêtes de plusieurs outils en une seule fois. Les messages renvoyés par l’API du modèle doivent également être convertis en données comprenables par le programme ; cette conversion sera assurée par l’adaptateur de modèle qui sera présenté plus loin.

## Les interfaces des outils définissent l’accès au projet

Après que le modèle renvoie la requête, les opérations de fichier et les commandes de test sont exécutées par l'outil. Les capacités nécessaires à l'application actuelle, telles que écrire dans un fichier, lire un fichier par chemin et exécuter des tests, peuvent être représentées par l'interface `Tools` :

```go
type Tools interface {
	Write(WriteRequest) error
	Read(path string) (string, error)
	Test() (TestResult, error)
}
```

`Read` reçoit le chemin, permettant à l'appelant de choisir clairement de lire `order.go` ou `menu.html`. Le programme d'exécution utilise ces trois méthodes, sans avoir besoin de recomposer le répertoire projet à chaque appel. `Tools` est une interface qui définit les trois méthodes nécessaires à l'appelant ; `LocalTools` est le type spécifique pour stocker le répertoire du projet ouvert. Il implémente les signatures identiques de `Write`, `Read` et `Test`, ce qui permet de l'envoyer à `runGraph` en tant que `Tools`.

```go
type LocalTools struct{ Project *os.Root }

func (t LocalTools) Write(request WriteRequest) error {
	return writeFile(t.Project, request)
}
func (t LocalTools) Read(path string) (string, error) {
	code, err := t.Project.ReadFile(path)
	return string(code), err
}
func (t LocalTools) Test() (TestResult, error) {
	return runTests(t.Project.Name())
}
```

Lors de l'appel à `LocalTools.Write`, la requête est transmise à `writeFile`; lors de l'appel à `LocalTools.Read("order.go")`, la méthode lit l'interface d'ordre dans le projet actuel; lors de l'appel à `LocalTools.Test`, la méthode lance les commandes de test dans le répertoire du projet. Ce sont des méthodes définies dans `LocalTools` dans le langage Go : le modèle ne propose que le contenu de modification, tandis que la lecture, l'écriture et les tests sont exécutés par le code de la méthode.

![runGraph utilise l’interface Tools pour écrire, lire ou tester des méthodes, LocalTools transmet les appels aux opérations de fichiers de projet et aux commandes de test](../assets/03-tool-dispatch.svg#fr)

*Figure 1 : Corrélation entre les méthodes d’outil et les opérations réelles. Les trois colonnes indiquent des appels différents, mais ne signifient pas qu’ils se déroulent simultanément ; dans cet exemple, le code actuel est lu lorsque la correction est nécessaire.*

L’interface `Tools` indique quelles méthodes et leurs paramètres existent, mais ne spécifie pas quels fichiers peuvent être modifiés. Une fois la requête d’écriture envoyée à `LocalTools.Write`, le mécanisme `writeFile` appelé par celui-ci vérifie les chemins, avant de décider si le fichier doit être écrit.

## Le moteur d’exécution fait avancer le programme d’une étape à l’autre

Dans la section précédente, nous avons abordé « comment appeler les modèles et les outils ». Il reste maintenant à planifier l’ordre d’appel. `runGraph` stocke l’emplacement de l’exécution dans `next`, exécute la branche `switch` correspondante, et choisit ensuite les étapes suivantes en fonction des résultats retournés.

Après le test, `afterTest` est détaillé dans le dernier article : il lit `state.Result.Passed` et le nombre de corrections, puis renvoie un résultat indiquant si la tâche s'est terminée, a échoué ou a appelé à nouveau le modèle. La fonction n'a pas besoin de lire les demandes d'ordre ni de vérifier si le numéro de café est correct. Actuellement, `TestSubmitOrder` soumet `product_id=americano`, vérifie que la réponse est HTTP 200 et que le contenu est `americano` ; `afterTest` reçoit uniquement ces résultats synthétiques indiquant le succès ou l'échec.

On peut distinguer deux points d'appel : [`order_test.go`](../code/control-flow/testdata/order_test.go.txt) soumet les commandes et vérifie la réponse HTTP pour déterminer si le comportement de l'interface est conforme ; [`runTests`](../code/control-flow/main.go#L47) lance `go test`, transforme les sorties du commande et les résultats d'exécution en `TestResult`, puis les transmet au programme de planification. `Tools.Test` est l'entrée pour les commandes de test, et les assertions commerciales spécifiques sont écrites dans les fichiers de test exécutés.

![runGraph appelle l'outil de test, go test exécute les assertions métier, runTests collecte les résultats, puis afterTest choisit si le test est terminé, corrigé ou échoué. L'erreur est renvoyée directement lorsque l'ordre ne peut pas se démarrer.](../assets/03-test-result-routing.svg#fr)

*Figure 2 : L’test de fonctionnement détermine si l’interface satisfait les exigences, `runTests` collecte les résultats d’échec et les sorties, et `afterTest` choisit la prochaine étape en fonction de ceux-ci. Le commande ne renvoie pas d’erreur directement lorsqu’elle ne peut pas se démarrer.*

Ajouter des tests pour « les commandes non payées ne peuvent pas entrer dans la file de production », et le fichier de test contiendra de nouvelles opérations de commande et des assertions. `afterTest` peut encore utiliser les résultats de succès ou d’échec, en choisissant entre terminer, corriger ou arrêter. Le `runGraph` actuel conserve le `State`, appelle les modèles et les outils, puis progresse vers l’étape suivante en fonction des résultats de `afterTest`, ce qui illustre l’**exécution et le planning** responsables au moment de l’exécution. Le programme qui regroupe les étapes d’exécution, le choix des nœuds suivants et les règles de transfert de statut est ce que l’on appelle le Runtime.

## Le framework fournit les conventions d’appel et les adaptateurs

`Model` fait que `repair`、`correct` et `outside` utilisent la même forme d'entrée et de sortie, tandis que `Tools` définit les méthodes nécessaires pour `runGraph`. Au démarrage, on peut choisir `correct` pour passer la première test ; ou bien `outside` pour observer comment `LocalTools.Write` rejette la demande d'écriture dans `staff.html` via `writeFile`. `runGraph` ne change pas l'ordre des appels en fonction de ces deux modèles, et ces conventions de type évitent de devoir écrire un code de planification distinct pour chaque modèle.

Lors de l'intégration d'un modèle réel, un adaptateur de modèle peut être ajouté. Le constructeur peut préparer les entrées du modèle en se basant sur les besoins du propriétaire, le code du projet actuel et les résultats de tests, et déclarer une outil de écriture de fichier indiquant l'opération, avec une structure de paramètres définissant les deux champs `path` et `content`. L'adaptateur est chargé de convertir ces informations en requêtes que l'API du modèle cible peut recevoir, puis de transformer la réponse en `WriteRequest` compris par le constructeur.

Par exemple, pour les appels de fonctions via l'API OpenAI Responses, l'`output` peut contenir des entrées avec `type` égal à `function_call`, contenant le nom de la fonction, les paramètres en format JSON et l'identifiant d'appel. L'adaptateur doit vérifier le nom de la fonction, analyser les paramètres, et insérer respectivement `path` et `content` dans `WriteRequest.Path` et `WriteRequest.Content`. [Documentation des appels de fonctions OpenAI](https://developers.openai.com/api/docs/guides/function-calling)

Si le nom de fonction n'est pas supporté, les paramètres ne peuvent pas être déduits ou il manque une path, l'adaptateur doit renvoyer une erreur plutôt que de la transmettre à l'outil de fichier pour poursuivre l'exécution. Une réponse peut contenir plusieurs appels de fonction ; lors d'une réponse en flux, les paramètres JSON d'un même appel peuvent arriver par morceaux. L'adaptateur doit collecter ces fragments par appel, et après que tous les paramètres soient reçus, il doit alors déduire et vérifier la demande d'écriture complète, sans pouvoir transmettre directement les fragments reçus en cours de route à l'outil de fichier. Les conventions d'appel des modèles réels impliquent donc également l'indication d'erreurs API, plusieurs demandes d'outils, ainsi que l'assemblage et les demandes déjà terminées dans une sortie en flux. [Description des appels de fonction en flux d'OpenAI](https://developers.openai.com/api/docs/guides/function-calling#streaming)

Types de messages, déclarations d'outils, adaptateurs de modèles, ainsi que les fonctions qui assemblent les modèles et les outils pour créer des processus exécutables, peuvent tous devenir des composants de développement réutilisables. Par exemple, la fonction créant le processus peut recevoir un `Model`, des `Tools` et une limite de correction, puis assembler et retourner un programme exécutable. [`run`](../code/control-flow/main.go#L196) est une fonction d'initialisation d'une tâche, qui sélectionne le modèle, prépare les projets et les fichiers de test, et envoie `LocalTools` ainsi que la limite de correction à `runGraph` pour exécution. Ce qu’elle prépare est le menu fixe et les fichiers de test de cet exemple, et non l’entrée du framework réutilisable pour différentes tâches.

![main transmet le mode du modèle et la limite de réparation, run sélectionne le modèle, crée le projet, prépare le menu et les fichiers de test, et finalement confie le modèle et LocalTools à runGraph](../assets/03-run-assembly.svg#fr)

*Figure 3 : `run` prépare une tâche et appelle `runGraph`. Seule l'ordre principal de préparation est montré ici ; les retours d'erreur pour chaque étape se trouvent dans le code source complet.*

Il organise les entrées et sorties du modèle, les méthodes d’utilisation des outils, ainsi que la manière dont le modèle et les outils s’intègrent dans le processus d’exécution, en formant des conventions et des composants utiles pour différentes tâches. Les développeurs peuvent intégrer des modèles et outils spécifiques selon ces conventions, sans avoir besoin de réorganiser l’ordre des appels pour chaque combinaison. Les outils de développement formés autour de ces conventions d’appels et de composants réutilisables sont le Framework dont il est question ici.

## Le Harness applique les contraintes de la tâche pendant l’exécution

Après avoir défini la manière d’appel des modèles et des outils, il est nécessaire de spécifier ce que peut faire une tâche. Dans cet exemple, on permet d’actualiser `menu.html` et `order.go` du projet, donc la fonction d’écriture compare le chemin de requête avec ces deux valeurs permises avant d’appeler `project.WriteFile` :

```go
func writeFile(project *os.Root, request WriteRequest) error {
	if request.Path != "menu.html" && request.Path != "order.go" {
		return fmt.Errorf("不允许修改文件：%s", request.Path)
	}
	return project.WriteFile(request.Path, []byte(request.Content), 0o644)
}
```

Cette comparaison porte sur les chemins relatifs complets. La demande du modèle simulé doit écrire dans `staff.html`, mais dans cette tâche, on ne permet que de modifier `menu.html` et `order.go`. Par conséquent, `writeFile` renvoie "Impossible de modifier le fichier" avant l’écriture. Même si un fichier se trouve dans le répertoire du projet, cela ne permet pas de contourner la portée autorisée de cette tâche.

Pour les chemins déjà autorisés, `os.Root` empêche également les opérations de fichiers de dépasser le répertoire du projet. L'appel à la méthode `Root` est exécuté par la bibliothèque standard de Go, et la comparaison de chemins dans `writeFile` est une règle ajoutée par le constructeur pour cette tâche. Le premier limite les répertoires accessibles, tandis que le second limite les fichiers modifiables dans ces répertoires. Dans cet exemple, `LocalTools.Read` peut lire les fichiers dans le projet spécifiés par l'appelant, et `LocalTools.Write` ne accepte que les deux chemins d'écriture mentionnés ci-dessus. Le constructeur peut indiquer dans les entrées du modèle : « Cette fois, on modifie uniquement `order.go` », mais il est toujours nécessaire que chaque demande d'écriture réelle passe par `LocalTools.Write`, qui appelle `writeFile` pour vérifier les chemins. [Opérations de fichiers dans le cadre des répertoires Go](https://pkg.go.dev/os#Root)

Le nombre de réparations est une autre contrainte. Le programme d'initialisation prend la limite maximale via `-max-repairs` et la transmet à `runGraph` ; après chaque échec de test, `afterTest` compare le nombre déjà utilisé avec la limite maximale pour décider si le modèle peut être appelé à nouveau. La plage des chemins s'exécute à l'entrée d'enregistrement, et la limite maximale de réparations est déterminée lors du choix du prochain étape.

Lors de l'initialisation, `run` choisit le modèle de simulation en fonction de `-model`, crée un projet temporaire et écrit les fichiers de test, puis transmet `LocalTools` et la limite de réparation à `runGraph`. `runGraph` renvoie l'état, le trajet d'exécution et les erreurs, et `main` affiche ces résultats. Un système qui connecte les modèles, les outils, l'état des tâches et l'environnement de fonctionnement afin que ces composants s'exécutent ensemble conformément aux exigences de la tâche, est appelé dans cette série Agent Harness. [LangChain Agent Harness description](https://docs.langchain.com/oss/python/langchain/overview)

Dans cette programmation, `Model` et `Tools` définissent comment appeler les composants ; `runGraph` organise l'ordre d'exécution ; `writeFile` refuse les chemins interdits ; `afterTest` empêche les corrections dépassant les limites. Le constructeur organise ces parties pour former un petit Harness. Une fois le propriétaire vérifié, il est nécessaire de conserver la version à vérifier et d'attendre la décision du propriétaire ; ce n'est qu'après avoir accepté cette version que le processus de publication suivant commence.

## Le lien entre LangGraph et LangChain

Runtime, Framework et Harness sont des noms de responsabilités utilisés pour observer un ensemble de programmes ; on ne peut pas déterminer simplement à partir de ces noms quels paquets dépendent des autres. Par exemple, dans la version officielle, LangGraph fournit les capacités d'exécution de graphiques ; l’Agent de LangChain est basé sur LangGraph et utilise ses capacités d’exécution persistante et d’intervention humaine. Les utilisateurs peuvent utiliser directement LangGraph ou utiliser ces capacités via l’Agent de LangChain. [Aperçu de LangGraph](https://docs.langchain.com/oss/python/langgraph/overview)

Ces noms ne constituent pas non plus des catégories exclusives. Par exemple, LangChain fournit des composants et des méthodes d'appel au niveau du framework, et son `create_agent` est également appelé officiellement le Harness minimal configurable, car il a combiné les modèles, les outils, les prompts et les middleware pour créer un Agent exécutable. Lors de la discussion sur les programmes en langage Go, nous indiquons également quelle section de code conduit les étapes, adapte le modèle ou respecte les contraintes d'exécution, afin que les responsabilités correspondent à l'action réelle. [LangChain Overview](https://docs.langchain.com/oss/python/langchain/overview)

## Suivre un appel pour distinguer trois responsabilités

Maintenant, on peut associer une modification d’un fichier à un code spécifique :

| Position d'exécution | Code actuel | Choses responsables |
|---|---|---|
| Préparer la tâche | `run` | Choisir le modèle, ouvrir le projet, introduire la limite maximale de correction |
| Mode d'appel des composants de convention | `Model`、`Tools` | Définir les entrées et sorties du modèle, ainsi que la méthode pour appeler les commandes de lecture et écriture et de test ; les assertions métier se trouvent dans `order_test.go` |
| Étapes de progression | `runGraph`、`afterTest` | Appeler la étape actuelle, déterminer l’étape suivante en fonction des résultats |
| Contrôler l'écriture réelle | `writeFile` | Vérifier la plage d’autorisation, puis mettre à jour le fichier de projet |
| Obtenir les résultats des tests | [`runTests`](../code/control-flow/main.go#L47) | Compilation de l'interface, exécution des tests, collecte des sorties |

Cette répartition des tâches nous indique où les modifications devront être apportées : remplacer `repair` par `correct`, et ne pas modifier `runGraph`. Lors de l’intégration du modèle réel, le `Model` actuel ne renvoie que `WriteRequest`, ce qui empêche d’indiquer les erreurs d’appel de l’API du modèle. Il est donc nécessaire d’étendre les conventions d’appel ; l’adaptateur est chargé de convertir les requêtes et réponses API en données conformes à ces conventions. Pour les fichiers permettant des écritures modifiables, il faut modifier les règles de chemin de `writeFile`. Le nombre de corrections est fourni par les paramètres de démarrage, et il est encore déterminé par `afterTest` si les corrections peuvent continuer. La sélection du modèle, l’ordre d’exécution et les droits des outils peuvent donc être ajustés séparément.

En modifiant l’interface de commande de cet ordre, on peut voir comment le modèle soumette une demande d’écriture, comment les outils modifient les fichiers et exécutent des tests, et comment `runGraph` progresse en fonction des résultats. Ensuite, nous commencerons par State, Node et Edge, afin de transformer le processus actuel qui dépend de variables locales en règles d’exécution de graphique manipulables.

## Code des exemples

- [Article 01 : Écriture de fichiers, tests et corrections](../code/first-builder/README.md)
- [Article 02–03 : Flux de contrôle et responsabilités d’exécution](../code/control-flow/README.md)
