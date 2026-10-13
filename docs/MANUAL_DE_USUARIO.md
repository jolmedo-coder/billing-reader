# TransferMatcher — Manual de usuario

Esta guía explica cómo usar TransferMatcher para extraer transferencias
bancarias de PDF de capturas SMS y compararlas con un estado de cuenta.

Las instrucciones de compilación y los detalles técnicos están en
[README.md](../README.md) (en inglés).

## Qué hace la aplicación

TransferMatcher lee dos tipos de PDF:

1. **PDF de transferencias** — fotos o capturas de mensajes SMS de Banco
   Metropolitano. La aplicación aplica OCR a cada página y extrae los
   datos de cada transferencia (fecha, monto, número de transacción,
   cuenta, etc.).
2. **Estado de cuenta** — el estado emitido por el banco. La aplicación
   lee la capa de texto (sin OCR) y extrae el código de referencia, la
   fecha VENCTO cuando existe, y el monto.

Después compara **uno o más PDF de transferencias** contra **un solo
archivo de Estado de cuenta**, usando el código de transacción
(`Nro. Transaccion` frente a `Referencia`).

## Cómo iniciar la aplicación

Compilar y ejecutar:

```bash
go build -o TransferMatcher ./cmd/billing-reader
./billing-reader
```

Hacen falta Tesseract (con datos en español) y poppler-utils (`pdftoppm`
y `pdftotext`). Consulte el README si el análisis falla por una
herramienta que falta.

## Seleccionar archivos de transferencias

Puede trabajar con varios PDF de transferencias a la vez. Puede añadirlos
uno por uno o todos los PDF de una carpeta de una vez:

**Selección de un solo archivo:**
1. Pulse **Add Transfers PDF...** y elija un archivo `.pdf`. Puede ver
   los archivos de la carpeta y escoger el que quiera.
2. Si aún no hay ninguno seleccionado, se añade enseguida.
3. Para añadir otro, pulse **Add Transfers PDF...** otra vez. Si ya hay
   archivos seleccionados, elija:
   - **Append** — conservar la lista actual y añadir este archivo.
   - **Replace all** — descartar la lista actual y dejar solo este archivo.
   - **Cancel** — no cambiar la lista.

**Selección de carpeta:**
1. Pulse **Add Folder...** y elija una carpeta. Todos los archivos `.pdf`
   de esa carpeta (sin incluir subcarpetas) se añaden.
2. Si ya hay archivos seleccionados, aparece el mismo diálogo
   **Append**/**Replace all**.

La barra de estado muestra cuántos archivos de transferencias hay, no
sus nombres. El mismo archivo no se puede añadir dos veces.

### Descartar archivos de transferencias

Pulse **Manage Transfers...**:

- Marque uno o más archivos y pulse **Remove selected**.
- Pulse **Remove all** para quitar todos los PDF de transferencias.
- Pulse **Close** para no cambiar la lista.

Después de **Append**, pulse **Scan** para aplicar OCR solo a los
archivos nuevos. Después de **Remove selected**, la tabla se actualiza
enseguida (no hace falta Scan).

## Seleccionar el Estado de cuenta

Solo puede cargarse **un** estado de cuenta a la vez. La comparación
siempre es transferencias contra ese único archivo.

1. Pulse **Add/Replace Estado de Cuenta...** y elija un archivo `.pdf`.
2. Si no hay ninguno cargado, pasa a ser el estado actual.
3. Si ya hay uno, confirme **Replace** para sustituirlo. No se puede
   añadir un segundo estado.

Pulse **Discard Estado de Cuenta** para quitar el estado sin tocar la
lista de transferencias.

En cuanto seleccione un estado, aparece un resumen en la misma fila que
los botones de acción: **Fecha de emisión**, **Cuenta**, **Rango de
fecha solicitado**, **Saldo anterior** (primera página), más **Saldo
contable** y **Saldo disponible** (última página). Si sustituye el
archivo, el resumen se actualiza; si lo descarta, se borra.

## Analizar (Scan)

**Scan** permanece deshabilitado hasta que haya al menos un PDF de
transferencias **y** un "Estado de cuenta".

Pulse **Scan**. La aplicación:

1. **Usa procesamiento paralelo** con múltiples trabajadores para acelerar
   el OCR. El número de trabajadores se determina automáticamente según
   los núcleos de CPU y la memoria disponible del sistema.
2. Renderiza y aplica OCR a cada PDF de transferencias que aún no está
   en memoria. Los archivos ya analizados se reutilizan; solo se
   procesan los recién añadidos.
3. Extrae las filas del "Estado de cuenta".
4. Empareja transferencias y filas del estado por código de transacción.

**Durante el análisis:**
- El progreso muestra "Processing PDFs: X of Y complete, Z in progress"
- Un temporizador debajo del resumen del "Estado de cuenta" muestra el tiempo transcurrido
- Pulse **Cancel** para detener el procesamiento anticipadamente (se conservan los resultados parciales)

**Después del análisis:**
- El temporizador muestra "✓ Completed in Xm Ys"
- Aparece un diálogo resumen con:
  - Duración total
  - Número de archivos procesados
  - Total de transferencias encontradas
  - Estadísticas de coincidencias (coincidencias vs. solo-transferencias)
  - Botón **View Logs** para inspeccionar los registros detallados

Si pulsa **Scan** otra vez y la lista de transferencias y el "Estado de
cuenta" no han cambiado, un mensaje indica que no hay nada que hacer:
ese análisis y esa comparación ya se hicieron.

Si quita un PDF de transferencias, sus filas salen de la tabla enseguida
y no se vuelve a aplicar OCR a los archivos que quedan.

El progreso aparece en la barra de estado cuando hay PDF nuevos que
OCR. Un PDF de fotos grande puede tardar un minuto o más.

## Leer la tabla de resultados

La tabla muestra **solo las transferencias de los PDF de
transferencias**. Las columnas son Date, Phone, Account, Amount,
Transaction ID, Source PDF, **PageTr** (página en el PDF de
transferencias) y **PageEC** (página en el Estado de cuenta si hubo
coincidencia; vacía si no).

La columna Source PDF muestra el nombre del archivo. Pase el ratón por
encima para ver la ruta completa; al salir, el globo desaparece.

- Las filas en **verde y negrita** aparecen también en el Estado de
  cuenta (mismo código de transacción).
- Las filas normales **no** aparecen en el estado.

Las filas que existen solo en el Estado de cuenta (y no en ningún PDF
de transferencias) **no se muestran**.

Los números de transacción duplicados por capturas superpuestas se
eliminan automáticamente; se conserva la primera aparición.

## Exportar

Tras un análisis, elija una categoría y pulse **Export CSV...** o
**Export XLSX...**:

| Categoría | Qué obtiene |
| --- | --- |
| **Matched (in both files)** | Transferencias que también aparecen en el Estado de cuenta |
| **Transfers only (not in Estado de Cuenta)** | Transferencias que no aparecen en el estado |

No hay exportación de filas que existen solo en el estado.

Elija la ruta en el diálogo de guardar. Los nombres por defecto son
`matched.csv` / `matched.xlsx` y `transfers_only.csv` /
`transfers_only.xlsx`.

## Reportes

TransferMatcher incluye reportes integrados para analizar los datos del
**Estado de Cuenta**. Los reportes están disponibles en el menú **Reports**
y funcionan solo cuando se ha cargado un archivo de Estado de Cuenta.

### Reportes Disponibles

**Debits (Movimiento < 0)**
- Muestra todas las entradas del Estado de Cuenta con montos negativos (débitos/pagos salientes)
- Muestra la Referencia, fecha VENCTO, Monto, PDF fuente y Página
- Útil para revisar todas las transacciones salientes

**Large Transactions (>= $15,000)**
- Muestra todas las entradas del Estado de Cuenta con montos de $15,000 o más
- Ayuda a identificar transacciones significativas rápidamente
- Mismo formato de columnas que el reporte de Débitos

### Uso de Reportes

1. Cargue un archivo de Estado de Cuenta usando **Estado de Cuenta → Add/Replace...**
2. Seleccione **Reports** en la barra de menú
3. Haga clic en **Debits (Movimiento < 0)** o **Large Transactions (>= $15,000)**
4. Un diálogo muestra los resultados filtrados en una tabla con un resumen de cantidad

**Importante:** Los reportes muestran datos del Estado de Cuenta actualmente cargado.
Si carga un archivo diferente de Estado de Cuenta, los reportes reflejarán automáticamente
los nuevos datos la próxima vez que los ejecute.

Si no hay ningún Estado de Cuenta cargado, la aplicación le pedirá que cargue uno primero.

## Flujo de trabajo habitual

1. Añada uno o más PDF de transferencias (añadir o sustituir según
   convenga).
2. Añada un archivo de Estado de cuenta.
3. Pulse **Scan**.
4. Revise las filas verdes (coinciden) frente a las normales (solo en
   transferencias).
5. Exporte el conjunto que necesite.
6. Para comparar otro día: sustituya el estado **o** sustituya/descarte
   PDF de transferencias, y pulse **Scan** otra vez.

## Registros y solución de problemas

La aplicación escribe registros detallados en `./logs/billing-reader-YYYY-MM-DD-HH-MM-SS.log`
en el mismo directorio que el ejecutable. Los registros incluyen:

- Detección de recursos del sistema (núcleos CPU, RAM)
- Eventos de selección de archivos
- Progreso del análisis para cada PDF
- Cualquier error o fallo
- Estadísticas de finalización

**Para ver los registros:**
- Pulse **View Logs** en el diálogo resumen post-análisis
- O seleccione **Help → View Logs** en la barra de menú

Los registros son especialmente útiles cuando:
- Un análisis falla o produce resultados inesperados
- Quiere ver qué archivos específicos tuvieron errores
- Necesita reportar un problema con información detallada

## Limitaciones

- El OCR puede leer mal caracteres en fotos de mala calidad (reflejos,
  grietas, desenfoque), sobre todo en los números de transacción. Un
  código mal leído no coincidirá con el estado aunque sea la misma
  transferencia.
- La coincidencia usa solo el código de transacción, no el monto. Los
  montos del estado pueden ir netos de comisión bancaria.
- Añadir PDF de transferencias no agrega sus filas hasta que pulse
  **Scan**. Quitar archivos actualiza la tabla enseguida.
