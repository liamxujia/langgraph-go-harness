---
id: "state-node-and-edge"
number: "04"
unit: "2"
unit_title: "Seguir la ejecución de un grafo"
title: "De un flujo fijo a un grafo: separar nodos, estado y conexiones"
author: "Liam Xu"
language: "es"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-11-29"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# De un flujo fijo a un grafo: separar nodos, estado y conexiones

Cómo construir un Agent Harness fiable en Go · Artículo 04 · [Índice de la unidad](README.md) · [Original en chino](../zh/04-from-rungraph-to-langgraph.md)

Al modificar el pedido en el constructor, primero se pasa la solicitud al modelo de simulación. El modelo devuelve una solicitud de escritura que incluye la ruta del archivo objetivo y el código a escribir. El constructor pasa la solicitud a la herramienta de archivos; una vez que se escribe con éxito, se ejecuta la prueba. Si la prueba tiene éxito, la tarea termina. Si la prueba falla, pero el número de correcciones no se ha agotado, el constructor vuelve a escribir el código que acaba de escribir y lo envía junto con los resultados de fallo de la prueba al modelo. En el artículo anterior también se probaron ambas situaciones con el mismo programador de programación. Cuando el modelo devuelve el código correcto en la primera vez, la prueba pasa en una sola ejecución. Cuando el modelo solicita modificar `staff.html`, la herramienta de archivos rechaza la escritura, y el programa se detiene en ese punto.

El `switch` de `runGraph` controla esos recorridos. Si queremos generar una vista previa cuando pase la prueba, tendremos que añadir esa operación y cambiar el destino de la rama de éxito: el programa debe pasar por la vista previa antes de terminar. De momento, el trabajo de cada paso, las conexiones entre pasos y los datos de la ejecución se encuentran en una sola función.

En este artículo describiremos el proceso con la estructura de Go `GraphDefinition`. La llamada al modelo, la escritura del archivo y la prueba serán tres nodos. El grafo registra sus nombres y funciones, y dos aristas fijas los conectan en ese orden. Después de la prueba, una función de enrutamiento elige el camino según el resultado y el número de reparaciones. En cada llamada, `runGraph` crea un nuevo `State` para guardar el resultado de la prueba y el contador de reparaciones de esa tarea. Añadiremos también la vista previa al grafo para poder ver el formulario de pedido cuando pase la prueba.

## De la llamada al modelo a la escritura del archivo

¿Cómo llega el código devuelto por el modelo a las herramientas de archivo? Primero, observe `runGraph` del último bloque. El llamador pasa la función del modelo, los archivos y las herramientas de prueba, además del número máximo de correcciones permitidas. Al finalizar la función, devuelve el estado de la tarea y el camino recorrido al llamador. Si hay un error durante el proceso, el llamador también recibe la causa del error. [Función completa](../../01-agent-and-harness/code/control-flow/main.go#L128) · [Ejemplo de ejecución de los artículos 02–03](../../01-agent-and-harness/code/control-flow/README.md#运行与结果)

`runGraph` utiliza `state` para almacenar los datos que se pasarán a la siguiente etapa, y `next` determina en qué rama entrará el siguiente ciclo. Al comenzar cada ciclo, el programa primero agrega `next` en el registro de ruta `trace`, y luego entra en `switch`. En el primer ciclo, el valor de `next` es `StepModel`. A continuación, se destacan las dos ramas: la llamada al modelo y la escritura de archivos.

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

En la primera línea, se almacena la solicitud de escritura devuelta por el modelo en `state.Request`. En la siguiente línea, se cambia `next` a `StepWrite`. Durante el siguiente ciclo, el programa entra en la rama de escritura, y la herramienta de archivos puede leer el path del archivo y el código de la solicitud anterior. Si la herramienta rechaza la escritura, `runGraph` regresa directamente de la rama. Solo cuando la escritura tiene éxito, el programa ejecuta `next = StepTest`.

Dibuja estos dos ramas en un diagrama, el llamado al modelo y la escritura de archivos son dos nodos, `next = StepWrite` corresponde a un arco que va de `model` a `write`. La primera generación de código utiliza este arco, al igual que la corrección posterior de código, por lo que en el diagrama solo es necesario definirlo una vez. En cuanto a la versión de código que se escribirá en `order.go`, el nodo de escritura puede leerse desde el `state.Request` actual. [State del constructor](../../01-agent-and-harness/code/control-flow/main.go#L90)

En la rama de prueba, el siguiente paso es ver los resultados de esta prueba. `runGraph` primero registra los resultados en `state.Result`, y luego llama a `afterTest`. Si la prueba tiene éxito, la tarea se termina. Si falla, la función también debe ver si se ha agotado el número de correcciones necesarias antes de decidir si volver al modelo para continuar las correcciones o terminar con el fracaso. [Código de la rama de prueba](../../01-agent-and-harness/code/control-flow/main.go#L146)

## Registrar los nodos y sus conexiones en Go

A continuación, se utiliza un struct `GraphDefinition` en el lenguaje Go para describir el proceso que se observó en `runGraph`. En la figura, se guarda una tabla con los nombres de los nodos y las funciones correspondientes. Las funciones de la tabla tienen el mismo signature: reciben el estado actual `State` y devuelven los cambios generados en `Update`. Aquí se utiliza un `State` simplificado que incluye los resultados de pruebas, el número de correcciones aplicadas y los informes de los nodos. [Definiciones de State y Update](../code/graph-semantics/main.go#L18)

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

`Nodes` nos permite encontrar la función para los nodos de escritura con el nombre `"write"`. En `Edges`, una arista fija requiere solo dos nombres: `From` es el punto de partida y `To` es el punto de llegada. Para probar cómo elegir el siguiente nodo según el resultado, colocamos sus nombres y la función de ruteo en `Routes`. La función de ruteo recibe el estado actual y devuelve el nombre del siguiente paso.

Por ejemplo, con `model → write`, al escribirlo en `Edges`, los `model` y `write` en ambos extremos deben tener funciones correspondientes en `Nodes`. Las `START` y `END` son excepciones. La primera se utiliza solo como punto de partida, y la segunda solo como punto de llegada; en ninguno de los dos casos se necesita registrar una función. Los nombres devueltos por las pruebas de rutas también siguen esta regla y pueden apuntar a nodos de trabajo registrados o a `END`.

Con estos tres campos, se puede escribir el proceso para modificar el pedido en el constructor. Esta vez se añade un nodo para generar una vista previa del formulario de pedido. El `firstGraph` siguiente recibe las funciones de los cuatro nodos y el límite de número de correcciones, y devuelve la definición de este gráfico. [firstGraph código fuente](../code/graph-semantics/main.go#L49)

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

Siguiendo los tres lados fijos anteriores, desde `START` se llega a `model`, `write` y `test`. En `test`, la función de ruta primero mira `state.Result.Passed`. Si la prueba es exitosa, se devuelve `preview`; después de generar el preview, el cuarto lado fijo se dirige desde `preview` hacia `END`. Si la prueba falla, cuando se agota la oportunidad de corrección, se devuelve directamente `END`, y si hay otra oportunidad, se devuelve `model`. Por lo tanto, la última corrección, si pasa la prueba, también genera un preview. [Código de la función de ruta](../code/graph-semantics/main.go#L79)

`Nodes["preview"]` la función que corresponde devuelve el HTML de un formulario de pedido. En el formulario hay un botón “Americano 18 dólares” que utiliza las mismas interfaz y nombres de campo del orden anterior. Al hacer clic en el botón, el navegador enviará a `/orders` con `product_id=americano`. [Código fuente del nodo de previsualización](../code/graph-semantics/main.go#L156)

El programa de ejemplo primero llama al nodo del modelo simulado, imprime el informe del nodo y los bordes fijos en el gráfico, y luego entrega tres estados al enrutamiento de prueba. Solo cuando el enrutamiento selecciona `preview`, el programa extrae la función del nodo con ese nombre, la llama y imprime el formulario de respuesta. [Código de ejemplo](../code/graph-semantics/main.go#L168) · [Ejemplo `graph` para ejecutar este artículo](../code/graph-semantics/README.md#运行)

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

Solo después de esa línea que pasó las pruebas hay un formulario. Las dos rutas en el diagrama finalmente llegan a `END`, y si pasaron las pruebas, se registra en `state.Result.Passed`. [Entrada y punto final de LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api#end-node)

![Entrar en model, write y test en orden desde START. Cuando se aprueba la prueba, primero se pasa a preview y luego a END; si falla y se agota el número de correcciones, se va directo a END, y si es posible corregirlo, se regresa al lado derecho para volver a model](../assets/04-first-graph.svg#es)

_Figura 1: La llamada al modelo, la escritura de archivos y las pruebas ocupan cada uno un cuadro. La función de enrutamiento dentro del rombo selecciona una vista previa, una corrección o un cierre según los resultados de las pruebas y el número de correcciones realizadas._

En la función de ruta, debe seleccionar `preview`, primero leyendo el resultado de esta prueba exitosa. Supongamos que el interfaz de pedidos acaba de ser reparada una vez; el nodo de prueba necesita actualizar el `Result` en el estado de 'fallido' a 'exitoso', y `RepairCount` debe seguir siendo 1. ¿Cómo puede el nodo de prueba devolver solo el nuevo resultado de la prueba? En el siguiente artículo explicaremos el papel de `Update` con esta actualización. [Artículo 05](05-state-and-update.md)
