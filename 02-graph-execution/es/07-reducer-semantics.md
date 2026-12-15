---
id: "reducer-semantics"
number: "07"
unit: "2"
unit_title: "Seguir la ejecución de un grafo"
title: "Cómo combina un Reducer los cambios de estado: sustitución, adición y conflictos"
author: "Liam Xu"
language: "es"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-30"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Cómo combina un Reducer los cambios de estado: sustitución, adición y conflictos

Cómo construir un Agent Harness fiable en Go · Artículo 07 · [Índice de la unidad](README.md) · [Original en chino](../zh/07-reducer-semantics.md)

El constructor volvió a probar la interfaz de pedido corregida y obtuvo nuevos resultados. En este momento, `Result` en State debe almacenar el último test, y los resultados anteriores de fallo pueden ser eliminados. El mismo código de interfaz también debe soportar las verificaciones de campos y las verificaciones de estado de respuesta. Para que se puedan ver los dos resultados en la vista previa del formulario de pedido, el constructor debe guardar ambos informes.

Después de guardar el informe de verificación de campos en la lista, si se reemplaza con el informe de verificación de estado de respuesta, solo se verá el último elemento. Por el contrario, al agregar cada resultado de prueba, los rutas posteriores no pueden determinar directamente si la prueba reciente fue exitosa con `Result.Passed`. La información que guarda el campo determina cómo recibe las actualizaciones.

## De sobrescribir un resultado a añadir informes

Los experimentos anteriores definieron tres estados: `Result` almacena los resultados de pruebas recientes, `RepairCount` almacena el número de reparaciones y `Reports` almacena los informes de inspección. Los nodos devuelven los resultados de esta ocasión a través de `Update`, para más detalles, véase [State y Update](05-state-and-update.md#state-replacement).

Para `Result`, se realiza una actualización completa en una sola vez. Por ejemplo, si el valor anterior es `TestResult{Passed: false, Output: "缺少 id"}` y el nuevo es `TestResult{Passed: true, Output: "ok"}`, después de aplicar la actualización, el estado se mantiene en el último valor. Esto coincide con el propósito de “pruebas de resultados recientes”.

Para `Reports`, queremos mantener la lista antigua además del contenido nuevo. En el artículo 05, la función `applyUpdate` implementó esta regla usando `append`. Los valores antiguos de los campos de recepción y la función que calcula el nuevo valor se denominan Reducer. Al expresar las reglas en forma de relaciones, se pueden leer como:

```text
覆盖：新测试结果 = 本次交回的测试结果
追加：新报告列表 = 已有报告列表 + 本次新增报告
```

LangGraph establece los Reducer según las claves en el estado; cuando no se especifica explícitamente, se utiliza la superposición. Por lo tanto, un campo de lista tampoco se agrega automáticamente solo debido al tipo de lista, es necesario declarar explícitamente la forma de combinación. [Descripción de los Reducer de LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api#reducers)

En `Reports` ya hay un registro de “Iniciar verificación”. A continuación, se envían dos informes predefinidos con `Update` para simular la verificación de campos de pedido y el estado de respuesta.

```go
state := State{Reports: []string{"开始检查"}}
updates := []Update{
	{Reports: []string{"订单字段检查：通过"}},
	{Reports: []string{"响应状态检查：通过"}},
}
```

## Qué ocurre cuando dos nodos escriben en el mismo campo de valor único

Supongamos que la verificación de los campos de pedido pasa, pero la verificación del estado de respuesta falla. Si ambos nodos escriben su conclusión en `Result`, ¿cuál se debe conservar?

Si se cubren de forma simple y secuencial, la actualización que viene después determina el valor final. Sin embargo, la secuencia en la lista no expresa la regla de si “todo el interfaz está funcionando correctamente”. Incluso si se utiliza un bloqueo para las operaciones de asignación, para evitar que dos escrituras modifiquen la memoria al mismo tiempo, todavía no se indica qué conclusión debe adoptarse.

Esto es diferente de cuando se escribe una vez antes y otra vez después de la corrección del mismo nodo de prueba. Este último ocurre en dos rondas ejecutadas en orden, y la segunda ronda representa realmente una versión actualizada de la prueba; los resultados de la primera ronda pertenecen al mismo conjunto de trabajo, sin que haya una relación de “la ronda posterior es más nueva que la anterior”. Por ahora, se denomina “una ronda” al trabajo que se recopila y combina juntos; en el siguiente artículo se explicará cómo se divide esto durante la ejecución.

En LangGraph, si no se especifica un Reducer para un campo, cuando dos nodos actualizan ese campo en la misma ronda, se desencadena `INVALID_CONCURRENT_GRAPH_UPDATE`. [Conflicto de actualización en la misma ronda de LangGraph](https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CONCURRENT_GRAPH_UPDATE)

En el ejemplo de Go, `Result` y `RepairCount` también reciben al máximo una actualización por ronda. Los informes de ambas verificaciones pueden almacenarse por campo, y en este caso se opta por agregarlos individualmente a la misma lista `Reports`.

Si se desea un resumen automático, cada informe puede registrar el nombre de la comprobación con `Name` y si pasó con `Passed`. Las comprobaciones de campos de pedido y los estados de respuesta deben ser exitosos para que todo sea aceptado.

<a id="merge-round-updates"></a>

## Cómo se combinan las actualizaciones de una ronda

En el ejemplo de Go se define `applyRoundUpdates`, que aplica los `Update` entregados por cada nodo en la ronda a la copia `next` del `State` al inicio de la ronda. Cuando la combinación tiene éxito, la función devuelve `next`. Si ambos nodos escriben `Result` o `RepairCount`, devuelve el estado original y el error. [Código de la función de combinación](../code/graph-semantics/main.go#L112)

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

Dos variables booleanas indican si se ha recibido una escritura en el campo correspondiente en esta ronda. Ambas se establecen en `false` al inicio de cada llamada, lo que no impide que la siguiente ronda actualice nuevamente el mismo campo. Incluso si el valor devuelto por el segundo nodo en esta ronda es exactamente igual al del primer nodo, esta ejecución rechaza la segunda escritura: la regla se basa en la cantidad de escrituras, no en si los valores son diferentes.

Función de experimento `demoReducer` pasa el `state` preparado anteriormente y dos informes a `applyRoundUpdates`. Después de que la combinación sea exitosa, imprime `next.Reports`. [Código de ejemplo](../code/graph-semantics/main.go#L225)

```go
next, err := applyRoundUpdates(state, updates)
if err != nil {
	panic(err)
}
fmt.Printf("合并：%s\n", strings.Join(next.Reports, " | "))
```

El “inicio de verificación” inicial se mantiene en el primer ítem de la lista, y las dos actualizaciones se añaden uno después del otro, por lo que el resultado es:

```text
合并：开始检查 | 订单字段检查：通过 | 响应状态检查：通过
```

Prepara dos actualizaciones de `Result`. En el resultado del experimento, usa los textos `A` y `B` para distinguirlos; aquí no nos importa el resultado específico de los dos tests, sino observar qué sucede cuando se escribe un campo al mismo tiempo. La llamada siguiente sigue pasando la `state` inicial que solo indica "inicio de verificación".

```go
a, b := TestResult{Output: "A"}, TestResult{Output: "B"}
_, err = applyRoundUpdates(state, []Update{{Result: &a}, {Result: &b}})
fmt.Printf("冲突：%v\n", err)
```

`applyRoundUpdates` escribe `a` en `next.Result` y establece `resultWritten` como `true`. Al procesar `b`, descubre que en esta ronda ya se escribió `Result`, por lo que devuelve el estado original y el error. `demoReducer` recibe este error con `err` y lo imprime.

```text
冲突：同一轮有多个节点写入 Result
```

## El orden de incorporación afecta a la lista resultante

En el experimento de Go, `updates[0]` es el informe de campo de pedido y `updates[1]` es el informe de estado de respuesta. `applyRoundUpdates` recorre la sucesión de arriba abajo y añade cada informe al final de la lista. La segunda llamada pasa `[]Update{updates[1], updates[0]}`, por lo que esta vez se añade primero el informe de estado de respuesta. [Código para intercambiar dos actualizaciones](../code/graph-semantics/main.go#L236)

```text
交换更新顺序：开始检查 | 响应状态检查：通过 | 订单字段检查：通过
```

Al compor, llamamos a los nodos de verificación de campos de pedido `a_fields`, a los nodos de verificación de estado de respuesta `z_status` y conectamoslos desde el mismo punto de partida. Cuando LangGraph se prepara para la tarea de este ciclo, genera **caminos de tarea** para cada verificación según el método de activación y el nombre del nodo. Cuando ambas verificaciones se completan, se ordenan y se actualizan según estos dos caminos durante el ejecución. Ambos nodos son activados por enlaces fijos, y solo los nombres de los nodos difieren en el camino, por lo que el informe se agrega primero según el orden lexicográfico de `a_fields`. [Lugar donde se genera el camino de tarea durante la ejecución](https://github.com/langchain-ai/langgraph/blob/1.3.0/libs/langgraph/langgraph/pregel/_algo.py#L461) · [Lugar donde se actualiza la aplicación al final del ciclo](https://github.com/langchain-ai/langgraph/blob/1.3.0/libs/langgraph/langgraph/pregel/_algo.py#L241)

En la misma figura, solo cambia el orden de finalización de dos nodos, mientras que el orden de los dos informes permanece igual. Cambia los nombres de los nodos a `z_fields` y `a_status`, y sigue haciendo que la verificación del estado de respuesta se complete primero, pero ahora el informe del estado de respuesta aparece en primer lugar. La interfaz pública de LangGraph no garantiza que las actualizaciones paralelas estén ordenadas por nombre de nodo. Si la página requiere que el informe de campos de pedido siempre esté en primer lugar, el constructor debe especificar claramente este orden al mostrarlo. [LangGraph Branch Paralela y Orden de Resultados](https://docs.langchain.com/oss/python/langgraph/graph-api-control-flow#run-graph-nodes-in-parallel)

## Qué ocurre al añadir una lista vacía o repetir un informe

Partiendo de la misma estado de los tres informes existentes, el experimento llama a `applyUpdate` dos veces. Una vez con una lista vacía y otra con un informe de verificación de campos de pedido ya registrado. [Código fuente de las dos llamadas](../code/graph-semantics/main.go#L241)

```text
追加空列表后 3 条；重复追加字段报告后 4 条
```

En ambas llamadas se conservaron los tres informes originales. Después de la segunda llamada, "Comprobación de campos de pedido: aprobado" apareció dos veces, ya que `append` se añade uno por uno, incluso si el contenido de los informes es exactamente el mismo.

Ahora, los informes de las dos verificaciones pueden combinarse según lo acordado, y los conflictos en los campos de valor único también fallan explícitamente. Sin embargo, al ejecutarse la segunda verificación, ¿debería haberse visto el informe devuelto por la primera? [Próximo artículo](08-super-step.md) explicará, a lo largo de una ronda completa, la relación entre la lectura de entrada por los nodos, la recopilación de actualizaciones y la generación del siguiente estado.

[README correspondiente: Experimentos de cobertura, agregación y conflicto](../code/graph-semantics/README.md#运行) muestra los resultados de ejecución para la combinación de informes, intercambio de orden, actualizaciones vacías y agregaciones repetidas.
