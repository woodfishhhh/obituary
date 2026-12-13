# Políticas de carpetas

Una política de carpetas asigna su propia vida útil a cada elemento que llega a la carpeta. Un caso habitual es Descargas:

```powershell
obit watch C:\Users\you\Downloads 2w        # files that land in Downloads are buried two weeks later
obit watch C:\Users\you\Archive 30d --scope recursive --clean-empty-dirs --max-depth 8 --max-items 500 # opt-in recursive mode (adds --clean-empty-dirs for safe leaf empty-folder cleanup)
obit watch --list                           # folder policies, their exemptions and quiet periods
obit watch --remove C:\Users\you\Downloads  # remove a policy and the lifespans it registered
```

En macOS y Linux, tras aprobar la política, cada elemento de primer nivel tiene su propio plazo, que por defecto empieza al detectarlo por primera vez. La carpeta vigilada sigue protegida; las subcarpetas caducadas solo generan propuestas y se omiten los archivos temporales de descarga.

Por defecto, un archivo normal debe permanecer sin cambios diez minutos más después de caducar. Si cambia su tamaño o su fecha de modificación o si está abierto, el plazo vuelve a empezar. Windows bloquea la escritura durante el traslado. En macOS y Linux un proceso puede abrir el archivo entre la comprobación y el cambio de nombre.

El modo automático debe poder inspeccionar todos los procesos del propietario del archivo. Solo puede ignorar procesos inaccesibles de otros usuarios, incluido root, si el archivo es tuyo y ni el grupo ni los demás tienen permiso de escritura. Elige `propose` para revisar cada archivo. La aprobación admite información incompleta, pero si se detecta un archivo abierto, se conserva y se muestra el motivo.

Para aprobar cada archivo, establece `file_expiry = "propose"` en `[watch]`. Revisa las propuestas con `obit proposals` y aprueba con `obit approve <ID>`. Las subcarpetas caducadas siguen generando propuestas y se quedan en su sitio incluso tras la aprobación en macOS y Linux.

```sh
obit watch "$HOME/Downloads" 2w
```

## Cómo se aplica

- **La política necesita tu aprobación.** `obit watch` crea una propuesta. La política entra en vigor cuando ejecutas `obit approve` o la apruebas en la página «Para ti» de la ventana.
- **El archivo debe llevar diez minutos sin cambios.** Solo se entierra si ha caducado y nadie lo ha modificado en los últimos diez minutos.
- **Las subcarpetas requieren una propuesta aparte.** Cuando caduca una subcarpeta, solo se crea la propuesta. No se entierra hasta que la apruebas.
- **Cambiar la duración solo afecta a archivos nuevos por defecto (recalcular existentes es opcional).** Al modificar la duración o la base de antigüedad de una política de carpeta, los elementos existentes conservan su fecha original. Para recalcular también los elementos activos existentes, marca la casilla en Ajustes (si se acortan plazos, se muestra un resumen y se pide confirmación antes de guardar) o añade `--apply-existing` en la CLI (se aplica al aprobar el cambio). Los elementos ampliados manualmente nunca se sobrescriben, los archivos acortados mantienen al menos 10 minutos de margen y las subcarpetas siguen requiriendo aprobación.
- **Proteger subcarpetas específicas (`--ignore-dir`).** Indica rutas relativas, rutas absolutas dentro de la carpeta vigilada o patrones estilo `.gitignore` (como `deps`, `/top-only`, `android/ndk/deps`, `cache/*/deps`, `**/vendor`; pasa `""` para vaciar), o elige subcarpetas en la app bajo «Protection & filters». Los directorios coincidentes y todo su contenido quedan excluidos del escaneo y nunca se entierran por la política, mientras sus carpetas padre se recorren de forma transparente para que los archivos y subcarpetas hermanos caduquen normalmente. Añadir carpetas protegidas entra en vigor al instante; quitar una pide confirmación. No bloquea un `obit bury` o `obit mark` explícito.
- **Escritorio/Capturas, carpetas de recepción de apps, filtros y escaneo asíncrono.** Además de Descargas, Escritorio (que exime automáticamente accesos directos `.lnk`, `.url`, `.desktop`, `.appref-ms` y metadatos `desktop.ini`, `.DS_Store`, `Thumbs.db`) y Capturas, la app detecta en solo lectura carpetas de recepción frecuentes (carpetas mensuales de WeChat `FileStorage/File` y `xwechat_files/*/msg/file`, QQ `FileRecv`, grabaciones `Captures`, Telegram Desktop, Feishu/Lark, excluyendo bases de chat y configuraciones). Usa `--ignore-ext`, `--only-ext`, `--min-size` y `--max-size` para filtrar tipos y tamaños; añadir una política sobre una carpeta grande se guarda al instante y se escanea en segundo plano sin bloquear la ventana (cancelándose de inmediato al quitarla).
- Al quitar una política se cancelan las vidas útiles que esa política registró.

## Criterio de antigüedad y alcance de escaneo

- **Seguimiento por elementos directos (unidades de nivel superior)**: Por defecto, una política de carpetas registra y cuenta el plazo de cada archivo o subcarpeta directa dentro de la carpeta vigilada como una unidad independiente (`--scope top-level`). Solo las carpetas padre situadas encima de una subcarpeta protegida (`--ignore-dir`) se recorren de forma transparente para que los archivos y subcarpetas hermanos sigan caducando con normalidad.
- **Modo recursivo opcional y limpieza segura de carpetas vacías (`--scope recursive` / `--clean-empty-dirs`)**: Cuando necesites que cada archivo anidado caduque por separado, pasa `--scope recursive` (o elige Subcarpetas recursivas en Settings → Cleanup & policies), con `--max-depth` (1–8, predeterminado 8) y `--max-items` (1–1000, predeterminado 500). Al alcanzar el límite, una ventana deslizante prioriza los archivos con modificación más antigua y admite nuevos al enterrar los anteriores; el escaneo omite repositorios `.git` y worktrees anidados (si la propia raíz de la política está dentro de un repositorio Git, solo omite `.git` y archivos rastreados por Git), enlaces simbólicos/junctions/puntos de reanálisis, otras políticas y cementerios. Por defecto solo gestiona archivos; al añadir `--clean-empty-dirs` (o marcar la limpieza de carpetas vacías en Ajustes), rastrea **subcarpetas hoja vacías** (sin subcarpetas, sin `desktop.ini` de icono personalizado y sin archivos reales; solo admite `.DS_Store` / `Thumbs.db` de un único enlace duro y ≤ 1 MiB) desde `EmptySince` (primer momento continuo en que se observa vacía), agrupando las carpetas vacías caducadas en una sola tarjeta de aprobación por política, retirándolas automáticamente si entran nuevos archivos antes de aprobar y avanzando de abajo arriba un nivel por ciclo. Cambiar de alcance, activar limpieza de carpetas vacías o subir límites requiere confirmación; usar funciones recursivas respalda el registro y lo actualiza a v20 (los usuarios no recursivos permanecen en v18/v19).
- **Diferencia entre `first-seen` y `modified`**: El modo predeterminado `first-seen` (desde la primera detección) inicia la cuenta atrás cuando FileTomb descubre el elemento, y **las ediciones posteriores en un archivo o dentro de una subcarpeta no prorrogan la fecha límite** (los archivos normales siguen esperando el periodo de 10 minutos sin cambios tras caducar, y las subcarpetas caducadas esperan tu aprobación). Si quieres que las carpetas activas que editas a menudo se prorroguen automáticamente, elige `modified` (desde su última modificación, o `--age modified` en la CLI).
- **Resurrección segura multiplataforma**: Los entierros de políticas recursivas reconstruyen de forma segura carpetas padre eliminadas en Windows, macOS y Linux. Los registros no recursivos conservan intacta la estricta verificación original de inodos en toda la cadena, mientras que los registros recursivos con un ancla de raíz de política verificada (`WatchRootID`) reconstruyen padres ausentes mediante `openat`/`mkdirat` y comprobación del mismo volumen solo cuando la raíz sigue intacta, ningún ancestro ausente fue enlace simbólico, la profundidad es ≤ 8 y Guard lo permite, revalidando justo antes de renombrar. La resurrección por lotes restaura carpetas antes que archivos, y restaurar una carpeta vigilada puramente vacía sobre un directorio ordinario existente lo reutiliza y limpia la tumba vacía (las carpetas con archivos reales o `desktop.ini` mantienen la protección `(resurrected)`).

## ¿Por qué no hay un modo por última hora de acceso (`atime`)? {#why-not-atime}

La seguridad es lo primero, por lo que FileTomb descarta expresamente calcular la antigüedad según la hora de último acceso del sistema de archivos (`atime`):

- **Windows desactiva de forma predeterminada la actualización de acceso**: En volúmenes NTFS grandes, Windows 10 y 11 desactivan por defecto `LastAccessTime`, de modo que dependencias o archivos que usas a diario conservan la fecha de descarga de hace meses y podrían marcarse por error para limpieza.
- **Otras plataformas y análisis en segundo plano distorsionan `atime`**: Opciones habituales de montaje en Linux como `relatime` / `noatime` y las actualizaciones diferidas de APFS en macOS no actualizan la marca tras cada lectura, mientras que los antivirus, indexadores de búsqueda y vistas previas pueden tocar `atime` sin que abras el archivo.
- **Alternativa más segura**: Para cachés o directorios de dependencias (como Gradle, Maven o npm), combina `modified` con subcarpetas protegidas (`--ignore-dir`) para eximir los directorios de dependencias clave, y deja la recolección granular de caché interna en manos de la propia herramienta de compilación.

## Fechas en el Explorador de archivos {#dates-in-explorer}

En Descargas, en el Escritorio y en las carpetas con política, el Explorador muestra los elementos en seguimiento como «name (11-13 burial)». El nombre real del archivo no cambia. La etiqueta sigue el idioma de FileTomb: si la interfaz está en chino simplificado, se muestra «name（11-13 下葬）»; en los demás casos, se usa la forma inglesa.

- Las fechas proceden del archivo oculto `desktop.ini` de la carpeta.
- En la sección `[explorer]` de `config.toml`, usa `enabled = false` para ocultar las fechas o `everywhere = true` para mostrarlas en todas partes.
- Al quitar una política de carpeta, podar subcarpetas ignoradas (`--ignore-dir`) o rechazar una propuesta asociada, se limpian de inmediato los avisos `desktop.ini` del Explorador, atributos de solo lectura y etiquetas en Finder/Dolphin sin esperar al siguiente ciclo en segundo plano.
- **Etiquetas desactivadas en políticas recursivas**: Para evitar tormentas de escritura de `desktop.ini` / xattr en árboles profundos y evitar que un `desktop.ini` propio bloquee la detección de carpetas vacías, `--scope recursive` desactiva las etiquetas en Explorador, Finder y Dolphin (limpiando etiquetas antiguas al pasar a modo recursivo); consulta las fechas en Calendario, `obit list` y `obit watch --list`.
- El Explorador guarda en caché las vistas de carpeta. Al ampliar la vida útil, la misma ventana puede seguir mostrando la fecha anterior hasta un minuto.

Finder y Dolphin muestran la fecha de entierro en una etiqueta sin cambiar el nombre del archivo. Al ampliar el plazo, cambia la fecha. Al dejar de seguir el archivo o desinstalar, solo se eliminan las etiquetas de FileTomb. En Nautilus consulta `obit list`.
