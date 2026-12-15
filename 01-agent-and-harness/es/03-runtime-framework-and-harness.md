---
id: "runtime-framework-and-harness"
number: "03"
unit: "1"
unit_title: "Cómo ejecuta una tarea un Agent Harness"
title: "Cómo se reparten las responsabilidades entre el entorno de ejecución, el framework y el Agent Harness"
author: "Liam Xu"
language: "es"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-25"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Cómo se reparten las responsabilidades entre el entorno de ejecución, el framework y el Agent Harness

Cómo construir un Agent Harness fiable en Go · Artículo 03 · [Índice de la unidad](README.md) · [Original en chino](../zh/03-runtime-framework-and-harness.md)

En este artículo, se reemplaza el modelo de simulación que repara los errores después de verlos por uno que devuelve el código correcto desde el primer intento, y se hace que el modelo solicite la escritura del archivo `staff.html`, lo cual no está permitido en esta tarea, para observar si la programación sigue funcionando y dónde se rechaza la solicitud de escritura.

Al cambiar el modelo, `runGraph` necesita saber cómo introducir las requisiciones y cómo obtener las peticiones de escritura. Cuando las peticiones del modelo se escriben en `staff.html`, se debe verificar si el punto de entrada para escribir el archivo está dentro de los límites permitidos por esta tarea. Las dos cambios se encuentran en las convenciones de llamada del modelo y en la entrada de las herramientas; el programador de programación sigue seleccionando el siguiente paso basándose en las herramientas y los resultados de pruebas. A través de este código, podemos distinguir las responsabilidades de la ejecución, el framework de desarrollo y Harness.

## La interfaz del modelo define las entradas y las salidas

Usa el tipo de función `Model` para representar un modelo:

```go
type Model func(ModelInput) WriteRequest
```

[`ModelInput`](../code/control-flow/main.go#L60) contiene las necesidades, el código actual y los resultados de pruebas, [`WriteRequest`](../code/control-flow/main.go#L20) contiene los caminos y contenido de los archivos objetivo. Una función que utilice esta forma de entrada y salida puede ser pasada como `Model` al programa de ejecución. Esta es la convención de llamada entre el programa actual y el modelo, también conocida como contrato del modelo.

El modelo `repair` utilizado en el artículo anterior hará que la interfaz se repare según los resultados de las pruebas. Para observar el efecto del modelo de sustitución, en este artículo se utiliza el modelo `correct` que devuelve el código correcto desde el primer intento. [`selectModel`](../code/control-flow/main.go#L172) asigna el nombre del modelo al modelo simulado correspondiente. Se mantiene la estructura de las funciones y `switch`, y se muestra de manera concentrada el `correct` y `outside` que participan en la comparación de este artículo; los demás modelos pueden consultarse en el código completo:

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

`selectModel` devuelve una función. La rama `correct` reemplaza los nombres de los campos en el código inicial y luego devuelve la solicitud escrita en `order.go`. La rama `outside` solicita intencionalmente que se escriba en `staff.html` para verificar si la herramienta rechaza rutas fuera de límites.

En el modelo `repair` de la entrada anterior, el código se modifica solo después de recibir “缺少 id” (falta id); el modelo `correct` devuelve `order.go` corregido en la primera ocasión, mientras que el modelo `outside` devuelve intencionadamente la solicitud escrita en `staff.html`. La función `run` selecciona el modelo según su nombre y luego pasa la función devuelta a `runGraph`. `runGraph` recibe esta función y, al ejecutar los pasos del modelo, llama uniformemente a `model(state.Input)`. No es necesario crear ramas de ejecución diferentes para `repair`, `correct` o `outside`. Al finalizar las pruebas, la función de rutas `afterTest` solo mira `state.Result.Passed` y el número de reparaciones, y decide si completar, volver a llamar al modelo o reportar que no se completó.

El contrato de modelo actual solo permite una solicitud de escritura de un archivo a la vez. En el futuro, cuando se utilicen los API del modelo real, será necesario manejar casos como fallos en las solicitudes API, salida en flujo y múltiples solicitudes de herramientas a la vez. Los mensajes que devuelven los API del modelo también deben convertirse en datos que el programa pueda entender; esta conversión será realizada por el adaptador de modelo que se describirá más adelante.

## Las interfaces de las herramientas definen cómo se accede al proyecto

Después de que el modelo envíe la solicitud, las operaciones de archivo y las comandos de prueba son realizadas por la herramienta. La capacidad del programa actual para escribir en archivos, leer archivos por ruta y ejecutar pruebas puede representarse mediante la interfaz `Tools`:

```go
type Tools interface {
	Write(WriteRequest) error
	Read(path string) (string, error)
	Test() (TestResult, error)
}
```

`Read` recibe la ruta, por lo que el llamante puede elegir claramente leer `order.go` o `menu.html`. El programa de ejecución utiliza estos tres métodos y no es necesario reensamblar el directorio del proyecto en cada llamada. `Tools` es una interfaz que define los tres métodos necesarios para el llamante; `LocalTools` es el tipo específico que almacena el directorio del proyecto abierto. Implementa `Write`, `Read` y `Test` con la misma firma, por lo que puede pasarse como `Tools` a `runGraph`:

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

Al llamar a `LocalTools.Write`, la solicitud se pasa a `writeFile`; al llamar a `LocalTools.Read("order.go")`, el método lee la interfaz de pedidos del proyecto actual; al llamar a `LocalTools.Test`, el método inicia las comandas de prueba en el directorio del proyecto. Estos son los métodos definidos en `LocalTools` en el lenguaje Go: el modelo solo propone el contenido de modificación, mientras que la lectura, escritura y pruebas se ejecutan por el código dentro de los métodos.

![runGraph utiliza la interfaz Tools para realizar escrituras, lecturas o pruebas de métodos. LocalTools transfiere las llamadas a las operaciones de archivos del proyecto y a las órdenes de prueba.](../assets/03-tool-dispatch.svg#es)

*Figura 1: Relación entre los métodos de herramienta y las operaciones reales. Las tres columnas representan diferentes llamadas, pero no indican que se ejecutan simultáneamente; en este caso, se lee el código actual cuando es necesario repararlo.*

La interfaz `Tools` especifica qué métodos y sus parámetros, pero no indica qué archivos pueden modificarse. Una vez que la solicitud de escritura llega a `LocalTools.Write`, este llama a `writeFile` para verificar las rutas y decidir si escribir en el archivo.

## El motor de ejecución hace avanzar el programa de un paso al siguiente

En la sección anterior se resolvió cómo llamar a los modelos y herramientas, pero ahora es necesario planificar el orden de llamadas. `runGraph` guarda la posición de ejecución en `next`, ejecuta la rama `switch` correspondiente y, según los resultados devueltos, selecciona los pasos siguientes.

Después del test, `afterTest` se explicó en el artículo anterior: lee `state.Result.Passed` y el número de correcciones, y devuelve si se completó, falló o se llamó nuevamente al modelo en el lugar de ejecución. La función no necesita leer las solicitudes de pedido ni verificar si el número de café es correcto. El `TestSubmitOrder` actual envía `product_id=americano`, verifica que la respuesta sea HTTP 200 y que el cuerpo sea `americano`; `afterTest` solo recibe estos resultados de acuse de recibo combinados de éxito o fallo.

Aquí se pueden distinguir dos lugares de llamada. [`order_test.go`](../code/control-flow/testdata/order_test.go.txt) realiza el pedido y verifica la respuesta HTTP para determinar si el comportamiento de la interfaz cumple con los requisitos; [`runTests`](../code/control-flow/main.go#L47) inicia `go test`, organiza el output del comando y los resultados de salida en `TestResult`, y luego los pasa al programa de programación. `Tools.Test` es la entrada para llamar a los comandos de prueba, y las afirmaciones de negocio específicas se escriben en los archivos de prueba ejecutados.

![runGraph llama a la herramienta de prueba, go test ejecuta las afirmaciones de negocio, y runTests recopila los resultados; luego, afterTest decide si todo se completó, se corrigió o falló. El comando no puede iniciarse y devuelve un error directamente.](../assets/03-test-result-routing.svg#es)

*Figura 2: La prueba de negocio determina si la interfaz cumple con los requisitos. `runTests` recopila los resultados de salida y el final de ejecución, y `afterTest` elige el siguiente paso basado en ellos. La orden no puede iniciarse sin devolver un error.*

Añadir pruebas para "las órdenes sin pago no pueden entrar en la cola de producción", y el archivo de prueba incluirá nuevas operaciones y assertion de ordenes. `afterTest` todavía puede utilizar los resultados de éxito o fallo, seleccionando completar, reparar o detener. El `runGraph` actual guarda el `State`, llama al modelo y a las herramientas, y luego avanza al siguiente paso según los resultados de `afterTest`, mostrando la **ejecución y programación** responsables en tiempo de ejecución. El programa que agrupa los pasos de ejecución, la selección de nodos siguientes y las reglas de transferencia de estado es lo que se denomina tiempo de ejecución, es decir, Runtime.

## El framework proporciona las convenciones de llamada y los adaptadores

`Model` hace que `repair`, `correct` y `outside` tengan la misma forma de entrada y salida, mientras que `Tools` define los métodos necesarios para `runGraph`. Al iniciar, se puede usar `correct` para pasar el primer test; también se puede usar `outside` para observar cómo `LocalTools.Write` rechaza la solicitud de escritura en `staff.html` a través de `writeFile`. `runGraph` no cambia el orden de llamadas según estos modelos, y estas convenciones de tipo evitan que cada modelo requiera un código de programación independiente.

Al integrar un modelo real, se puede agregar un adaptador de modelo. El constructor puede preparar la entrada del modelo basándose en las necesidades del dueño, el código del proyecto actual y los resultados de pruebas, y declarar una herramienta de escritura de archivo que especifique las operaciones y estructure los parámetros con los campos `path` y `content`. El adaptador es responsable de convertir esta información en solicitudes que puedan ser recibidas por la API del modelo objetivo, y luego convertir la respuesta en un `WriteRequest` que el constructor pueda entender.

Tomando como ejemplo las llamadas de funciones de la API de OpenAI Responses, el `output` de la respuesta puede contener elementos con `type` igual a `function_call`, que incluyen el nombre de la función, los parámetros en formato JSON y el identificador de llamada. El adaptador debe verificar el nombre de la función, analizar los parámetros y insertar `path` y `content` en `WriteRequest.Path` y `WriteRequest.Content`, respectivamente. [Documentación de llamadas de funciones de OpenAI](https://developers.openai.com/api/docs/guides/function-calling)

Si el nombre de la función no es compatible, los parámetros no se pueden analizar o falta una ruta, el adaptador debe devolver un error en lugar de pasar la solicitud a la herramienta de archivos para que continúe ejecutándose. Una respuesta puede contener múltiples llamadas a funciones, y cuando se utiliza una respuesta en flujo, los parámetros JSON de la misma llamada pueden llegar por partes. El adaptador debe recopilar estos fragmentos según cada llamada, y después de recibir todos los parámetros, analizar y verificar la solicitud completa de escritura; no se deben pasar los fragmentos recibidos en el medio directamente a la herramienta de archivos. Por lo tanto, las convenciones de llamada de modelos reales también incluyen errores de API, múltiples solicitudes de herramientas y solicitudes que se están montando y ya completadas en el output en flujo. [Descripción de las llamadas de funciones en flujo de OpenAI](https://developers.openai.com/api/docs/guides/function-calling#streaming)

Tipos de mensaje, declaraciones de herramientas, adaptadores de modelos y funciones que ensamblan modelos y herramientas para crear procesos ejecutables, todo esto puede convertirse en componentes de desarrollo reutilizables. Por ejemplo, la función que crea el proceso puede recibir `Model`, `Tools` y límites de reparación, luego ensamblarlos y devolver un programa ejecutable. [`run`](../code/control-flow/main.go#L196) es una función de inicio de tarea, que selecciona el modelo, prepara los proyectos y archivos de prueba, y entrega `LocalTools` y los límites de reparación a `runGraph` para ejecutar. Lo que prepara es el menú fijo y los archivos de prueba de este ejemplo, no la entrada del framework para reutilizarlo en diferentes tareas.

![Modo de modelo entrado en main y límite de correcciones, selección de modelo en run, creación de proyectos, preparación de menús y archivos de prueba, y finalmente entregar el modelo y LocalTools a runGraph](../assets/03-run-assembly.svg#es)

*Figura 3: ¿Cómo prepara `run` una tarea y llama a `runGraph`? En la figura solo se muestra el orden principal de preparación; los errores de cada paso se encuentran en el código completo.*

El sistema organiza las entradas y salidas del modelo, la forma en que se utilizan las herramientas, así como cómo el modelo y las herramientas se integran en el proceso de ejecución. Los desarrolladores pueden utilizar estas convenciones y componentes para integrar modelos y herramientas específicas, sin necesidad de reorganizar la secuencia de llamadas para cada combinación. Las herramientas de desarrollo que se forman a partir de estas convenciones de llamadas y los componentes reutilizables son lo que se denomina Framework en este contexto.

## El Harness aplica las restricciones de la tarea durante la ejecución

Después de establecer la forma común de llamada para los modelos y herramientas, es necesario definir qué puede hacer una tarea. En este ejemplo, se permite actualizar `menu.html` y `order.go` del proyecto, por lo que la función de escritura compara la ruta de solicitud con estos dos valores permitidos antes de llamar a `project.WriteFile`:

```go
func writeFile(project *os.Root, request WriteRequest) error {
	if request.Path != "menu.html" && request.Path != "order.go" {
		return fmt.Errorf("不允许修改文件：%s", request.Path)
	}
	return project.WriteFile(request.Path, []byte(request.Content), 0o644)
}
```

Aquí se compara la ruta relativa completa. La solicitud del modelo de simulación debe escribirse en `staff.html`, pero en esta tarea solo se permite modificar `menu.html` y `order.go`, por lo que `writeFile` devuelve "No se permite modificar el archivo" antes de escribir. Incluso si un archivo está dentro del directorio del proyecto, esto no permite evadir el alcance permitido de esta tarea.

Para los caminos que ya están permitidos, `os.Root` también evita que las operaciones de archivo sobrepasan el directorio del proyecto. Cuando se llama a métodos de `Root`, son ejecutados por la biblioteca estándar de Go. La comparación de caminos en `writeFile` es una regla adicional que el constructor añade para esta tarea. El primero limita qué directorios se pueden acceder, mientras que el segundo limita qué archivos se pueden modificar en ese directorio. En este ejemplo, `LocalTools.Read` puede leer archivos dentro del proyecto especificados por el llamante, y `LocalTools.Write` solo acepta los dos caminos de escritura mencionados anteriormente. El constructor puede indicar en la entrada del modelo: "Esta vez solo se modifica `order.go`", pero todavía es necesario que cada solicitud de escritura real pase por `LocalTools.Write`, que llama a `writeFile` para verificar el camino. [Operaciones de archivo en el alcance de directorios de Go](https://pkg.go.dev/os#Root)

El número de reparaciones es otra limitación del trabajo. El programa de inicio obtiene el límite máximo desde `-max-repairs` y lo pasa a `runGraph`; después de cada fallo de prueba, `afterTest` compara el número utilizado con el límite máximo para decidir si se puede llamar al modelo nuevamente. El rango de rutas se ejecuta en la entrada de escritura, y el límite de reparaciones se determina al elegir el siguiente paso.

Al iniciar, `run` selecciona el modelo de simulación según `-model`, crea un proyecto temporal y escribe los archivos de prueba, luego pasa `LocalTools` y el límite de reparación a `runGraph`. `runGraph` devuelve estado, trayectoria de ejecución y errores, y `main` imprime estos resultados. Un sistema que conecta modelos, herramientas, estado de tareas y entorno de ejecución para que todos los componentes se ejecuten juntos según las requisitos de la tarea, esta serie lo llama Agent Harness. [LangChain Agent Harness explicación](https://docs.langchain.com/oss/python/langchain/overview)

En este programa, `Model` y `Tools` determinan cómo llamar a los componentes; `runGraph` organiza el orden de ejecución; `writeFile` rechaza los caminos no permitidos; `afterTest` evita las correcciones que superan los límites establecidos. El constructor organiza estas partes para formar un pequeño Harness. Después de que el dueño del negocio realice la inspección, es necesario guardar la versión a ser revisada y recibir la decisión del dueño; solo cuando se decida aceptar esa versión, se pasa al proceso de publicación posterior.

## Cómo se relacionan LangGraph y LangChain

Runtime, Framework y Harness son nombres de responsabilidades utilizados al observar programas; no se puede determinar solo con estos nombres qué paquete depende de qué otro. Por ejemplo, en la implementación oficial, LangGraph proporciona la capacidad de ejecutar grafos; el Agent de LangChain se basa en LangGraph y utiliza sus capacidades de ejecución persistente y intervención manual. Los lectores pueden usar directamente LangGraph o utilizar estas capacidades a través del Agent de LangChain. [Visión general de LangGraph](https://docs.langchain.com/oss/python/langgraph/overview)

Estos nombres tampoco constituyen categorías mutuamente excluyentes. Por ejemplo, LangChain proporciona componentes y métodos de llamada en la capa de framework, y su `create_agent` es también llamado oficialmente como el mínimo Harness configurable, ya que ha integrado modelos, herramientas, promptes y middleware para formar un Agent ejecutable. Al discutir programas en lenguaje Go, también señalamos qué segmento de código impulsa las etapas, adapta los modelos o implementa las restricciones de tareas, para que las responsabilidades estén alineadas con el comportamiento real. [LangChain Overview](https://docs.langchain.com/oss/python/langchain/overview)

## Seguir una llamada para distinguir tres responsabilidades

Ahora se puede asociar cada modificación de un archivo con el código específico:

| Posición de ejecución | Código actual | Tareas a cargo |
|---|---|---|
| Preparación de tareas | `run` | Elegir el modelo, abrir el proyecto, introducir el límite máximo de reparación |
| Método de llamada de los componentes de acuerdo | `Model`、`Tools` | Definir entradas y salidas del modelo, así como métodos para llamar a comandos de lectura y escritura de archivos y pruebas; las afirmaciones de negocio se encuentran en `order_test.go` |
| Pasos para avanzar | `runGraph`、`afterTest` | Llamar a la etapa actual, y decidir la siguiente etapa basándose en los resultados. |
| Controlar la escritura real | `writeFile` | Verificar el rango de permisos, y luego actualizar el archivo del proyecto. |
| Obtener los resultados de las pruebas | [`runTests`](../code/control-flow/main.go#L47) | Compilación de interfaces, ejecución de pruebas, recopilación de salidas |

Esta división del trabajo nos indica dónde se realizarán los cambios: reemplazar `repair` por `correct`, no hay necesidad de modificar `runGraph`. Cuando se utiliza un modelo real, el actual `Model` solo devuelve `WriteRequest`, lo que impide reportar errores en las llamadas a la API del modelo. Por lo tanto, es necesario expandir las convenciones de llamada; el adaptador se encarga de convertir las solicitudes y respuestas de la API en datos compatibles con estas convenciones. Los archivos que permiten escritura deben modificar las reglas de ruta de `writeFile`. El número de reparaciones se pasa mediante los parámetros de inicio, y si se puede continuar reparando depende de `afterTest`. La selección del modelo, el orden de ejecución y los permisos de las herramientas pueden ajustarse por separado.

A través de las modificaciones en la interfaz de este pedido, se puede ver cómo el modelo presenta solicitudes de escritura, cómo las herramientas modifican los archivos y ejecutan pruebas, y cómo `runGraph` avanza según los resultados. A continuación, comenzaremos con State, Node y Edge, y organizaremos el proceso actual que depende de variables locales en reglas de ejecución de grafos explícitas.

## Código de los ejemplos

- [Artículo 01: Escritura de archivos, pruebas y reparaciones](../code/first-builder/README.md)
- [Artículo 02–03: Flujo de control y responsabilidades de ejecución](../code/control-flow/README.md)
