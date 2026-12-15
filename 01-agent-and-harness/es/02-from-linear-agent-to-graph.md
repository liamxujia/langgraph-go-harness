---
id: "from-linear-agent-to-graph"
number: "02"
unit: "1"
unit_title: "Cómo ejecuta una tarea un Agent Harness"
title: "El flujo de control de un agente como grafo: herramientas, bifurcaciones y bucles"
author: "Liam Xu"
language: "es"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-25"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# El flujo de control de un agente como grafo: herramientas, bifurcaciones y bucles

Cómo construir un Agent Harness fiable en Go · Artículo 02 · [Índice de la unidad](README.md) · [Original en chino](../zh/02-from-linear-agent-to-graph.md)

En el artículo anterior, el constructor ya pudo reparar las interfaces de pedidos del aplicativo de pedidos de café basándose en los resultados de pruebas. En este artículo, seguimos utilizando este programa, donde las llamadas al modelo, la escritura de archivos y las pruebas se representan como pasos específicos de ejecución, y la “fase siguiente a ejecutar” se describe mediante reglas claras.

De esta manera, el mismo programa puede ejecutarse en orden, o bien, después de que los tests fracasen, puede regresar a los pasos de modificación. Si se dibuja las etapas y las relaciones de transición, se puede ver cómo las ramas y bucles en el código forman un diagrama de ejecución.

## Qué pasos sigue el programa en una ejecución

Una vez que se ejecuta con éxito el proceso de reparación, se genera código de interfaz, se guarda en un archivo y luego se realizan pruebas. Una vez que las pruebas detectan problemas, el programa llama nuevamente al modelo, escribe el código modificado y vuelve a realizar pruebas:

![Después de un fracaso en la primera generación, escritura y prueba, el programa entrega el código actual y los resultados de prueba a la segunda llamada al modelo, y después de volver a escribir y probar, se completa](../assets/02-execution-trace.svg#es)

*Figura 1: El orden de ejecución real. La columna izquierda representa la generación inicial, y la columna derecha muestra una corrección realizada después del error; los dos cuadros `model` indican dos llamadas a la misma función del modelo.*

Las llamadas “Generar interfaz” y “Modificar interfaz” utilizan la misma función de modelo. La primera entrada consiste principalmente en las necesidades, mientras que la segunda incluye el código actual y los resultados de éxito. La escritura de archivos y las pruebas también se realizaron dos veces; el contenido del archivo operado cambia según las correcciones realizadas.

Asignamos nombres fijos a las tres tareas: `model` significa llamar al modelo, `write` significa escribir en el archivo y `test` significa compilar y ejecutar pruebas de interfaz. Siguiendo las flechas en el diagrama, se puede leer el registro de esta ejecución: `model → write → test → model → write → test → done`.

Si el modelo devuelve el código correcto en la primera vez, el programa puede terminar después de superar las pruebas. Si no se resuelve, es necesario reportar el fracaso cuando se agote el número de reparaciones disponibles. Por lo tanto, el programa debe elegir el siguiente paso basándose en los resultados de las pruebas y en el número de reparaciones restantes.

## Representar el siguiente paso mediante un valor en el programa

Usa `Step` para indicar la posición de ejecución. Los tres primeros valores corresponden a las operaciones reales, y los dos siguientes representan las salidas de éxito y error:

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

El programa también debe guardar la información que se utilizará en los siguientes pasos. La entrada del modelo, el contenido a escribir, los resultados de pruebas y el número de correcciones pueden estar en una misma estructura de tipo `State`:

```go
type State struct {
	Input       ModelInput
	Request     WriteRequest
	Result      TestResult
	RepairCount int
}
```

Aquí se utilizan los tres tipos de la anterior publicación: [ModelInput](../code/control-flow/main.go#L60) guarda las necesidades, el código actual y los resultados de la prueba anterior, [WriteRequest](../code/control-flow/main.go#L20) guarda los caminos de archivo y su contenido, y [TestResult](../code/control-flow/main.go#L42) guarda si la prueba fue exitosa y el resultado de las órdenes.

`State` agrupa los datos obtenidos en la etapa actual del trabajo. Por ejemplo, el `WriteRequest` devuelto por el modelo indica que el código de interfaz se escribe en `order.go`. El programa guarda esta solicitud en `state.Request`, y en la etapa de escritura, lee el `Path` y el `Content` para actualizar el archivo especificado.

Después del test, el programa guarda los resultados en `state.Result`. Si la interfaz de pedido rechaza la solicitud debido a la falta de `id`, `Passed` en los resultados será `false`, y `Output` contenerá información sobre el fallo. Luego, se leen `Passed` y el número de correcciones para decidir si terminar la tarea o llamar al modelo una vez más. Cuando sea necesario corregir, `Output` pasará a la siguiente ronda de entrada para el modelo.

El programa actual ejecuta solo un paso a la vez. Después de escribir el estructura en el paso anterior, el siguiente paso se lee, por lo que se puede actualizar directamente este estado local. La próxima prueba sobrescribirá el `Result` del anterior, y este estado no guarda todos los resultados históricos. Para la ejecución secuencial de este artículo, el siguiente paso siempre lee el valor más reciente dejado por el paso anterior.

Luego, extrae el resultado del test como `afterTest`:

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

Esta función lee los resultados obtenidos y devuelve la posición de ejecución para el siguiente paso. La prueba se completa cuando se aprueba. Si no se aprueba y se agota el número de correcciones, se termina con una salida de error. En los demás casos, se vuelve al paso del modelo.

Se determina si el test es exitoso antes de proceder, por una razón específica. Supongamos que la última corrección permitida tenga éxito. Incluso si se ha alcanzado el límite de correcciones permitidas, el programa debe aceptar ese resultado. El límite de correcciones se establece para evitar que se inicie otra corrección; sin embargo, si el test ya fue exitoso, la tarea puede terminarse.

## Ejecutar cada paso según la posición actual

El que se encarga de ejecutar estos pasos es [`runGraph`](../code/control-flow/main.go#L128). Recibe [Modelo](../code/control-flow/main.go#L107), [Herramientas](../code/control-flow/main.go#L109) y el límite de reparaciones, y los tres valores de retorno son el estado al final, el registro de posición de ejecución y los errores.

Veremos primero los dos pasos de generación y escritura. Se mantiene el ciclo de la función y la estructura `switch`, y las ramas que se discutirán más adelante se omiten en las anotaciones. Los dos fragmentos de código son partes de la explicación de la misma función; la versión completa y ejecutable se puede ver en el enlace de código anterior:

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

`next` inicialmente era `StepModel`. En cada ronda, primero se añaden los posiciones que se ejecutarán en `trace`, y luego se entra en la rama correspondiente. `trace` es una lista de pasos guardada en la memoria durante esta llamada; después de que la función devuelve el resultado, el llamador puede usarla para ver en qué posiciones realmente pasó el programa. La aparición de `write` en el registro solo indica que el programa entró en una etapa de escritura, y si la escritura fue exitosa, se debe observar el error devuelto. La entrada del modelo actual, la solicitud a escribir y el resultado del test más reciente se almacenan en `state`; `trace` no guarda estos datos, y `state` tampoco conserva toda la historia de cada ronda.

La etapa del modelo inserta la solicitud devuelta en `state.Request`, y solo después de que se escriba con éxito, establece `next` como `StepTest`. Si `tools.Write` devuelve un error, la función se termina allí y no continúa probando códigos que no se actualizaron correctamente.

A continuación, se llevarán a cabo las pruebas, la corrección y los dos salidas. La estructura externa de la función permanece igual; los modelos y las ramas de escritura que ya se han explicado se representan ahora mediante anotaciones:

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

En las llamadas [`tools.Test`](../code/control-flow/main.go#L124) de los pasos de prueba, el método [`runTests`](../code/control-flow/main.go#L47) ejecuta `go test`. Cuando la afirmación de prueba falla, devuelve resultados con `Passed=false` y `Output`; si la orden no puede iniciarse, devuelve `error` y la ejecución termina inmediatamente. `afterTest` elige el siguiente paso según `Passed` y el número de reparaciones restantes. Para volver a los pasos del modelo para realizar reparaciones, el programa lee el archivo `order.go` recién escrito, inserta el código actual y el output fallido en `state.Input`, y aumenta el contador de reparaciones. Al final de la rama, `StepDone` devuelve éxito y `StepFailed` devuelve un error por falta de completación de la tarea.

El ciclo completo de generación, escritura, prueba y reparación ya se muestra en [Figura 2](../assets/01-builder-loop.svg#es). Aquí se muestra por separado la determinación de `afterTest`: lee los resultados de la prueba y el número de reparaciones en `State`, y devuelve un `Step` que indica el siguiente paso.

![AfterTest: según si el test tiene éxito o no, y según el número de reparaciones, devuelve “StepFailed” a la izquierda del nodo y “StepModel” a la derecha. Cuando el test tiene éxito, devuelve “StepDone”.](../assets/02-after-test-routing.svg#es)

*Figura 2: Enrutamiento de condiciones después del test. `StepModel` indica volver a los pasos del modelo existente, no crear un nuevo nodo de modelo; los errores al escritura y la incapacidad de iniciar la orden devuelven un error directo, sin pasar por estos tres salidas normales.*

La secuencia de ejecución en la Figura 1 y el enrutamiento condicional en la Figura 2 pueden corresponderse uno por uno con el código mencionado anteriormente:

| La relación en la imagen | ¿Cómo se ejecuta el programa? |
|---|---|
| Nodos del modelo de ejecución | `case StepModel` llama a `model(state.Input)`, guardando la solicitud de escritura devuelta |
| El modelo se guarda en un archivo después. | Establece `next` en `StepWrite`, y se entra en la rama de escritura para la siguiente ronda |
| Ejecutar pruebas después de que la escritura sea exitosa | `tools.Write` no devolvió ningún error, por lo que se establece `next` en `StepTest` |
| Se completa después de superar las pruebas. | `afterTest` devuelve `StepDone`, la siguiente ronda devuelve el estado, los registros y `nil` |
| Reparación después de un fracaso en las pruebas | `afterTest` devuelve `StepModel`, el programa complementa la entrada del modelo y aumenta el número de reparaciones |
| Se detiene cuando se agota el número de reparaciones. | `afterTest` devuelve `StepFailed`, y en la siguiente ronda se muestra un error no completado |

## Pasar de las ramas desplegadas a un grafo con un ciclo

Se supone que se permite una reparación máxima dos veces. En total, se pueden realizar tres pruebas. Si cada intento se analiza por separado, se puede dibujar un árbol: si la primera prueba tiene éxito, todo termina; si falla, se procede al segundo intento. Si también falla el segundo intento, se procede al tercer intento.

![La expansión en árbol se repara hasta dos veces; cada prueba exitosa se completa desde la izquierda y los fallos se llevan a la siguiente reparación desde la derecha](../assets/02-unrolled-repairs.svg#es)
*Figura 3: Despliegue en forma de árbol cuando se realizan hasta dos reparaciones. En los tres tests se utilizó el mismo programa de prueba, pero se revisó el código escrito en cada ocasión.*

Cada corrección permitida añade una nueva llamada de modelo, escritura y prueba en el árbol. Si los pasos repetidos se combinan en un único `StepModel`, `StepWrite` y `StepTest`, y cuando la prueba falla pero aún es posible reparar, se hace que `StepTest` vuelva al `StepModel`, se obtiene un grafo dirigido con ciclos. El árbol en la Figura 3 no tiene ciclos, mientras que en la Figura 4 los vínculos de retorno reutilizan el mismo conjunto de posiciones de ejecución:

![Modelo, escritura, pruebas utilizan el mismo conjunto de nodos; cuando la prueba falla pero se puede reparar, el modelo vuelve desde la derecha; cuando tiene éxito, termina hacia abajo; cuando se agota el número de intentos, se reporta el fallo desde la izquierda](../assets/02-cyclic-control-flow.svg#es)

*Figura 4: Flujo de control después de combinar pasos repetidos. Los bordes de retorno permiten que el mismo nodo del modelo se ejecute varias veces; el número de correcciones se almacena en `State`.*

Después de reutilizar nodos, el número de veces y el contexto deben permanecer guardados. En el diagrama hay un solo nodo `model`, pero en los registros de ejecución pueden aparecer varias entradas `model`, donde cada entrada corresponde a una llamada real. La primera vez puede ser solo una solicitud, mientras que la segunda incluye el código actual y la salida de error. `State` permite que la segunda llamada al modelo reciba esta nueva entrada; `trace` nos permite ver que el programa realmente devuelve el modelo desde las pruebas y que todo termina después de escritura y prueba. El mismo diagrama puede manejar diferentes resultados de ejecución, y también podemos usar los registros de ejecución para distinguir cada ruta realmente recorrida.

## Encapsular el ciclo de generación de código y pruebas en un subgrafo

Al desarrollar menús posteriores, interfaces de pedidos y páginas para empleados, es posible que sea necesario seguir estos pasos: “generar o modificar código, escribir archivos, ejecutar pruebas, y corregir según los resultados de las pruebas fallidas”. Este proceso reutilizable puede ser encapsulado en un subproceso, y el proceso padre proporciona las necesidades que se desean implementar, los archivos que pueden modificarse y las pruebas que deben ejecutarse.

Por ejemplo, esta llamada requiere reparar la interfaz de pedidos, permitiendo escribir en `order.go` y ejecutar pruebas de la interfaz. En el futuro, cuando el dueño de la tienda necesite ajustar tanto los menús como los precios de los pedidos, el flujo padre podrá iniciar dos veces el codificación y las pruebas: una vez con el archivo de menús y las pruebas de menús, y otra vez con el archivo de interfaz de pedidos y las pruebas de precios. Las dos llamadas utilizan las mismas reglas de generación, escritura, prueba y reparación, pero los archivos procesados y las pruebas son diferentes. El subdiagrama aquí representa un proceso de ejecución que puede ser llamado repetidamente, pero no corresponde a alguna función de negocio en la aplicación de café.

![El flujo padre llama al subgráfico de codificación y pruebas, el subgráfico se detiene a la izquierda del nodo de juicio cuando está incompleto, y continúa a la derecha cuando está terminado](../assets/02-subgraph-return.svg#es)
*Figura 5: Las reglas de generación, escritura, prueba y reparación se incluyen en un nodo de subgrupo. El flujo padre continúa o se detiene según los resultados que devuelve el subgrupo.*

Después de que el proceso padre inicia una llamada, se espera a que el subproceso devuelva los resultados. Cuando el subproceso completa el cifrado y las pruebas, el proceso padre obtiene la información del archivo modificado y los resultados de las pruebas, y luego organiza los pasos de desarrollo siguientes. Cuando se agota el número de reparaciones, el subproceso devuelve una información de error, y el proceso padre detiene la tarea en base a ello. El subproceso todavía necesita guardar sus entradas, resultados de pruebas y número de reparaciones internamente; el ciclo se limita únicamente dentro de los límites claros de la llamada.

LangGraph permite combinar subgráficos en el gráfico padre. Cuando los gráficos padre e hijo comparten campos de estado, los subgráficos compilados pueden usarse directamente como nodos; cuando las estructuras de entrada y salida son diferentes, también se puede transformar la entrada en el nodo del gráfico padre, llamar al subgráfico y luego transformar el resultado devuelto. Los detalles sobre los límites de estado se explicarán en la implementación posterior. [Documentación de subgráficos de LangGraph](https://docs.langchain.com/oss/python/langgraph/use-subgraphs)

## Del flujo de control al motor de ejecución del grafo

Hasta ahora, en el procedimiento hay tres partes que interactúan entre sí:

| Concepto | Qué se guarda o ejecuta en el caso actual. |
|---|---|
| State, estado | Guardar los datos de entrada del modelo, las solicitudes a ser escritas, el resultado de pruebas más reciente y el número de correcciones realizadas, para que los pasos siguientes puedan utilizar la información dejada anteriormente. |
| Nodo, nodo | Los nodos de modelo generan solicitudes de escritura, los nodos de escritura actualizan los archivos, y los nodos de prueba ejecutan comandos y recopilan resultados. |
| Lado, lado | Después de la solicitud de generación del modelo, se procede a su escritura; una vez que la escritura del archivo tenga éxito, se inicia la prueba. Los resultados de la prueba determinarán si se completa el proceso, se devuelve el modelo corregido o se reporta un error. |

La API de grafos de LangGraph describe estas tres relaciones mediante Estado, Nodo y Borde. En el uso común de StateGraph, los nodos leen el estado y devuelven una actualización; durante el ejecución, las actualizaciones se fusionan según lo acordado, y luego se seleccionan los nodos siguientes mediante bordes fijos o condicionales. [LangGraph Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api)

En este programa en Go, se utiliza un `switch` de ejecución secuencial para escribir las operaciones de nodos y reglas de transición en funciones, actualizando directamente el estado local. Aunque ya puede mostrar ramas y bucles, aún no implementa la registración de nodos, la combinación de actualizaciones de estado, la programación paralela o la persistencia. En el futuro, el constructor tendrá que modificar tanto la interfaz de pedidos como los menús y páginas del vendedor; cuando estos tareas necesiten los mismos pasos para avanzar, extraeremos las reglas gradualmente al tiempo de ejecución del grafo.

El próximo artículo [《La división de responsabilidades en los sistemas de agentes: ejecución, marco y Harness》](03-runtime-framework-and-harness.md) seguirá el mismo cambio de archivo para ver qué devuelve el modelo, qué hacen las herramientas y cómo se selecciona el siguiente paso durante la ejecución, además de observar una vez más las solicitudes de archivos rechazadas.

[README correspondiente: Flujo de control y rutas de ejecución](../code/control-flow/README.md) muestra las formas de ejecución y los resultados de pruebas para cada ruta.
