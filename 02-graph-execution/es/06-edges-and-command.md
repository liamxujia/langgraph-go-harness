---
id: "edges-and-command"
number: "06"
unit: "2"
unit_title: "Seguir la ejecución de un grafo"
title: "Conectar nodos con Edges y devolver los cambios y el destino con Command"
author: "Liam Xu"
language: "es"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-11-29"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Conectar nodos con Edges y devolver los cambios y el destino con Command

Cómo construir un Agent Harness fiable en Go · Artículo 06 · [Índice de la unidad](README.md) · [Original en chino](../zh/06-edges-and-command.md)

El constructor escribe la interfaz de pedido en un archivo y luego ejecuta pruebas. La primera prueba falla, y el resultado es “缺少 id” (falta id). Esta tarea permite corregir un error; después, el constructor debería volver al nodo del modelo para solicitar la corrección. ¿Cómo se representa en el diagrama el camino que va desde la escritura hasta las pruebas, y luego desde las pruebas de nuevo al modelo?

## Determinar el siguiente paso con aristas fijas y condicionales

La conexión de un nodo al siguiente se llama arista. Como la prueba siempre se ejecuta después de escribir el archivo correctamente, podemos conectar `write` con `test` al construir el grafo. Es una **arista fija**. En el ejemplo de Go, `firstGraph` registra `{From: "write", To: "test"}` en `GraphDefinition.Edges`. Así quedan definidos el origen y el destino. [La arista fija en el grafo](../code/graph-semantics/main.go#L54)

La arista por la que se sale de `test` depende del resultado. Si la prueba pasa, se avanza a `preview`. Si falla y queda algún intento de reparación, se vuelve a `model`. Si se han agotado los intentos, se llega a `END`. Es una **arista condicional**. El ejemplo de Go registra la función de enrutamiento en `Routes["test"]`. El código que la llama le pasa el `State` que ya contiene el resultado de la prueba, y la función elige el destino. [Registro de la función](../code/graph-semantics/main.go#L60) · [Decisión tras la prueba](../code/graph-semantics/main.go#L79)

La función registrada en `Routes["test"]` llamará a `routeAfterTest(state, maxRepairs)`. `state` es el estado recibido, y `maxRepairs` es el límite de reparaciones establecido durante la construcción.

```go
func routeAfterTest(state State, maxRepairs int) string {
	if state.Result.Passed {
		return "preview"
	}
	if state.RepairCount >= maxRepairs {
		return END
	}
	return "model"
}
```

En términos de LangGraph, las conexiones predefinidas como `write → test` son aristas comunes, mientras que las conexiones que requieren condiciones, como las funciones de enrutamiento que leen el estado para elegir el siguiente paso, son aristas condicionales. [Aristas de LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api#edges)

## Qué resultados recibe la función de enrutamiento

El mensaje "缺少 id" al inicio es el resultado obtenido después de ejecutar realmente la interfaz de pedido. ¿Debe reparar el interfaz de pedido el modelo si el construidor ni siquiera puede iniciar `go test`? En el ejemplo de Go donde se ejecutan pruebas, la rama de prueba de `runGraph` obtiene los resultados en el orden siguiente y elige el siguiente paso. [Rama de prueba de runGraph](../../01-agent-and-harness/code/control-flow/main.go#L146)

```go
result, err := tools.Test()
if err != nil {
	return state, trace, err
}
state.Result = result
next = afterTest(state, maxRepairs)
```

Cuando el informe de prueba del interfaz de pedido tiene "缺少 id", `tools.Test()` guarda el output en `result.Output` y establece `result.Passed` en `false`. La orden de prueba ya se ejecutó y dio resultados, por lo que `err` es `nil`. `runGraph` guarda este resultado en el estado y lo pasa a `afterTest` para determinarlo. En otro caso, si el construidor no encuentra la orden `go` en el entorno de ejecución, `tools.Test()` devolverá un error de inicio. `runGraph` se devuelve directamente en el `if`, y la ruta se detiene en `test`, sin utilizar ninguna oportunidad de corrección. [Cómo los herramientas de prueba devuelven resultados y errores](../../01-agent-and-harness/code/control-flow/main.go#L47)

En el ejemplo de diagrama, los resultados de prueba de “缺少 id” se almacenan previamente en `State`, a partir de este paso de determinación de ruteo. El número de reparaciones realizadas es 0, que es menor que el límite de 1; por lo tanto, `routeAfterTest(state, 1)` devuelve `"model"`. El constructor también debe registrar esta reparación. En el ejemplo de flujo de control, la responsabilidad de esto recae en el llamador. Después de seleccionar el modelo por `afterTest`, `runGraph` lee el archivo que necesita ser reparado, y luego ejecuta `state.RepairCount++`. [¿Cómo preparar el reparado runGraph?](../../01-agent-and-harness/code/control-flow/main.go#L153)

## Devolver el número de reparaciones y el destino con un solo Command

La función que decide si se intenta una reparación puede devolver tanto el destino como el nuevo contador. Para ello, el ejemplo de Go define `Command`: `Goto` guarda el destino y `Update` utiliza el tipo de actualización parcial que devuelve el nodo de prueba. El programa `demoRoute` llama directamente a `decideAfterTest`, pasando el `State` con el resultado de la prueba y el límite de reparaciones, y recibe un `Command`. [Campos de Update](05-state-and-update.md#state-replacement) · [Código de decideAfterTest](../code/graph-semantics/main.go#L94)

```go
type Command struct {
	Update Update
	Goto   string
}

func decideAfterTest(state State, maxRepairs int) Command {
	next := routeAfterTest(state, maxRepairs)
	if next != "model" {
		return Command{Goto: next}
	}
	repairCount := state.RepairCount + 1
	return Command{Update: Update{RepairCount: &repairCount}, Goto: next}
}
```

Cuando el primer test falla, `next` se convierte en `model`, y la función añade un nuevo conteo de 1 a `Update.RepairCount`. En ese momento, el conteo en el estado original sigue siendo 0. Las líneas siguientes provienen de `demoRoute`; veamos cuándo el llamante escribirá 1 en el estado. [Código fuente de demoRoute](../code/graph-semantics/main.go#L205)

```go
state := State{Result: TestResult{Passed: false, Output: "缺少 id"}}
command := decideAfterTest(state, 1)
repairState := applyUpdate(state, command.Update)
fmt.Printf("开始修复：goto=%s，修复次数=%d\n", command.Goto, repairState.RepairCount)
```

```text
开始修复：goto=model，修复次数=1
```

El `model` proviene de `command.Goto`, y el 1 es el valor que `applyUpdate` escribe en `repairState.RepairCount`. De esta manera, el constructor registra este intento antes de planificar la reparación del modelo. El programa de experimentos imprime estos dos valores y luego compara los dos resultados con los resultados de prueba predefinidos. [Ejecutar el experimento route](../code/graph-semantics/README.md#运行)

Puede combinar esta llamada con los bordes de condición anteriores. `decideAfterTest` llama primero a `routeAfterTest` para obtener el nombre del siguiente paso. Si el retorno es `model`, `decideAfterTest` incluye el nuevo número de reparaciones y la dirección en `Command`, que luego se devuelve a `demoRoute`. Los nodos de LangGraph también pueden actualizar su estado y la dirección del siguiente paso a través de `Command` durante el tiempo de ejecución. [Command de LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api#update-and-goto)

## Tras un intento de reparación, la prueba puede pasar o volver a fallar

Volvamos a `repairState`. Se ha agotado una oportunidad de reparación, y probar de nuevo podría producir dos resultados. Supongamos que la prueba sigue reportando “缺少 id”. El experimento pasa el resultado de este fracaso a `applyUpdate`, y luego `decideAfterTest` lee el estado actualizado.

```go
failed := TestResult{Passed: false, Output: "仍缺少 id"}
failedState := applyUpdate(repairState, Update{Result: &failed})
exhausted := decideAfterTest(failedState, 1)
```

`failedState.RepairCount` ya es 1, así que `exhausted.Goto` es `END`. Y partiendo del mismo `repairState`, supongamos que la interfaz corregida pasó los pruebas.

```go
passed := TestResult{Passed: true, Output: "ok"}
passedState := applyUpdate(repairState, Update{Result: &passed})
completed := decideAfterTest(passedState, 1)
```

Esta vez, `completed.Goto` es `preview`, y después se puede terminar la tarea por el borde fijo `preview → END`. Al combinar estos dos resultados con la decisión inicial de iniciar la corrección, se podrá ver cuándo se actualizará el contador.

| Estado después del testeo (hasta una reparación máxima) | `Command.Goto` | `Command.Update.RepairCount` | Número de reparaciones después de la aplicación |
| ---------------------------- | -------------- | ------------------------ | ---------------- |
| Primera falla, 0 reparaciones realizadas. | `model` | Señalando al nuevo valor 1 | 1 |
| Todavía falló después de la reparación; se reparó 1 vez. | `END` | `nil` | 1 |
| Aprobado después de la reparación. Se ha reparado 1 vez. | `preview` | `nil` | 1 |

Solo la primera línea debe iniciar la reparación. Las dos últimas líneas omiten `Update.RepairCount`, y el llamador mantiene el valor original de 1. Incluso si se agota el número de reparaciones, se puede generar una vista previa para las interfaces que pasaron la prueba.

## Ambos caminos llegan a END. ¿Cómo saber si la prueba ha pasado?

Mira la línea en la que se pasa el test. La ruta de prueba selecciona `preview`, el nodo de visualización genera un formulario de pedido y luego se puede terminar. Por lo tanto, `firstGraph` registra una arista fija `preview → END`, mientras que si se puede acceder a `preview` depende de la ruta de prueba. Si al construir la estructura en LangGraph se registra adicionalmente una arista fija `test → preview`, cuando falla la prueba, incluso si `Command` selecciona `model`, durante el ejecución se planearán tanto la corrección como la visualización. [Arista fija registrada en el diagrama](../code/graph-semantics/main.go#L54) · [Explicación de LangGraph sobre las aristas fijas y Command](https://docs.langchain.com/oss/python/langgraph/graph-api#update-and-goto)

Cuando el test sea aprobado, el camino es `test → preview → END`. La `Update` que devuelve el nodo de previsualización solo incluye `Reports`. Aplica esta actualización en `passedState`, y el formulario se agregará a la lista de informes, mientras que `Result.Passed` sigue siendo `true`. [Actualización devuelta por el nodo de previsualización](../code/graph-semantics/main.go#L156)

Si el restablecimiento sigue fallando, la ruta es `test → END`. `failedState.Result.Passed` corresponde a `false`, y en `Result.Output` todavía queda “falta el id”. Ambas rutas se representan con `END` para indicar que esto es todo. La parte que llama debe informar al usuario si la prueba fue exitosa o qué se reportó en caso de fallo. Estas dos informaciones pueden leerse en el `Result` guardado al final.

Si los campos de pedido y el estado de respuesta son verificados por dos nodos, cada nodo podría devolver un informe. ¿Cómo puede el llamante escribir ambos informes en `Reports`? [Próximo artículo](07-reducer-semantics.md) comienza con estas dos verificaciones.
