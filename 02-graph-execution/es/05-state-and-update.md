---
id: "state-and-update"
number: "05"
unit: "2"
unit_title: "Seguir la ejecución de un grafo"
title: "Cómo lee State un nodo y devuelve sus cambios con Update"
author: "Liam Xu"
language: "es"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-30"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Cómo lee State un nodo y devuelve sus cambios con Update

Cómo construir un Agent Harness fiable en Go · Artículo 05 · [Índice de la unidad](README.md) · [Original en chino](../zh/05-state-and-update.md)

Después de una corrección en la interfaz de pedido, el constructor volvió a ejecutar pruebas y obtuvo un resultado exitoso. En ese momento, el estado indica `RepairCount=1`, pero el resultado de la prueba más reciente sigue mostrando información de fallo antes de la corrección. Las etapas de prueba necesitan reemplazar los resultados antiguos por nuevos, para que las siguientes verificaciones sepan que la interfaz ha pasado.

El [`runGraph`](../../01-agent-and-harness/code/control-flow/main.go#L128) del constructor guarda el resultado del test con `state.Result = result`, y la cantidad de reparaciones `state.RepairCount` sigue siendo 1. Ahora, para que el llamador actualice únicamente `Result`, ¿qué debería devolver el nodo independiente de los pasos de prueba?

<a id="state-replacement"></a>

## Qué se pierde al devolver el estado completo

Para observar de manera concentrada el proceso de actualización, primero se guardan los resultados de pruebas y el número de correcciones en el State original, y luego se añade una lista con los informes de inspección. La entrada del modelo y las solicitudes de archivos permanecen en el compilador completo anterior; en este experimento no son necesarias.

```go
type TestResult struct {
	Passed bool
	Output string
}

type State struct {
	Result      TestResult
	RepairCount int
	Reports     []string
}
```

Supongamos que un nodo de prueba devuelve `State{Result: result}`, y el llamador reemplaza el valor anterior del estado con ese valor. En ese caso, `RepairCount` se convertiría en 0, el valor cero correspondiente a `int` en el lenguaje Go, y los valores existentes, como `Reports`, también desaparecerían. El nodo solo quería actualizar el resultado de la prueba, pero al mismo tiempo cubría datos que no había procesado.

Permitir que los nodos copien todo el estado de entrada antes de realizar modificaciones también puede evitar este problema en el ejemplo. Sin embargo, si dos nodos parten del mismo estado antiguo y devuelven una copia completa de ese estado, el llamador debe determinar qué campos son resultados nuevos y cuáles son simplemente los valores antiguos que los nodos trajeron. Devolver todos los campos no ayuda a entender claramente qué fue modificado en realidad.

Por lo tanto, definimos un tipo separado para los valores de retorno de los nodos, llamado Update, que significa actualización:

```go
type Update struct {
	Result      *TestResult
	RepairCount *int
	Reports     []string
}
```

`State.Result` almacena el resultado actual del test. `Update.Result` es un puntero que apunta a `TestResult`. En el lenguaje Go, el valor nulo de un puntero es `nil`, lo que significa que no apunta a ninguna variable. Si en el `Update` devuelto por el nodo se omite `Result`, ese puntero será `nil`, y el llamador conservará el resultado original del test. Si el puntero apunta al nuevo resultado del test, el llamador reemplazará el resultado antiguo con este nuevo resultado.

`Update.RepairCount` utiliza `*int` porque el valor 0 también es un número válido de reparaciones. Supongamos que ya se ha realizado 1 reparación; cuando el nodo devuelve `Update{}`, `RepairCount` es `nil`, y el llamador mantiene el valor original de 1. Si el nodo quiere restar la cuenta a cero, primero puede escribir `zero := 0`, y luego devolver `Update{RepairCount: &zero}`. En este caso, el puntero apunta a la variable `zero`, y el llamador lee su valor 0 para escribirlo en el siguiente estado.

`Reports` utiliza una regla diferente por ahora: contiene los informes nuevos, y el llamador los agrega después de la lista original. Por lo tanto, una lista vacía indica que no hay informes nuevos, y es necesario definir una operación separada para limpiar la lista. En la sección específica de Reducer se explicará por qué los campos requieren reglas diferentes.

## Cómo devolver el resultado de la prueba al código que hizo la llamada

El constructor llama a [`runTests`](../../01-agent-and-harness/code/control-flow/main.go#L47) para ejecutar `go test`, obteniendo los resultados de pruebas de la interfaz de pedido. El experimento siguiente asigna directamente un resultado exitoso `passed`, y vemos cómo cambia el estado cuando el nodo solo devuelve `Update{Result: &passed}`.

[`demoUpdate`](../code/graph-semantics/main.go#L194) pasa el estado original y esta actualización a `applyUpdate`, obteniendo el estado siguiente `after`. Luego, el experimento comienza desde el mismo `after` y compara los resultados con y sin omisión de `RepairCount`, y con este último puesto en 0.

```go
func demoUpdate() {
	before := State{Result: TestResult{Passed: false, Output: "缺少 id"}, RepairCount: 1}
	passed := TestResult{Passed: true, Output: "ok"}
	after := applyUpdate(before, Update{Result: &passed})
	fmt.Printf("更新：原结果=%q，新结果=%q，修复次数=%d\n", before.Result.Output, after.Result.Output, after.RepairCount)
	unchanged := applyUpdate(after, Update{})
	zero := 0
	reset := applyUpdate(after, Update{RepairCount: &zero})
	fmt.Printf("省略 RepairCount：%d；显式写入 0：%d\n", unchanged.RepairCount, reset.RepairCount)
}
```

Después de ejecutarlo, se obtiene:

```text
更新：原结果="缺少 id"，新结果="ok"，修复次数=1
省略 RepairCount：1；显式写入 0：0
```

`before` sigue guardando la salida anterior de error, mientras que los resultados de prueba en `after` han pasado. Ambos estados de `RepairCount` son 1, ya que esta Update no lo cambió. La segunda línea verifica la razón por la que se eligió `*int` anteriormente. Al omitar `RepairCount`, el llamador mantiene el valor original de 1. Al pasar `&zero`, el llamador lee el 0 explícito del nodo y establece el número de reparaciones en 0.

`Result` sigue esta convención. El nodo se devuelve como `&TestResult{Passed: false}`, lo que indica que la prueba falló. El llamador reemplazará todo el `TestResult`, por lo que en el nuevo resultado `Passed` será `false`, el `Output` omitido tendrá una cadena vacía y el resultado original también será reemplazado.

Los nodos de LangGraph también devuelven resultados mediante la entrega de actualizaciones locales, sin necesidad de mostrar el estado completo en cada vez. Sus actualizaciones de diccionario pueden expresarse de forma abreviada usando "incluye este clave"; nuestras estructuras de Go utilizan campos opcionales para mostrar esta misma diferencia. [Ejemplo de actualización de estado de LangGraph](https://docs.langchain.com/oss/python/langgraph/use-graph-api)

## El código que hizo la llamada aplica la actualización

Abajo se despliega `applyUpdate`. Recibe el estado original y una actualización, y devuelve el estado después de la actualización:

```go
func applyUpdate(state State, update Update) State {
	next := state
	next.Reports = append([]string(nil), state.Reports...)
	if update.Result != nil {
		next.Result = *update.Result
	}
	if update.RepairCount != nil {
		next.RepairCount = *update.RepairCount
	}
	next.Reports = append(next.Reports, update.Reports...)
	return next
}
```

`next := state` Copia primero los campos existentes. Luego, dos verificaciones se ocupan solo de las actualizaciones reales: si `Result` tiene un valor, se reemplaza el resultado del test; si `RepairCount` tiene un valor, se reemplaza el conteo. Finalmente, el informe actual se agrega a `next.Reports`, y se devuelve el estado siguiente.

¿Por qué hay que copiar por separado `Reports` después de copiar el estructura? Porque las secuencias en Go guardan referencias al array subyacente. Si se copia directamente la secuencia, ambas secuencias podrían usar el mismo array; al modificar un elemento en una secuencia, la otra podría ver los cambios. `append([]string(nil), state.Reports...)` prepara un almacenamiento independiente para los elementos existentes, lo que permite generar un nuevo estado sin alterar los informes antiguos. [Secuencia de Go y array subyacente](https://go.dev/blog/slices-intro)

Esta forma de copiar corresponde al tipo actual: los elementos de la lista son cadenas de texto, y los demás campos también son valores. En el futuro, al agregar map, punteros o estructuras anidadas que contienen datos mutables en State, también será necesario verificar si esos datos comparten información; simplemente escribir `next := state` no producirá una copia profunda de cualquier estructura.

Tanto el nodo de prueba como la función de ruteo posterior necesitan el estado de esta tarea. Cuando el nodo de prueba recibe `State`, en `Result` también se guarda el fallo anterior. Después de que la prueba vuelva a ser exitosa, el nodo devuelve `Update{Result: &passed}`. La parte llamante usa `applyUpdate` para escribir el resultado de esta vez en el estado siguiente y luego lo pasa a la función de ruteo. De esta manera, `Result.Passed` que lee la función de ruteo es `true`, lo que permite entrar en los pasos de previsualización.

Si la verificación de los campos del pedido y la verificación del estado de la respuesta se distribuyen entre dos nodos, el llamante recibirá dos `Update`. Cada nodo entregará un informe de verificación, y el llamante podrá agregar ambos a `Reports`. Si ambos nodos solicitan reemplazar `Result` en la misma ronda, el llamante también podrá detectar conflictos antes de la actualización. En el futuro, cuando necesite rastrear de dónde proviene un informe, basta con anotar el nombre del nodo y el `Update` que entregó durante la actualización para localizar su origen.

En el nodo de prueba, solo se ingresa `Result` en `Update`, y el llamante solo reemplaza el resultado de la prueba. La cantidad de reparaciones `RepairCount` sigue siendo 1, y los informes de inspección existentes en `Reports` también se conservan. Además, cuando falla la prueba, se debe decidir en qué nodo pasar y actualizar la cantidad de reparaciones antes de comenzar las reparaciones. [Siguiente](06-edges-and-command.md) combinará la selección del siguiente paso y el cambio de estado en la misma ejecución, comparando el papel de Edge y Command.

[README correspondiente: Experimentos State y Update](../code/graph-semantics/README.md#运行) enumera las comandas de ejecución, la preservación de entradas y las formas de verificar las actualizaciones con valor cero.
