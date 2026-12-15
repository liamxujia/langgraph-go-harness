---
id: "super-step"
number: "08"
unit: "2"
unit_title: "Seguir la ejecución de un grafo"
title: "Superpasos: lecturas en paralelo, aplicación de los cambios y siguiente ronda"
author: "Liam Xu"
language: "es"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-12-09"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Superpasos: lecturas en paralelo, aplicación de los cambios y siguiente ronda

Cómo construir un Agent Harness fiable en Go · Artículo 08 · [Índice de la unidad](README.md) · [Original en chino](../zh/08-super-step.md)

El constructor está preparado para realizar la verificación de campos y la verificación del estado de respuesta en la misma versión de la interfaz de pedido. Ninguna de estas tareas necesita el resultado de la otra, y pueden comenzar desde la misma entrada. Después de pasar el test, esperamos ver los informes de ambas verificaciones debajo del formulario de pedido. Para generar este preview, ¿cuándo debe enviar el constructor el informe a `preview`?

Se ha determinado cómo se añaden los informes anteriores, pero ahora hay que decidir cuándo ocurrirán esas adiciones. Si el primer examen se ejecuta y se modifica State de inmediato, los siguientes exámenes podrían leer el nuevo informe; si se combinan todos los actualizaciones después, los dos exámenes leerán el estado al inicio de esta ronda. Esta diferencia en el orden de ejecución cambiará las informaciones que los nodos pueden utilizar.

## Dividir la ejecución del grafo en rondas

Mira primero el `firstGraph` definido anteriormente. Se necesitan tres etapas para completar una generación, escritura y prueba según el camino `model → write → test`. Cuando las pruebas son exitosas, en la cuarta ronda se ejecuta `preview` para generar un preview, y luego se llega a `END`. Si las pruebas fallan y hay oportunidad de corregir errores, en la cuarta ronda vuelve al `model`. [Definición del gráfico y ruta de pruebas](04-from-rungraph-to-langgraph.md)

En este artículo, `demoRound` comienza con las verificaciones, mostrando solo el caso en que ambas pasan. En la primera ronda se realizan la verificación de campos de pedido y la verificación del estado de respuesta. Ambas leen una lista vacía de `Reports` y devuelven un informe en `Update.Reports`. Al final de la ronda, el Reducer de `Reports` agrega los dos informes a la lista.

En la segunda ronda se utiliza el nodo `preview` anterior. Lee los informes de verificación del `State.Reports` combinado y los coloca debajo del formulario de pedidos.

LangGraph llama a estas etapas de ejecución como Super-step. Los nodos en el mismo Super-step pueden trabajar en paralelo; las actualizaciones de estado generadas en esta etapa se utilizan para las etapas siguientes. El motor de ejecución subyacente divide cada paso en tres fases: selección del trabajo a ejecutar, ejecución del trabajo y actualización de estado. [LangGraph Runtime](https://docs.langchain.com/oss/python/langgraph/pregel)

![Los informes de Ruanchu no están disponibles, y se entregó un informe por cada una de las dos verificaciones. Después de la finalización, el preview de la siguiente ronda se muestra en dos informes debajo del formulario.](../assets/08-super-step.svg#es)

_Figura 1: Dos verificaciones reciben los datos en la primera ronda y se fusionan con actualizaciones al final de cada ronda. La ronda `preview` recibe los resultados de la fusión._

Esta imagen representa el momento en que el estado es visible. Incluso si la verificación de campos se completa primero, el informe devuelto no será una nueva entrada para la verificación de estado de la respuesta en la misma ronda. Si la verificación de estado de la respuesta realmente requiere los resultados de la verificación de campos, entonces deben unir ambos procesos como pasos que se ejecutan en orden.

## Observar qué valores lee cada una de las dos funciones

Para imprimir esta diferencia, seguimos utilizando informes fijos, sin iniciar pruebas reales de la interfaz de pedidos. State y Update siguen las definiciones del [Artículo 05](05-state-and-update.md#state-replacement): el `Reports` del primero guarda los informes existentes, mientras que el `Reports` del segundo solo trae el informe adicional de esta ocasión. Cada función de verificación recibe State y devuelve Update, lo que puede representarse con el tipo de función siguiente:

```go
type Check func(State) Update
```

En el [`demoRound`](../code/graph-semantics/main.go) correspondiente, ambas verificaciones primero imprimen la cantidad de informes que han leído, y luego devuelven un nuevo informe cada una. `snapshot` es la entrada recibida en esta llamada:

```go
checkField := func(snapshot State) Update {
	fmt.Printf("字段检查：读到 %d 条报告\n", len(snapshot.Reports))
	return Update{Reports: []string{"订单字段检查：通过"}}
}
checkStatus := func(snapshot State) Update {
	fmt.Printf("响应状态检查：读到 %d 条报告\n", len(snapshot.Reports))
	return Update{Reports: []string{"响应状态检查：通过"}}
}
```

## Ejecutar dos comprobaciones de forma concurrente con goroutines

Si se llama directamente a `checkField(state)`, el llamante debe esperar a que devuelva la respuesta antes de ejecutar la siguiente línea. Go puede iniciar una **goroutine** con la instrucción `go`, permitiendo que la función se ejecute de manera independiente, mientras el llamador continúa con su proceso. De esta manera, después de verificar los campos de inicio de `runRound`, se puede continuar con la verificación del estado de respuesta. [Instrucciones go en las especificaciones de lenguaje Go](https://go.dev/ref/spec#Go_statements)

`runRound(state, checkField, checkStatus)` asigna dos funciones de verificación a la misma ronda. `checks ...Check` es una notación de parámetros variables en Go que permite introducir zero o más funciones de verificación. En la función, `checks` es un slice de `[]Check`, y el bucle inicia una goroutine para cada elemento de la verificación.

```go
func runRound(state State, checks ...Check) (State, []Update, error) {
	updates := make([]Update, len(checks))
	var wg sync.WaitGroup
	wg.Add(len(checks))
	for i, check := range checks {
		snapshot := state
		snapshot.Reports = append([]string(nil), state.Reports...)
		go func() {
			defer wg.Done()
			updates[i] = check(snapshot)
		}()
	}
	wg.Wait()
	next, err := applyRoundUpdates(state, updates)
	return next, updates, err
}
```

`runRound` copia el estado inicial de la ronda y la lista de reportes para cada inspección. Las inspecciones de campos escriben los `Update` devueltos en `updates[0]`, mientras que las inspecciones de estado de respuesta se escriben en `updates[1]`. Solo cuando ambas inspecciones terminan, `wg.Wait()` devuelve y `runRound` llama a `applyRoundUpdates` para combinar estos dos actualizaciones. [Función de combinación anterior](07-reducer-semantics.md#merge-round-updates)

`demoRound` comienza desde `State{}`, y pasa dos funciones de verificación a `runRound`:

```go
state := State{}
next, updates, err := runRound(state, checkField, checkStatus)
if err != nil {
	panic(err)
}
fmt.Printf("轮末：收集 %d 个 Update，合并后有 %d 条报告\n", len(updates), len(next.Reports))
```

En esta ejecución del experimento complementario, el estado de respuesta imprime primero el número de informes que se leyó. [Método de ejecución](../code/graph-semantics/README.md#运行)

```text
响应状态检查：读到 0 条报告
字段检查：读到 0 条报告
轮末：收集 2 个 Update，合并后有 2 条报告
```

`for range` comienza primero la verificación de campos con los índices de segmento y luego la verificación del estado de respuesta. Las dos goroutines se ejecutan por separado, y la verificación del estado de respuesta que se inicia después también puede imprimirse primero, como el resultado anterior. Independientemente de quién imprime primero, ambas verificaciones mostrarán un informe de cero líneas al inicio. Solo cuando ambas actualizaciones se combinan en `next.Reports`, el programa imprime la línea “fin del ciclo”.

## Pasar el nuevo estado a la ronda siguiente

En la primera ronda, después de devolver `next`, `demoRound` llama a `runRound` una vez más y pasa `next` a la función Go correspondiente a `preview`, `previewOrderForm`. Esta función convierte cada informe en un `<li>` y devuelve un HTML que incluye el formulario y la lista en `Update.Reports`. [Código fuente de la función de vista previa](../code/graph-semantics/main.go#L156)

```go
final, _, err := runRound(next, previewOrderForm)
if err != nil {
	panic(err)
}
fmt.Println(final.Reports[len(final.Reports)-1])
```

Al final de la segunda ronda, los dos primeros elementos de `final.Reports` son informes de verificación, y el último es un preview recién generado. El programa imprime este último:

```html
<form action="/orders" method="post"><button name="product_id" value="americano">美式 18 元</button></form>
<ul><li>订单字段检查：通过</li><li>响应状态检查：通过</li></ul>
```

En las dos llamadas a `runRound`, `demoRound` indica directamente los nodos de la ronda. Combine el estado obtenido en las dos rondas y las actualizaciones devueltas:

| Ronda de ejecución | Nodos de esta ronda | El nodo leyó `Reports` | La Update devuelta en esta ronda | El `Reports` combinado | Nodo siguiente |
| -------- | ---------------------- | -------------------- | ----------------- | ------------------ | ---------- |
| Primera ronda | Verificación de campos, verificación del estado de la respuesta | Ambos son listas vacías. | Añada un informe por cada uno. | Dos informes de inspección | `preview` |
| Segunda ronda | `preview` | Dos informes de inspección | Un vistazo al HTML | Dos informes y un resumen preliminar | Ninguno |

## Qué ocurre si se actualiza el estado en cuanto termina cada nodo

En comparación, hay una forma diferente de llamar. `state` es el mismo estado vacío, y las dos funciones de verificación siguen utilizando las definiciones anteriores:

```go
state = applyUpdate(state, checkField(state))
state = applyUpdate(state, checkStatus(state))
```

Después de la primera línea, `state.Reports` ya contiene un informe. En la segunda línea, se llama nuevamente a la verificación del estado de respuesta, y la cantidad que lee será 1. Ambos resultados podrían permanecer en la lista, pero la entrada del segundo trabajo ha cambiado.

Este método es adecuado para procesos en los que el paso dos requiere los resultados del paso uno. Utilizarlo para simular “dos nodos que leen la entrada en la misma ronda” no sigue las reglas establecidas. Los tests correspondientes registrarán la cantidad de datos leídos por cada nodo en ambas llamadas: después de recopilarlos en la misma ronda, se obtiene `0、0`; al aplicar los actualizaciones uno por uno, se obtiene `0、1`. Solo comparando el número total de informes finales, no se puede detectar esa diferencia.

Incluso si se aplica un lock al leer y escribir en el estado compartido, tan pronto como el primer nodo devuelve el resultado, el estado se modifica y los nodos posteriores pueden ver el nuevo informe. Aquí, dos goroutines leen el estado inicial por separado, y la actualización se aplica solo después de que ambas terminen, por lo que las entradas observadas por ambas comprobaciones son consistentes. La instantánea solo contiene `State`. Si las comprobaciones también necesitan leer código del disco, ambas comprobaciones deben usar la misma versión de archivo.

## Si falla la combinación, no se genera la vista previa

Amb revisión entregará un informe, y `applyRoundUpdates` podrá agregar ambos a `Reports`. Suponiendo que cada `Update` también tiene un `Result`, incluso si ambos dicen “aprobado”, habrá conflicto, ya que `Result` solo acepta una escritura por ronda.

En este momento, ambas verificaciones se han completado, pero `next` devuelto por `runRound` sigue en estado inicial, y ninguno de los dos nuevos informes se escriben. `demoRound`, después de recibir el error, ejecuta `panic(err)`, y toda la ejecución falla al final de la primera ronda; la `preview` de la segunda ronda no se inicia. `END` es el punto final especificado en el diagrama anterior, y la combinación de errores no activa un camino que conduzca a `END`.

En la versión de Python de LangGraph, el mismo conflicto hará que `graph.invoke(...)` lance `InvalidUpdateError` al llamante. Incluso si el llamante captura la excepción, esta ejecución se detiene al final del ciclo. Las dos funciones de verificación en este artículo devuelven cada una un `Reports`; al final del ciclo, ambos informes se añaden al estado para ser leídos en el `preview` del siguiente ciclo. [Conflicto de escritura en el mismo ciclo de LangGraph](https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CONCURRENT_GRAPH_UPDATE)

Los nodos que se ejecutan en estas dos rondas son especificados directamente por `demoRound`. Para que el entorno de ejecución seleccione los nodos siguientes a través de los bordes del diagrama, primero debe asegurarse de que todos los nodos hacia cada borde estén registrados. En el próximo artículo, esta verificación se realizará en la fase de compilación del diagrama. 《Definir y compilar un diagrama》

## Código de los ejemplos

- [Artículo 04–08: Definición de diagramas, actualizaciones locales, rutas, fusiones y rondas de ejecución](../code/graph-semantics/README.md)
- [Artículo 02–03: Escritura de archivos reales y trazado de pruebas de interfaz](../../01-agent-and-harness/code/control-flow/README.md)
