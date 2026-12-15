---
id: "why-langgraph-and-go"
number: "01"
unit: "1"
unit_title: "Comment un Agent Harness exécute une tâche"
title: "De LangGraph à Go : comment un Agent Harness exécute une tâche"
author: "Liam Xu"
language: "fr"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# De LangGraph à Go : comment un Agent Harness exécute une tâche

Construire un Agent Harness fiable en Go · Article 01 · [Sommaire de l’unité](README.md) · [Original en chinois](../zh/01-why-langgraph-and-go.md)

Ouvrez l’application sur votre téléphone, ajoutez un americano au panier et payez. Quand votre numéro s’affiche, passez au comptoir récupérer votre café et savourez la première gorgée. Pour le client, la commande tient en quelques gestes. De son côté, l’application présente d’abord la carte du café et les options disponibles, puis calcule le montant en fonction des choix du client. Dès qu’elle reçoit la confirmation du paiement, elle place la commande dans la file de préparation du café. Quand le barista a terminé, elle indique que la boisson est prête à être retirée.

Imaginons que le propriétaire d’un café veuille développer avec l’IA une application où les clients passent commande et où le personnel traite les commandes. Par où commencer ? Il peut d’abord écrire ce qu’il attend de l’application.

> Les clients peuvent consulter la carte, choisir un café et passer commande. Le personnel voit les commandes réglées, prépare les cafés et indique quand ils sont prêts à être retirés.

À partir de ces exigences, le modèle d’IA peut générer le code des écrans et de l’API. Il reste à écrire ce code dans les fichiers du projet, à compiler et à lancer l’application, puis à tester si un client peut aller au bout de sa commande. En cas de problème, il faut transmettre le message d’erreur au modèle pour qu’il corrige le code.

Pour développer l’application avec l’IA, il faut donc un programme qui relie ces opérations. Il doit savoir ce que le modèle a généré, si les fichiers ont bien été écrits et quelle erreur le test a détectée. Il peut alors choisir la suite. Voyons comment s’enchaînent les appels au modèle, les modifications de fichiers et les tests, et comment le résultat d’une étape parvient à la suivante.

Dans cette série, nous écrirons en Go un programme qui s’appuie sur l’IA pour créer l’application de commande à partir des besoins du propriétaire. Il reprendra ensuite le projet existant pour ajouter une fonctionnalité ou corriger un défaut. Nous nous inspirerons de la façon dont LangGraph organise les étapes et transmet leurs résultats, en écrivant le code Go au fur et à mesure que les problèmes se présenteront.

## Écrire le code généré par le modèle dans les fichiers du projet

Pensez d’abord au processus de développement initial. Le propriétaire de l’établissement écrit « Les clients peuvent commander un café ». Pour transformer cette phrase en une fonction utilisable, il est nécessaire d’ajouter des détails concernant les actions spécifiques du client au cours du processus de commande.

Après que le client ouvre le menu, il voit d’abord le nom et le prix du café. Après avoir choisi le café, il accède à la page des produits pour sélectionner les spécifications. Lors de la soumission de la commande, l’interface de commande doit enregistrer le produit et les spécifications choisis ; une fois le paiement effectué, le personnel peut voir cette commande sur la page de préparation, et préparer le café conformément aux exigences indiquées dans la commande.

Supposons que le modèle ait déjà généré le code de la page de menu en fonction des besoins. Pour intégrer cette page dans le projet, il faut également déterminer où stocker le fichier, puis insérer le code. Le programme responsable du développement peut fournir un outil de écriture de fichiers : il reçoit le chemin et le contenu du fichier, effectue l’écriture, puis renvoie un résultat de succès ; si l’exécution échoue, il indique la raison de l’échec.

Insérez d'abord les informations nécessaires pour l'écriture unique dans la structure `WriteRequest`. `Path` indique le chemin du fichier dans le projet, et `Content` contient le code à écrire. Le `menuRequest` suivant renvoie une demande prête à l'emploi, ce qui équivaut à fixer d'abord la sortie de la modèle :

```go
type WriteRequest struct {
	Path    string
	Content string
}

func menuRequest() WriteRequest {
	return WriteRequest{
		Path: "menu.html",
		Content: `<h1>咖啡菜单</h1>
<form action="/orders" method="post">
  <button name="product_id" value="americano">美式 18 元</button>
</form>`,
	}
}
```

Cette page contient d’abord juste une tasse d’americano. Lorsque vous cliquez sur le bouton, le formulaire envoie `product_id=americano` à `/orders`. Le code de la page et les chemins des fichiers ont déjà été préparés, mais en appelant `menuRequest`, on obtient uniquement une seule donnée, qui n’a pas encore été écrite dans le fichier.

Le modèle peut soumettre une demande d'enregistrement de fichier dans l'output, indiquant le chemin cible et le contenu du fichier. Lorsque le programme reçoit la demande, il vérifie d'abord si le chemin appartient au projet actuel et si l'enregistrement est autorisé, puis il appelle l'outil de fichiers. Une fois le fichier sauvegardé avec succès, le programme transmet les résultats au modèle, qui peut alors, en fonction du travail accompli, continuer à générer des interfaces de commande ou demander à consulter les fichiers d'autres projets. [LangGraph Workflow et Document sur l'Agent](https://docs.langchain.com/oss/python/langgraph/workflows-agents)

Le mécanisme de écriture `writeFile` peut être réécrite comme suit. Pour l’instant, seules les page de menu `menu.html` et l’interface de commande `order.go` peuvent être mises à jour :

```go
func writeFile(project *os.Root, request WriteRequest) error {
	if request.Path != "menu.html" && request.Path != "order.go" {
		return fmt.Errorf("不允许修改文件：%s", request.Path)
	}
	return project.WriteFile(request.Path, []byte(request.Content), 0o644)
}
```

Ici, `project` est le dossier du projet ouvert par `os.OpenRoot`, et les opérations de fichiers se déroulent à partir de ce dossier. La fonction vérifie d’abord le nom du fichier permettant l’écriture, puis envoie le contenu à `WriteFile`. Un retour `nil` indique une écriture réussie ; lorsqu’un erreur est renvoyée, le programme qui appelle cette fonction peut savoir que l’écriture n’a pas été effectuée. `Root.WriteFile` utilisé dans cet exemple est disponible depuis Go 1.25, et l’exécution du programme associé nécessite Go 1.25 ou une version plus récente. [Document sur les opérations de fichiers en Go](https://pkg.go.dev/os#Root.WriteFile)

Si le modèle a besoin de consulter du code existant, le programme peut également fournir des outils de lecture de fichiers. Les outils de lecture renvoient le contenu des fichiers selon les chemins, afin que le modèle puisse continuer à modifier en fonction du code réel présent dans le projet. La lecture et l’écriture de fichiers ont des entrées, des opérations et des résultats clairs ; le programme chargé du développement relie les demandes du modèle aux appels correspondants des outils.

Ce programme chargé de générer et de maintenir le code du projet est le constructeur d’applications IA que cette série vise à créer, appelé plus simplement « constructeur ». L’application de commande de café gère les commandes des clients, tandis que le constructeur est responsable du développement de cette application. La figure 1 montre une écriture de fichier réalisée en trois canaux, et, dans l’ordre de la haut vers le bas, montre ce qui se transmet entre le constructeur, le modèle et les outils de fichiers.

![Le constructeur fournit les exigences au modèle, le modèle renvoie le code de menu et les requêtes d'écriture ; le constructeur vérifie ensuite et appelle l'outil de fichier, puis transmet les résultats d'écriture au modèle](../assets/01-write-sequence.svg#fr)
_Figure 1 : Le modèle envoie une demande d’écriture de fichier, le constructeur vérifie et appelle l’outil, puis renvoie les résultats au modèle. Les flèches pliées indiquent que le modèle ou l’outil renvoient des résultats._

Les cercles au sommet des trois voies indiquent les participants ; les cercles clairs dans la voie du constructeur représentent une opération spécifique, c’est-à-dire l’examen du chemin cible et l’écriture de paramètres.

## Corriger le code à partir des résultats des tests

Maintenant, le constructeur peut écrire le code généré par le modèle dans le projet. Cependant, la réussite de l’écriture des fichiers ne signifie pas que le client peut effectuer une commande. Ensuite, nous ajoutons une étape de test d’exécution au constructeur, afin de vérifier si les interfaces de commande générées peuvent accepter les requêtes soumises depuis les pages produits.

La page de menu précédente utilise `product_id` pour soumettre le numéro du produit. En supposant que l’interface d’ordre générée par le modèle reçoit le numéro via `id`, le code suivant dans `submitOrder` est responsable de lire la requête :

```go
const productField = "id"

func submitOrder(w http.ResponseWriter, r *http.Request) {
	productID := r.FormValue(productField)
	if productID == "" {
		http.Error(w, "缺少 "+productField, http.StatusBadRequest)
		return
	}
	fmt.Fprint(w, productID)
}
```

Cette fonction fait d’abord un petit pas dans l’interface de commande : elle obtient le numéro du café, puis le renvoie à l’appelant. Comme le formulaire soumette `product_id`, `r.FormValue("id")` ne renvoie rien, ce qui fait que l’interface renvoie HTTP 400 avec le texte «缺少 id» (manque id) dans le corps de la réponse.

Utilisez `httptest` pour soumettre à `submitOrder` avec `product_id=americano`. Il est possible d’examiner la réponse HTTP de l’interface sans démarrer le serveur ni ouvrir un navigateur. L’état attendu est 200 et le contenu est `americano` ; cependant, le code actuel renvoie 400 et «缺少 id» car il lit un autre champ de formulaire. [Documentation Go HTTP Test](https://pkg.go.dev/net/http/httptest)

Ensuite, le constructeur lance les tests et collecte les résultats. `TestResult` contient deux champs pour indiquer le résultat : `Passed` indique si la test a réussi, et `Output` stocke la sortie de l'commande. `runTests` exécute la commande fixe `go test` dans le dossier du projet, compile les fichiers de tests et exécute les tests :

```go
type TestResult struct {
	Passed bool
	Output string
}

func runTests(dir string) (TestResult, error) {
	cmd := exec.Command("go", "test", "-count=1", "order.go", "order_test.go")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	output, err := cmd.CombinedOutput()
	result := TestResult{Passed: err == nil, Output: string(output)}
	var exitError *exec.ExitError
	if err != nil && !errors.As(err, &exitError) {
		return result, fmt.Errorf("启动测试命令：%w", err)
	}
	return result, nil
}
```

Il y a deux types d’échecs qui nécessitent une traitement distinct. Lorsque la compilation de l'interface de commande de commande échoue, ou lorsque les tests révèlent des incohérences dans les champs, la commande se termine avec un résultat non zéro, et le constructeur reçoit `Passed: false` ainsi que les messages d'erreur correspondants, ce qui permet de continuer à modifier le code. Si même la commande `go` ne peut pas s'exécuter, la fonction renvoie `error`, ce qui fait terminer l'exécution du constructeur et indique la raison. [Documentation sur l'exécution des commandes Go](https://pkg.go.dev/os/exec#Command)

## Transmettre l’échec du test au prochain appel du modèle

Après obtenir les résultats de test, il est nécessaire de transmettre ces résultats à la prochaine appel du modèle. Sinon, même si le modèle génère à nouveau le code, il ne saura pas pourquoi la précédente tentative a échoué. Ci-dessous, on stocke les exigences, le code actuel et les résultats de test sous `ModelInput` :

```go
type ModelInput struct {
	Requirement string
	Code        string
	TestOutput  string
}
```

Pour voir d’abord comment le résultat est transmis, nous utilisons `fakeModel` pour cet expérience. Pour la première fois, il renvoie un code de commande préparé à l’avance ; après avoir reçu une sortie de test indiquant «缺少 id», il change le champ lu en `product_id`. [`initialOrder`](../code/first-builder/testdata/order.go.txt) stocke précisément ce code de commande précédent, incluant la déclaration complète du paquet et les importations :

```go
func fakeModel(input ModelInput) WriteRequest {
	code := initialOrder
	if input.Code != "" {
		code = input.Code
	}
	if strings.Contains(input.TestOutput, "缺少 id") {
		code = strings.ReplaceAll(code,
			`const productField = "id"`,
			`const productField = "product_id"`)
	}
	return WriteRequest{Path: "order.go", Content: code}
}
```

Cette fonction renvoie du code selon des règles prédéfinies, sans appeler un modèle réel. Les commandes d’écriture de fichier et de test sont en réalité exécutées, donc nous pouvons les exécuter à plusieurs fois pour vérifier si les erreurs de la dernière testation se retrouvent dans la prochaine entrée.

Maintenant, relie la génération de code, l'écriture des fichiers et l'exécution des tests. `build` reçoit l'entrée du modèle, le dossier du projet, le nombre maximal de corrections et produit l'output. Ici, `fakeModel` retourne la première version de code et corrige les champs d'erreurs selon les tests, donc le nom de fonction du modèle est utilisé de manière identique ; `maxRepairs` indique le nombre maximal de corrections permis après la première génération.

La fonction complète distingue deux types d’échecs : lors de l’écriture de fichier ou lorsque la commande de test ne peut pas s’exécuter, un `error` est renvoyé ; lorsque la commande de test s’exécute mais que les assertions échouent, les résultats sont transmis à la prochaine appel du modèle.

```go
func build(project *os.Root, model func(ModelInput) WriteRequest, maxRepairs int, out io.Writer) error {
	if maxRepairs < 0 {
		return errors.New("修复次数不能为负数")
	}
	input := ModelInput{Requirement: "订单接口应接收页面提交的 product_id"}
	for attempt := 0; attempt <= maxRepairs; attempt++ {
		request := model(input)
		if err := writeFile(project, request); err != nil {
			return err
		}
		fmt.Fprintf(out, "第 %d 次生成：写入 %s\n", attempt+1, request.Path)
		result, err := runTests(project.Name())
		if err != nil {
			return err
		}
		if result.Passed {
			fmt.Fprintln(out, "检查通过：可以准备预览")
			return nil
		}
		fmt.Fprintln(out, "检查未通过：")
		fmt.Fprint(out, result.Output)
		if attempt == maxRepairs {
			return fmt.Errorf("修复次数已用完：%d；任务未完成", maxRepairs)
		}
		code, err := project.ReadFile("order.go")
		if err != nil {
			return err
		}
		input.Code = string(code)
		input.TestOutput = result.Output
	}
	return errors.New("任务未完成")
}
```

Dans le cycle, `model(input)` renvoie d’abord la demande d’écriture du fichier, `writeFile` exécute la demande, et `runTests` vérifie le code écrit. Seul après avoir obtenu les résultats des tests, la fonction décide si elle est terminée ou nécessite des corrections en fonction de `Passed`.

Lorsque le test est réussi, on revient ; lorsque le test échoue et qu'il y a des corrections à faire, on lit le fichier actuel et on met le code ainsi que les messages d'erreur dans `input`. Lors de la prochaine appel au `model(input)`, l'information reçue par le modèle contient déjà le résultat de l'exécution précédente.

Le comptage commence à `0`, ce qui indique la première génération. Par conséquent, lorsque `maxRepairs` est `3`, le modèle est appelé au maximum quatre fois : une fois pour la première génération, et ensuite au maximum trois fois pour les réparations. La figure 2 illustre l'ordre, les conditions de vérification et le chemin de retour dans ce cycle.

![Le constructeur indique à gauche les erreurs non résolues et à droite les corrections du modèle, et se prépare à l’annonce publique lorsque les tests sont passés](../assets/01-builder-loop.svg#fr)
_Figure 2 : Lorsque les tests de compilation et de commande sont réussis, on prépare la preview ; en cas d’échec, on décide si continuer les modifications ou terminer en fonction du nombre de corrections restantes. Sur la figure, on montre d’abord le processus d’exécution lorsque les opérations de fichier réussissent._

Le premier test signale « 缺少 id ». Le champ `input.TestOutput` transmet cette erreur au modèle. C’est au second tour que le code corrigé est écrit et que le test réussit. Si aucune correction n’est autorisée, le programme s’arrête au premier échec et le second tour n’a pas lieu.

Le programme actuel se termine à “préparation possible pour le aperçu”, et nettoie les projets temporaires, sans avoir encore lancé l’application ou produit un aperçu. À ce stade, nous pouvons voir concrètement comment la écriture des fichiers, les tests d’interfaces, les informations de succès reçues et les modifications suivantes sont connectées.

Dans ce processus, le modèle génère les modifications en fonction des besoins, du code et des erreurs d’information. Les outils sont chargés de lire et écrire des fichiers, d’exécuter des commandes. Le constructeur est responsable de vérifier les requêtes, d’appeler les outils, de conserver les résultats et de décider si continuer ou non. Nous appelons cette partie du système qui organise les outils et les processus d’exécution autour du modèle, ainsi que qui gère le déroulement des tâches, **Agent Harness**.

## Le rôle de LangGraph et de Go

Le processus précédent peut être écrit avec des fonctions ordinaires, des instructions conditionnelles et des boucles. À mesure que les tâches de développement augmentent, le constructeur doit également planifier plusieurs tests, attendre l’approbation du propriétaire, et continuer à travailler après une interruption de la tâche. Nous devons examiner plus en détail : quelles informations restent après chaque étape, comment les étapes suivantes obtiennent des informations, et sur quelles conditions le programme choisit l’étape suivante.

LangGraph fournit une référence pour comprendre ces problèmes. C’est un cadre et un runtime utilisés pour organiser des agents à longue durée de vie et en état permanent. « En état permanent » signifie que le programme enregistre où se situe la tâche et quels résultats ont été obtenus, afin d’être utilisé par les étapes suivantes. Par exemple, le constructeur doit mémoriser la version actuelle du code, les problèmes détectés lors du dernier test, ainsi que le nombre de fois où les correctifs ont été appliqués. [LangGraph Aperçu officiel](https://docs.langchain.com/oss/python/langgraph/overview)

Dans la figure 2, les cercles représentent les tâches à exécuter, les flèches indiquent les transitions entre étapes, et les conditions de décision déterminent le chemin suivi. LangGraph permet d'organiser les étapes d'appel du modèle et les étapes d'exécution du programme ordinaire via des diagrammes, et offre des fonctionnalités telles que la sauvegarde des informations d'exécution et l'attente d'entrée humaine. Cette série utilisera ces designs pour implémenter les mécanismes d'exécution nécessaires en langue Go. [Aperçu officiel de LangGraph](https://docs.langchain.com/oss/python/langgraph/overview)

Le langage Go, également appelé Golang, est un langage de programmation de type statique universel qui prend en charge le recyclage du mémoire et le programmation concurrent. Les structures peuvent stocker des informations de tâche, les interfaces décrivent les modèles d'appel et les outils, tandis que les fonctions sont chargées d'traiter les entrées et de retourner des résultats. Lorsqu'une opération échoue, la fonction retourne généralement une valeur `error`, qui est traitée par le code qui l'appelle. [Spécifications du langage Go](https://go.dev/ref/spec),[Cours sur la gestion des erreurs en Go](https://go.dev/doc/tutorial/handle-errors)

Dans l'exemple précédent, ces compétences linguistiques ont été utilisées : `TestResult` stocke les résultats des tests, `writeFile` et `runTests` effectuent les opérations concrètes, et le cycle `for` ainsi que les conditions déterminent si on continue les corrections ou s’on termine. En suivant le journal d’exécution, on peut trouver l’endroit où le point de bug de l’interface commande, et en suivant `input.TestOutput`, on voit comment l’erreur est transmise à la prochaine entrée du modèle.

LangGraph constitue dans cette série un cadre de référence pour l’implémentation du mécanisme d’exécution, et les exemples de programmes des constructeurs sont écrits en langage Go. Maintenant, la écriture de fichiers et les appels de tests sont connectés ; lorsque plusieurs étapes de développement nécessitent les mêmes règles de branchement, de boucle et de transmission de résultats, ces règles sont organisées en graphes qui, lors de l’exécution, les poussent ensemble. L’outil Harness pour l’organisation des tâches via des graphes est appelé **Graph Harness** dans cette série.

## Faire valider l’application par le propriétaire du café

À mesure que les menus, les commandes et la page du vendeur sont progressivement complétés, nous ajouterons également une étape de génération de prévisualisation pour le constructeur. Une fois les tests requis réussis, le propriétaire de l’établissement pourra choisir un café américain dans la prévisualisation, soumettre la commande, et vérifier si la page du vendeur montre clairement les exigences de préparation. Pendant la phase de développement, on utilisera d’abord des résultats de paiement simulés, permettant au propriétaire de terminer le processus de commande et de préparation.

Le test automatique vérifie un comportement préalablement déterminé, et le propriétaire de l’établissement doit également déterminer si l’application répond à ses exigences d’utilisation. Par exemple, les données de commande sont correctement stockées, mais les informations de spécifications sur la page de production sont trop petites, ce qui peut être manqué lorsque le vendeur est occupé. Après que le propriétaire propose des modifications, le constructeur doit renvoyer ces suggestions aux étapes de codage, afin de générer une nouvelle vue préliminaire.

Dans Agent Harness, intégrer le jugement humain dans le processus d'exécution des tâches est généralement appelé **Human-in-the-loop**, c’est-à-dire impliquer l’humain dans les décisions en cours. Harness confie les résultats nécessitant une décision à l’humain, qui reçoit des entrées telles que l’approbation, des suggestions de modification ou le refus, puis planifie les étapes suivantes en fonction de ces informations. Dans le cas d’une commande de café, le propriétaire approuve la version préliminaire actuelle, et le constructeur procède à la publication ultérieure ; si le propriétaire propose des modifications, le constructeur intègre ces suggestions dans l’entrée du modèle suivant, modifie le code et génère à nouveau une prévisualisation. [LangGraph Explication de l’implication humaine](https://docs.langchain.com/oss/python/langgraph/overview#core-benefits)

Le propriétaire de l’établissement peut également être occupé à recevoir des commandes, et ne pourra ouvrir la vue préliminaire que dans un instant. À ce moment-là, le constructeur ne peut pas simplement consigner « en attente d’acceptation » dans une variable du processus : après la fin du processus, cette variable disparaît. Il est nécessaire au moins de conserver durablement l’identifiant de la tâche, l’emplacement d’exécution en attente d’acceptation, ainsi que la version du projet ou le snapshot de code correspondant à cette vue préliminaire. Lorsque le propriétaire soumet le décidement, le constructeur trouve les enregistrements en fonction de l’identifiant de la tâche, vérifie que le décidement concerne toujours la même version de la vue préliminaire, puis continue l’exécution depuis l’emplacement d’attente. Les formats de stockage spécifiques, les moments d’écriture et le traitement des soumissions répétées seront détaillés lors de la mise en œuvre de la persistance et du rétablissement.

## Commencer par une première version simple

Dans cet article, nous avons d’abord réalisé une petite expérience fonctionnelle : insérer le code préparé en projet temporaire, compiler l’interface de commande, exécuter les tests, puis confier les résultats échoués au modèle simulé pour les modifier. Les champs soumis dans le menu ne correspondent pas aux champs lus par l’interface, ce qui nous a conduit à effectuer un cycle de correction.

Ensuite, nous organiserons d’abord ces étapes en étapes de mise en œuvre claires, puis complèterons les options de commande de café qui peuvent être activées : faire appel à l’interface de commande sur la page du menu pour enregistrer la commande, et permettre au personnel de traiter les commandes payées simulées. Cette étape utilisera toujours un modèle de simulation qui renvoie des codes selon des règles fixes, mais la écriture de fichiers, les tests et l’APP fonctionneront réellement. Le lecteur peut commander une tasse de café américain en ligne, effectuer le paiement simulé, puis marquer la fin de la préparation sur la page du personnel, afin de vérifier si l’état de la même commande change.

L’application version de base permet d’essayer localement avant d’intégrer un modèle réel, afin que le modèle génère des modifications en fonction des besoins, du code existant et des résultats des tests. Les résultats du modèle réel peuvent ne pas correspondre aux attentes, et le constructeur doit toujours vérifier les demandes d’outils et obtenir les résultats d’exécution ; si le test réussit, la phase de modification se termine, si le test échoue et qu’il reste des chances de correction, on continue, ou si le nombre de tentatives est épuisé ou que l’outil refuse la demande, on signale l’échec. Ensuite, il faut que le constructeur génère une preview, attende que le propriétaire vérifie, puis décide si on continue les modifications ou publie.

Après la finalisation de la version de base, le propriétaire de l’établissement pourrait également poser de nouvelles exigences. Par exemple, lorsque un client commande un café américain, il peut demander une portion supplémentaire de café concentré, avec un coût de 3 yuans par tasse. Le constructeur doit alors lire le code des éléments existants, modifier la logique de choix des produits et du calcul des montants des commandes, puis exécuter des tests pour vérifier le code modifié. Un café américain à prix original de 18 yuans, avec une portion de café concentré, devrait être facturé à 21 yuans ; la page de préparation de l’établissement doit également afficher cette demande d’ajout. Le constructeur ajoute des fonctionnalités à l’application existante pour commander du café, plutôt que de générer une nouvelle commande à partir de zéro chaque fois.

À mesure que le programme se met en place, nous abordons les autres situations rencontrées pendant le développement : comment exécuter plusieurs tests simultanément, comment conserver l’emplacement d’exécution et la version préliminaire lors de l’attente de validation, et comment arrêter les opérations en cours après que le propriétaire a annulé. Chaque extension porte sur une question spécifique, et les résultats sont vérifiés par un programme exécutable.

Pour le propriétaire du magasin, il souhaite d’abord obtenir une application de commande de café utilisable, puis ajouter des options et corriger les problèmes en fonction des besoins du magasin. Pour nous, on commence par insérer le code généré par le modèle dans le projet, puis on connecte progressivement les outils, les tests et les retours des utilisateurs, afin que le constructeur produise d’abord une version de base, avant de traiter les nouveaux besoins soumis par le propriétaire.

La prochaine [《Représentation graphique du flux de contrôle d’agent : Appels d’outils, branches conditionnelles et boucles》](02-from-linear-agent-to-graph.md) approfondira les relations entre les demandes de modèle, les résultats des outils et les prochaines appels, ainsi que la manière dont ces relations d’exécution peuvent être représentées graphiquement.

[README associé : Écriture de fichiers, tests et corrections](../code/first-builder/README.md#运行) liste les commandes d'exécution et les résultats d'exemples.
