---
id: "why-langgraph-and-go"
number: "01"
unit: "1"
unit_title: "Cómo ejecuta una tarea un Agent Harness"
title: "De LangGraph a Go: cómo ejecuta una tarea un Agent Harness"
author: "Liam Xu"
language: "es"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# De LangGraph a Go: cómo ejecuta una tarea un Agent Harness

Cómo construir un Agent Harness fiable en Go · Artículo 01 · [Índice de la unidad](README.md) · [Original en chino](../zh/01-why-langgraph-and-go.md)

Abres la aplicación en el móvil, añades un café americano al carrito y pagas. Cuando se ilumina tu número, te acercas al mostrador, recoges el café y disfrutas del primer sorbo. Para el cliente, hacer el pedido lleva unos pocos pasos. La aplicación, por su parte, primero muestra la carta de la cafetería y las opciones disponibles. Luego calcula el importe según lo que el cliente haya elegido. Cuando recibe la confirmación del pago, añade el pedido a la cola de preparación. Una vez que el personal termina de preparar el café, actualiza el estado para indicar que ya se puede recoger.

Imaginemos que el dueño de una cafetería quiere desarrollar con IA una aplicación en la que los clientes puedan pedir café y el personal gestionar los pedidos. ¿Por dónde empezaría? Puede poner por escrito lo que necesita.

> Los clientes pueden consultar la carta, elegir un café y hacer el pedido. El personal puede ver los pedidos pagados, preparar los cafés e indicar cuándo están listos para recoger.

A partir de esos requisitos, el modelo de IA puede generar el código de las pantallas y de la API. Aún hay que escribirlo en los archivos del proyecto, compilar y ejecutar la aplicación y comprobar si el cliente puede completar un pedido. Si la prueba detecta un problema, hay que devolver el mensaje de error al modelo para que corrija el código.

Para desarrollar la aplicación con IA hace falta un programa que coordine estas operaciones. Debe saber qué generó el modelo, si se escribieron los archivos y qué problema detectó la prueba. Con esos datos decide qué hacer a continuación. Veremos cómo se enlazan las llamadas al modelo, los cambios en los archivos y las pruebas, y cómo pasa el resultado de cada paso al siguiente.

En esta serie escribiremos en Go un programa que use IA para crear la aplicación de pedidos a partir de los requisitos del dueño. Más adelante podrá trabajar sobre el mismo proyecto cuando haya que añadir una función o corregir un fallo. Tomaremos como referencia la forma en que LangGraph organiza los pasos y transmite sus resultados. Iremos escribiendo el código en Go a medida que surjan los problemas.

## Guardar en el proyecto el código generado por el modelo

Considere primero el proceso de desarrollo inicial. El dueño de la tienda escribió “Los clientes pueden pedir una taza de café”. Para convertir esa frase en una función realmente útil, es necesario añadir detalles relacionados con las acciones que realizan los clientes durante el proceso de pedido.

Después de que el cliente abre el menú, primero ve el nombre y el precio del café. Una vez elegido el café, se pasa a la página de productos para seleccionar las especificaciones. Al enviar el pedido, la interfaz de pedidos debe guardar los productos y especificaciones elegidos. Cuando el pago sea exitoso, el dependiente podrá ver ese pedido en la página de preparación del café, y preparará el café según las instrucciones del pedido.

Supongamos que el modelo ya ha generado el código de la página de menú según las necesidades. Para incluir esta página en el proyecto, es necesario determinar dónde se guardan los archivos y luego escribir el código en ellos. El programa encargado del desarrollo puede proporcionar una herramienta para escribir archivos: recibe la ruta y el contenido del archivo, realiza la escritura y devuelve un resultado de éxito; si la operación falla, devuelve la razón del error.

Guarda la información necesaria para escritura única en la estructura `WriteRequest`. `Path` representa la ruta del archivo dentro del proyecto, y `Content` almacena el código que se va a escribir. El `menuRequest` siguiente devuelve una solicitud preparada de antemano, lo que equivale a fijar antes la salida de la modelo:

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

Esta página solo muestra una taza de americano. Al hacer clic en el botón, el formulario enviará `product_id=americano` a `/orders`. El código de la página y los caminos de archivo ya están disponibles, pero al llamar a `menuRequest` solo se obtiene un dato, y aún no se escribe en el archivo.

El modelo puede presentar una solicitud de escritura de archivo en el output, indicando la ruta objetivo y el contenido del archivo. Después de recibir la solicitud, el programa primero verifica si la ruta pertenece al proyecto actual y si es permitida la escritura, luego llama a la herramienta de archivos. Una vez que el archivo se guarda con éxito, el programa entrega el resultado al modelo, quien puede seguir generando interfaces de pedidos o solicitar ver los archivos de otros proyectos basados en el trabajo completado. [LangGraph Workflow y Documento del Agent](https://docs.langchain.com/oss/python/langgraph/workflows-agents)

El método `writeFile` responsable de escritura puede ser implementado de la siguiente manera. En este ejemplo, solo se permite actualizar la página de menú `menu.html` y el interfaz de pedidos `order.go`:

```go
func writeFile(project *os.Root, request WriteRequest) error {
	if request.Path != "menu.html" && request.Path != "order.go" {
		return fmt.Errorf("不允许修改文件：%s", request.Path)
	}
	return project.WriteFile(request.Path, []byte(request.Content), 0o644)
}
```

El `project` de aquí es el directorio del proyecto abierto con `os.OpenRoot`, y las operaciones de archivo se realizan alrededor de este directorio. La función primero verifica el nombre del archivo que permite escritura, y luego pasa el contenido a `WriteFile`. Devolver `nil` indica que la escritura fue exitosa; cuando se devuelve un error, el programa que llama puede saber que la escritura no se completó. El `Root.WriteFile` utilizado en este ejemplo está disponible desde Go 1.25, y para ejecutar el programa de prueba se necesita Go 1.25 o una versión más reciente. [Documentación sobre operaciones de archivo en Go](https://pkg.go.dev/os#Root.WriteFile)

Si el modelo necesita ver el código existente, el programa también puede proporcionar herramientas para leer archivos. Las herramientas de lectura devuelven el contenido de los archivos según las rutas, de modo que el modelo pueda continuar modificándose basándose en el código real presente en el proyecto. Tanto la lectura como la escritura de archivos tienen entradas, operaciones y resultados definidos; el programa encargado del desarrollo conecta las solicitudes del modelo con las llamadas a las herramientas correspondientes.

Este programa encargado de generar y mantener el código del proyecto es el constructor de aplicaciones de IA que se construirá en esta serie; en adelante, se denombrará “constructor”. La aplicación para pedir café gestiona los pedidos de los clientes, mientras que el constructor se encarga de desarrollar esa aplicación. En la Figura 1, se muestra cómo se realiza una escritura de archivo en tres canales; desde arriba hacia abajo, se puede ver qué se transmite entre el constructor, el modelo y las herramientas de archivo.

![El constructor proporciona requisitos al modelo, el modelo devuelve código de menú y solicitudes de escritura; después de verificar, el constructor llama a la herramienta de archivos y entrega los resultados de escritura al modelo](../assets/01-write-sequence.svg#es)
_Figura 1: El modelo envía una solicitud de escritura de archivo, el constructor verifica y llama a la herramienta, y luego devuelve los resultados al modelo. Las flechas en línea discontina indican que el modelo o la herramienta devuelven los resultados._

Los cuadros en la parte superior de los tres canales indican a los participantes; los cuadros de color claro en el canal del constructor representan una operación específica, es decir, la verificación de la ruta objetivo y la escritura de parámetros.

## Corregir el código a partir de los resultados de las pruebas

Ahora, el constructor puede escribir el código generado por el modelo en el proyecto. Sin embargo, el éxito en la escritura de los archivos no significa que el cliente pueda realizar la orden. A continuación, agregaremos una etapa de pruebas al constructor, para ver si las interfaces de pedido generadas pueden recibir las solicitudes enviadas desde las páginas de productos.

En la página del menú anterior, se utiliza `product_id` para enviar el número de producto. Suponiendo que la interfaz de pedido generada por el modelo recibe el número a través de `id`, el código en `submitOrder` que se encarga de leer la solicitud es el siguiente:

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

Esta función primero realiza un pequeño paso en la interfaz de pedidos: obtiene el número de café y luego lo devuelve al llamador. Dado que el formulario envía `product_id`, `r.FormValue("id")` devuelve un valor vacío, por lo que la interfaz devuelve HTTP 400, y el cuerpo de la respuesta es “缺少 id” (falta id).

Usando `httptest` para enviar a `submitOrder` con `product_id=americano`, se puede verificar la respuesta HTTP de la interfaz sin necesidad de iniciar el servidor o abrir el navegador. El estado esperado es 200 y el cuerpo es `americano`; sin embargo, el código actual devuelve 400 y "缺少 id" porque leyó un otro campo del formulario. [Documentación de pruebas HTTP en Go](https://pkg.go.dev/net/http/httptest)

A continuación, el constructor inicia los tests por sí mismo y recopila los resultados. `TestResult` contiene dos campos para indicar los resultados: `Passed` indica si pasó y `Output` guarda la salida de las comandos. `runTests` ejecuta el comando fijo `go test` en el directorio del proyecto, compila las interfaces de pedido y los archivos de prueba, y luego realiza los tests:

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

Hay dos tipos de errores que deben manejarse por separado. Cuando hay un error en la compilación de la interfaz de pedido o cuando las campos no coinciden durante las pruebas, la orden termina con un estado no cero, y el constructor obtiene `Passed: false` junto con el output específico, lo que permite continuar modificando el código. Si ni siquiera es posible iniciar el comando `go`, la función devuelve `error`, lo que hace que el constructor termine la ejecución y reporte el motivo. [Documentación sobre la ejecución de comandos Go](https://pkg.go.dev/os/exec#Command)

## Pasar el fallo de la prueba a la siguiente llamada al modelo

Después de obtener el resultado de prueba, es necesario pasar ese resultado a la próxima llamada del modelo. De lo contrario, incluso si el modelo genera el código una vez más, no sabrá por qué falló la anterior. A continuación, se guardan las necesidades, el código actual y el resultado de prueba con `ModelInput`:

```go
type ModelInput struct {
	Requirement string
	Code        string
	TestOutput  string
}
```

Para ver primero cómo se transmite el resultado, realizamos este experimento con `fakeModel`. Por primera vez, devuelve el código de pedido preparado de antemano; después de recibir una salida de prueba que indica “缺少 id”, cambia el campo leído a `product_id`. [`initialOrder`](../code/first-builder/testdata/order.go.txt) almacena exactamente ese código de pedido anterior, que incluye la declaración completa del paquete y las importaciones:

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

Esta función devuelve código según las reglas predefinidas, sin llamar a un modelo real. Las órdenes de escritura de archivos y pruebas se ejecutan realmente, por lo que podemos ejecutarla repetidamente para ver si los errores de la prueba anterior se transfieren a la entrada de la siguiente vez.

Ahora, conecta la generación de código, el escritorio de archivos y la ejecución de pruebas. `build` recibe la entrada del modelo, el directorio del proyecto, el número máximo de reparaciones permitidas y genera la salida. Aquí, `fakeModel` devuelve tanto el código inicial como los campos de reparación basados en los errores de prueba, por lo que se utiliza el mismo nombre de función del modelo; `maxRepairs` indica cuántas reparaciones se permiten después de la primera generación.

La función completa separa los dos tipos de fallos: cuando se escribe un archivo o cuando la orden de prueba no se puede ejecutar, se devuelve `error`; cuando la orden de prueba se ejecuta pero las afirmaciones no son correctas, el output se pasa a la siguiente llamada del modelo.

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

En el ciclo, `model(input)` primero devuelve la solicitud de escritura del archivo, `writeFile` ejecuta la solicitud y `runTests` verifica el código escrito. La función decide si se completa o se corrige basándose en `Passed` solo después de obtener los resultados de las pruebas.

Si la prueba es exitosa, regresa; si falla y hay más reparaciones, lee el archivo actual y guarda el código y el mensaje de error en `input`. En la siguiente llamada al mismo `model(input)`, la información que recibe el modelo ya incluye el resultado de la ejecución anterior.

El conteo comienza en `0`, que representa la primera generación. Por lo tanto, cuando `maxRepairs` es `3`, el modelo se llama al máximo cuatro veces: una vez para la primera generación y luego hasta tres reparaciones. La Figura 2 muestra el orden, las condiciones de decisión y el camino de retorno dentro de este ciclo.

![El constructor reporta la incompletitud hacia la izquierda y la corrección del modelo hacia la derecha basándose en los resultados de prueba, y se prepara para el preview hacia abajo cuando la prueba es exitosa](../assets/01-builder-loop.svg#es)
_Figura 2: Amb los tests de compilación y de pedido se superan, se prepara un preview. En caso de fallo, se decide si continuar modificando o terminar, según el número de correcciones restantes. En la figura se muestra el proceso de ejecución cuando las operaciones de archivo tienen éxito._

La primera prueba devuelve «缺少 id». El campo `input.TestOutput` lleva el error al modelo. Solo en la segunda ronda se escribe el código corregido y se supera la prueba. Si el límite de correcciones es cero, el programa se detiene tras el primer fallo y no hay segunda ronda.

El programa actual se detiene en “listo para previsualizar”, y se limpian los proyectos temporales. Todavía no se ha iniciado la aplicación ni se ha generado una previsualización. Hasta ahora, podemos ver de manera práctica cómo se conectan la escritura de archivos, las pruebas de interfaces, la retroalimentación de información sobre fallos y las próximas modificaciones.

En este proceso, el modelo genera los cambios basándose en las necesidades, el código y los errores de información. Las herramientas se encargan de leer y escribir archivos, ejecutar comandos; el constructor se ocupa de verificar las solicitudes, llamar a las herramientas, guardar los resultados y decidir si continuar o no. A este componente del sistema que organiza las herramientas y el proceso de ejecución relacionadas con el modelo, y que gestiona el avance de las tareas, lo llamamos **Agent Harness**.

## Qué papel desempeñan LangGraph y Go

El proceso anterior puede ser implementado utilizando funciones comunes, instrucciones condicionales y bucles. A medida que aumentan las tareas de desarrollo, el constructor también necesita planificar varios tests, esperar la aprobación del dueño del negocio, y continuar trabajando después de que las tareas se interrumpan. Debemos considerar además: qué información se deja después de cada paso, cómo se obtiene la información en los pasos siguientes, y bajo qué condiciones el programa elige el siguiente paso.

LangGraph proporciona una referencia para comprender estos problemas. Es un framework y un entorno de ejecución utilizado para organizar agentes con estado que operan durante largo tiempo. "Con estado" significa que el programa registra hasta dónde ha llegado la tarea y qué resultados ha obtenido, para usarlos en pasos posteriores. Por ejemplo, el constructor necesita recordar la versión actual del código, los problemas detectados en el último test y cuántas veces se han utilizado las oportunidades de corrección. [Visión oficial de LangGraph](https://docs.langchain.com/oss/python/langgraph/overview)

En la Figura 2, los cuadros representan las tareas a ejecutar, las flechas indican el paso entre etapas, y las condiciones de decisión determinan qué camino seguir. LangGraph puede organizar con diagramas los pasos del modelo llamado y los pasos ejecutados por programas normales, además de ofrecer capacidades como guardar información de ejecución y esperar entrada humana. Esta serie utilizará estos diseños para implementar los mecanismos de ejecución necesarios en lenguaje Go. [Visión general oficial de LangGraph](https://docs.langchain.com/oss/python/langgraph/overview)

El lenguaje Go, también conocido como Golang, es un lenguaje de programación de tipo estático universal que soporta recolección de basura y programación concurrente. Las estructuras pueden almacenar información de tareas, las interfaces describen modelos de llamada y herramientas, y las funciones se encargan de procesar entradas y devolver resultados. Cuando una operación falla, la función generalmente devuelve un valor `error`, que es procesado por el código que la llama. [Especificaciones del lenguaje Go](https://go.dev/ref/spec)[Curso sobre manejo de errores en Go](https://go.dev/doc/tutorial/handle-errors)

En el ejemplo anterior se utilizaron estas habilidades lingüísticas: `TestResult` almacena los resultados de pruebas, `writeFile` y `runTests` realizan las operaciones específicas, y el bucle `for` y los condicionales determinan si continuar con las correcciones o terminar. Siguiendo el registro de ejecución, se puede encontrar la ubicación del error en la interfaz de pedidos, y siguiendo `input.TestOutput`, se puede ver cómo el error entra en la siguiente entrada del modelo.

LangGraph, en esta serie, sirve como un marco de referencia para implementar mecanismos de ejecución. Los ejemplos de programas del constructor están escritos en lenguaje Go. Ahora, la escritura de archivos y las llamadas de prueba están conectadas entre sí; cuando varios pasos de desarrollo necesiten las mismas reglas de ramificación, bucles y transferencia de resultados, estos reglamentos se organizan en un grafo que, al ejecutarse, impulsa todos los pasos de manera uniforme. El programa de organización de tareas con grafos, llamado **Graph Harness** en esta serie, utiliza Harness para ello.

## Entregar la aplicación al dueño de la cafetería para que la pruebe

A medida que se completan gradualmente los menús, las órdenes y la página de los empleados, también añadiremos una etapa para generar vistas previas en el constructor. Una vez que se cumplan los tests establecidos, el dueño de la tienda podrá elegir un plato americano en la vista previa, enviar la orden y verificar si la página de los empleados muestra claramente los requisitos de preparación. En la fase de desarrollo, se utilizarán resultados de pagos simulados para que el dueño pueda completar el proceso de pedido y preparación.

Las pruebas automáticas verifican los comportamientos establecidos de antemano. El dueño del negocio también debe determinar si la aplicación cumple con sus requisitos de uso. Por ejemplo, los datos de pedido están guardados correctamente, pero las instrucciones de especificaciones en la página de producción son demasiado pequeñas, por lo que es fácil que el empleado se pierda algo al estar ocupado. Después de que el dueño presente sus sugerencias, el constructor debe devolver esas sugerencias a los pasos de codificación, para luego generar una nueva vista previa.

En Agent Harness, se integra la toma de decisiones humanas en el proceso de ejecución de tareas, lo que se denomina **Human-in-the-loop**, es decir, involucrar a las personas en las decisiones en curso. Harness entrega los resultados que requieren juicio a las personas, quienes reciben respuestas como aprobaciones, sugerencias de modificación o cancelaciones, y luego planifican los pasos siguientes basados en ellas. En el caso de una orden de café, el dueño del local aprueba el preview actual, y el constructor procede con la publicación posterior; si el dueño presenta una sugerencia de modificación, el constructor incluye esa sugerencia en la entrada del modelo siguiente, modifica el código y genera nuevamente el preview. [LangGraph Notas sobre la participación humana](https://docs.langchain.com/oss/python/langgraph/overview#core-benefits)

El dueño del negocio también puede estar ocupado recibiendo pedidos; no será posible mostrar el resultado de la verificación hasta dentro de un rato. En ese caso, el constructor no puede simplemente guardar la información “en espera de aprobación” en una variable dentro del proceso: cuando el proceso termina, esa variable desaparece. Es necesario que se guarden de manera permanente el identificador del trabajo, la ubicación donde se realiza la verificación, y la versión del proyecto o la captura de código correspondiente a esa verificación. Cuando el dueño del negocio envía su decisión, el constructor encuentra la información correspondiente según el identificador del trabajo, verifica que la decisión se refiera a la misma versión de la verificación, y luego continúa con el proceso desde esa ubicación. Los detalles sobre el formato de almacenamiento, el momento adecuado para escribir la información y cómo se realizan los envíos repetidos se explicarán en el momento de implementar la persistencia y la recuperación.

## Empezar por una versión básica

En este artículo, se realizó primero un pequeño experimento que funciona: se escribió el código preparado de antemano en un proyecto temporal, se compilaron los interfaces de pedido, se ejecutaron pruebas, y luego los resultados fallidos fueron entregados al modelo de simulación para que continuara modificándolos. Los campos presentados en el menú no coinciden con los campos leídos por las interfaces; por lo tanto, tuvimos que pasar por un ciclo de corrección.

A continuación, organizaremos este proceso en pasos claros de ejecución, y luego completaremos los elementos necesarios para realizar pedidos de café: se hará que la página del menú utilice la interfaz de pedidos y guarde los pedidos; los empleados se encargarán de gestionar los pedidos que ya han sido pagados de forma simulada. En esta etapa, se seguirá utilizando el modelo de simulación que devuelve códigos según reglas fijas, pero la escritura de archivos, las pruebas y la aplicación móvil funcionarán de manera real. El lector podrá pedir una taza de café estadounidense desde aquí, pagar de forma simulada, luego marcar que el pedido está listo en la página del empleado, y verificar si el estado del mismo cambia.

La versión básica del APP puede probarse localmente primero, y luego se puede integrar un modelo real. El modelo real generará los cambios necesarios según las necesidades, el código existente y los resultados de las pruebas. Los resultados del modelo real pueden no ser como se esperaba; el constructor debe seguir verificando las solicitudes de herramientas y obtener los resultados de ejecución. Si las pruebas son exitosas, se termina este ciclo de modificaciones. Si las pruebas fallan y todavía hay oportunidades para corregir errores, se continúa con el proceso. Cuando se agota el número de intentos o cuando las herramientas rechazan la solicitud, se reporta el fracaso. Después de eso, el constructor debe generar una versión preliminar y esperar a que el dueño de la tienda la apruebe. Luego, según la decisión tomada, se continúa con las modificaciones o se lanza el producto final.

Después de completar la versión básica, el dueño del negocio podría presentar nuevas solicitudes. Por ejemplo, cuando un cliente pide un café estadounidense, puede pedir una porción adicional de café concentrado; el costo por taza sería de 3 yuanes más. El constructor necesita leer el código existente, modificar la lógica relacionada con las opciones de productos y el cálculo de los precios de los pedidos, y luego ejecutar pruebas para verificar que el código modificado funcione correctamente. Un café estadounidense que originalmente cuesta 18 yuanes, con una porción adicional de café concentrado, debería tener un precio de 21 yuanes. La página de pedidos del dueño del negocio también debe mostrar esta solicitud de añadir la porción adicional. El constructor agrega funciones a la aplicación existente para pedir cafés, en lugar de generar todo desde cero cada vez.

A medida que el programa se completa, manejamos las demás situaciones que surgen durante el desarrollo: cómo ejecutar varios tests al mismo tiempo, cómo guardar la posición de ejecución y la versión preliminar mientras se espera la aprobación, y cómo detener las operaciones en curso cuando el dueño del negocio cancela. Cada extensión se basa en una cuestión específica, y los resultados se verifican mediante un programa ejecutable.

Para el dueño del negocio, espera primero tener una aplicación móvil para pedir café que pueda usarse, y luego, según las necesidades del negocio, agregar más opciones y solucionar los problemas existentes. Para nosotros, comenzamos por escribir el código generado por el modelo en el proyecto; posteriormente, se añaden herramientas, pruebas y comentarios de las personas, para que el constructor pueda crear una versión básica, y luego abordar las nuevas necesidades que surjan con el tiempo.

El siguiente [《Representación gráfica del flujo de control de agente: llamadas a herramientas, ramas condicionales y bucles》](02-from-linear-agent-to-graph.md) explora más a fondo la relación entre solicitudes de modelo, resultados de herramientas y las próximas llamadas, y explica cómo se puede representar gráficamente estas relaciones de ejecución.

[README correspondiente: escritura de archivos, pruebas y reparaciones](../code/first-builder/README.md#运行) muestra las comandas de ejecución y los resultados de los ejemplos.
