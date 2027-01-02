# Ventana, bandeja del sistema y menú contextual

Puedes resucitar archivos, aprobar propuestas y cambiar ajustes sin usar la línea de comandos.

## Qué tiene cada una de las tres plataformas

La ventana, la bandeja y las notificaciones de escritorio existen en Windows, macOS y Ubuntu 24.04. La edición de escritorio para Ubuntu 24.04 es, por ahora, una versión preliminar; otras distribuciones de Linux no tienen edición de escritorio y usan la línea de comandos.

| | Windows | macOS | Ubuntu 24.04 |
| --- | --- | --- | --- |
| Ventana | `obit-gui.exe`, solo x64 | `FileTomb.app` (migra sin problemas desde `Obituary.app`), universal para Intel y Apple Silicon | un paquete `.deb`, solo amd64 |
| Bandeja | área de notificación | barra de menús | bandeja; requiere un escritorio que ofrezca StatusNotifierItem |
| Bandeja al iniciar sesión | activada de forma predeterminada tras `obit init` | interruptor en Settings | interruptor en Settings |
| Comprobación de caducidad | proceso residente de la bandeja | LaunchAgent | systemd |
| Notificaciones de escritorio | sí | sí | sí |
| Menú contextual | en el Explorador | Finder: Acciones rápidas | Nautilus: Scripts · Dolphin |
| Etiquetas de fecha | sí | Finder | Dolphin |
| Modo Papelera de reciclaje | sí | sí (Papelera de macOS) | sí |
| Se instala con | el instalador `.exe`, script de instalación, Scoop, WinGet o archivo comprimido | el DMG universal (`FileTomb-<versión>-darwin-universal.dmg`) | el `.deb` |
| Primera apertura | un instalador `.exe` o archivo descargado del navegador puede mostrar un aviso de SmartScreen | requiere aprobación manual, ver [más abajo](#primer-inicio-de-una-app-sin-firma) | se abre directamente |
| Requisitos | el runtime de WebView2 | la 1.6.0 necesita macOS 26 (corregido en la 1.6.1) | GTK 3 y WebKitGTK 4.1, que instala apt |

Windows usa una tarea al iniciar sesión, macOS un LaunchAgent de usuario y Linux un servicio systemd de usuario en la sesión gráfica. Tras un cierre inesperado, espera 60 segundos antes de reiniciar; al tercer fallo en 15 minutos deja de intentarlo.

Con la supervisión de escritorio activada, el proceso de la bandeja atiende los vencimientos y una tarea independiente comprueba los pendientes cada hora. Sin supervisión de la bandeja para ese directorio de datos, la tarea se ejecuta cada cinco minutos.

En Windows solo se migran las tareas antiguas que coinciden con la definición creada para esa instalación. Se guarda el original para poder volver atrás; las tareas modificadas o deshabilitadas no se tocan.

## Ventana pequeña e icono de la barra de menús en macOS

Descarga el DMG universal (`FileTomb-<versión>-darwin-universal.dmg`) y `checksums.txt` desde la página de la versión, comprueba el SHA-256, abre el DMG y arrastra `FileTomb.app` sobre el acceso directo `Applications` incluido (o a `~/Applications`; las actualizaciones migran automáticamente desde `Obituary.app` y antiguas etiquetas LaunchAgent), expulsa el DMG y abre la app desde Aplicaciones. Si se ejecuta directamente desde `/Volumes/` o una ruta aislada de solo lectura (App Translocation), el aviso de salud te indica moverla a `/Applications` o `~/Applications` antes de activar el inicio automático o las actualizaciones.

La app contiene la ventana, el icono de la barra de menús y los programas `obit` y `obitd` que la acompañan. La barra de menús muestra una insignia ligera (`· N`) cuando hay elementos pendientes y hacer clic en una notificación de macOS abre directamente la página correspondiente en `FileTomb.app` (próximos, decisiones o cementerio). Activar el inicio al iniciar sesión en Settings instala el LaunchAgent de usuario de FileTomb; si el elemento en segundo plano está desactivado en Ajustes del Sistema → General → Ítems de inicio de sesión y extensiones, FileTomb registra el motivo en `obitd.log`, arranca directamente el icono de barra de menús para la sesión actual y distingue entre ítem de inicio desactivado y proceso detenido en el diagnóstico de salud.

La actualización atómica en la app (verifica el SHA-256 del DMG y revierte automáticamente ante fallos) exige permiso de escritura en la carpeta padre: las cuentas de administrador pueden actualizar directamente en `/Applications/FileTomb.app`, mientras que las cuentas estándar deben colocarla en `~/Applications/FileTomb.app`. Si hay Acciones rápidas de Finder instaladas, la actualización refresca automáticamente las rutas de `.workflow` en tu idioma actual.

- **Acciones rápidas de Finder y permisos TCC**: el menú contextual registra Acciones rápidas nativas de Finder (`com.apple.Automator.quickAction`), refresca automáticamente la caché de servicios y muestra una notificación de resultado. Si macOS TCC restringe Escritorio, Descargas, Documentos o volúmenes externos, Space Radar y `obit doctor` señalan las carpetas bloqueadas con un acceso directo a Privacidad y seguridad.
- **CLI en terminal (`obit`)**: el binario `obit` incluido no se añade al `PATH` y FileTomb nunca modifica `.zshrc`; en Settings → About puedes copiar con un clic un comando `ln -sf` para enlazarlo en `~/.local/bin/obit`.

Instala la tarea independiente con `obit daemon enable`. Cerrar la ventana o salir desde el icono de la barra de menús no desactiva esa tarea.

Al eliminar `FileTomb.app`, tus datos permanecen por defecto en `~/Library/Application Support/obituary/`: `store.json` contiene el registro, `config.toml` los ajustes y `graveyard/` los archivos enterrados en ese volumen.

### Primer inicio de una app sin firma

La versión no tiene firma de Developer ID ni está notarizada, así que macOS la detiene la primera vez. Después de comprobar que la descarga viene de una página de versiones de confianza y de verificar el SHA-256, ábrela normalmente una vez. Si el sistema dice que no puede verificar al desarrollador, abre Ajustes del Sistema, luego Privacidad y seguridad, busca FileTomb al final de la página, elige «Abrir igualmente», confirma otra vez y abre la app de nuevo. No desactives Gatekeeper de forma global para esto ni borres el atributo de cuarentena de forma recursiva. Si el sistema indica que la app está dañada o contiene malware, o que una política de la empresa impide abrirla, detente ahí.

### La 1.6.0 necesita macOS 26

La ventana de macOS de la 1.6.0 necesita macOS 26. En macOS 15 y anteriores, el sistema dice que la app no es compatible con esta versión y no se abre. Está corregido en la 1.6.1.

## Ubuntu 24.04 (amd64)

Descarga el paquete de escritorio `obituary_<versión>_linux_amd64.deb` y `checksums.txt` desde la página de la versión. Desde el directorio de descarga, ejecuta los comandos siguientes, sustituyendo `VERSION` por la versión que descargaste; el paquete solo se instala si la comprobación tiene éxito:

```bash
file=obituary_VERSION_linux_amd64.deb
grep -F "  $file" checksums.txt | sha256sum --check --strict - && sudo apt install "./$file"
```

Después abre FileTomb desde la lista de aplicaciones. La ventana usa GTK 3 y WebKitGTK 4.1, y apt los instala junto con el paquete. Los programas están en `/usr/libexec/obituary/`, que no está en tu PATH; para usar `obit` en una terminal, instala la línea de comandos por separado con el script de instalación.

La bandeja necesita un escritorio que ofrezca StatusNotifierItem, y GNOME no lo hace de forma predeterminada. Allí abres la misma ventana desde la lista de aplicaciones, sin ninguna extensión, pero no hay icono en la bandeja. En escritorios que envían `Activate` de StatusNotifierItem (como KDE), un clic izquierdo en el icono abre la ventana directamente y el clic derecho abre el menú. Para que la bandeja aparezca en tu próximo inicio de sesión, activa «Start the tray at sign-in» en Settings; al desactivarlo se elimina la entrada de inicio que escribió FileTomb. Para desinstalar, consulta [Desinstalación](./uninstall).

## Bandeja del sistema

`obit init` hace que aparezca un icono en la bandeja al iniciar sesión. El icono se carga en memoria sin escribir archivos temporales en `%TEMP%`, espera al iniciar sesión a que la barra de tareas del Explorador esté lista y usa sincronización de escritor único cuando el Explorador se reinicia, evitando así tanto iconos en blanco como bloqueos silenciosos en Windows 10/11. Un doble clic izquierdo en el icono abre o enfoca directamente la pequeña ventana, y un clic derecho abre el menú de la bandeja. Desde su menú puedes:

- ver los entierros recientes y pulsar en uno para resucitarlo;
- consultar los elementos que caducan en las próximas 24 horas;
- abrir Space Checkup (va directo a Space Radar en la ventana, `--page radar`);
- pausar o reanudar la limpieza automática;
- abrir la ventana con «Open FileTomb» (si `obit-gui.exe` no está junto a `obitd.exe`, una notificación explica el problema);
- salir de la bandeja sin detener la tarea programada.

## La pequeña ventana

`obit-gui.exe` tiene cinco páginas principales: Expiring, Graveyard, For you, Settings y Logs. Puedes abrir la ventana desde «FileTomb» en Inicio, desde el acceso directo del escritorio, con un doble clic en el icono de la bandeja o con «Open FileTomb» en el menú de la bandeja. En una instalación nueva se abre un asistente inicial de 30 segundos con el menú contextual, el inicio de bandeja y una política de 30 días para Descargas premarcados (y 14 días opcionales para Escritorio); los usuarios existentes lo saltan automáticamente.

- **Cinco pestañas en Settings con enlaces directos**: Settings se organiza en cinco pestañas (General, Cleanup & policies, Integration, Advanced & AI, About) con navegación por teclado, memoria de pestaña en la sesión, puntos de aviso para actualizaciones o menú clásico y enlaces directos desde avisos y For you que resaltan la sección correspondiente. Las comprobaciones del sistema (menú contextual, inicio automático, accesos directos y estado de pausa) están aisladas por elemento para que un fallo puntual muestre una advertencia en esa fila sin bloquear toda la página en el esqueleto de carga (con botón de reintento si falla la lectura y el interruptor de pausa deshabilitado como desconocido si no puede leerse), mientras que las entradas antiguas de `Run` en Windows sin comillas pero con espacios se reconocen y normalizan al alternarlas.
- **Análisis Space Radar**: abre **Space Radar** (solo lectura, limitado a 3 s / 5000 entradas) desde el inicio, vistas vacías, asistente inicial, barra del cementerio o menú de la bandeja (`--page radar`). El diálogo adapta su altura en pantallas bajas manteniendo la lista desplazable sin recortar los botones del pie y oculta las píldoras de resumen cuando el escaneo falla. Analiza Descargas, Escritorio, Capturas de pantalla, carpetas de recepción detectadas (carpetas mensuales de WeChat 3.x/4.x, QQ `FileRecv`, grabaciones `Captures`, Telegram Desktop, Feishu/Lark, excluyendo estrictamente bases de datos de chat y cachés), archivos originales probablemente ya descomprimidos y, opcionalmente, elementos `%TEMP%` sin uso de más de 7 días respetando los filtros aprobados, para fijar 7 días de vida útil o enterrar en un clic con 7 días de recuperación.
- **Autodiagnóstico del servicio**: permanece oculto cuando todo funciona bien y muestra un banner compacto y diálogo de reparación en un clic si se detiene el servicio, se desactiva el inicio automático o la bandeja, falta una carpeta vigilada o hay alertas del cementerio, sin borrar archivos personales ni tumbas.
- **Registro automático**: la barra superior de la página de inicio indica «Auto registration: off» u «on». Púlsala para abrir Settings → Advanced & AI. Tanto en la parte superior de For you como en Settings puedes elegir entre desactivado (por defecto: solo entra lo que registráis tú y el agente), escalonado, totalmente automático o preguntar siempre. Consulta [Qué se registra](./auto-register). Más abajo, «Handled automatically» muestra lo registrado sin preguntar. Con un clic puedes deshacer el registro (se detiene la cuenta atrás y el elemento queda en su sitio) o prolongar la vida útil.
- **Escaneo asíncrono en segundo plano y alcance recursivo opcional**: añadir una política para una carpeta grande desde Settings → Cleanup & policies se guarda al instante y escanea en segundo plano con progreso en vivo sin congelar la ventana (cancelándose al instante si eliminas la política). Cambia a **Recursive subfolders** si necesitas vidas útiles por archivo anidado (profundidad 1–8, límite 1–1000 y limpieza opcional de carpetas vacías protegiendo `desktop.ini`; desactiva etiquetas en el gestor de archivos) con avisos claros para acotar con `IgnoreDirs` / `OnlyExts`.
- **Entierros fallidos y limpieza de discos ausentes**: si un elemento caduca pero no se puede enterrar, por ejemplo porque otro programa mantiene abierto el archivo, aparece en «Burials that failed» de For you, con el motivo y la fecha del siguiente intento. FileTomb reintenta a intervalos cada vez mayores. Tras varios fallos se detiene: «Retry» vuelve a intentarlo ahora y «Stop tracking» deja el elemento en su sitio sin seguirlo. Si se desconecta una unidad extraíble o desaparece una carpeta del cementerio del disco, For you y Graveyard muestran una tarjeta **Missing disk or grave**: vuelve a conectar la unidad temporalmente desconectada y pulsa **Refresh status** para recuperarla automáticamente, o usa **Confirm disk removed & clear record** solo cuando la unidad o carpeta haya sido eliminada de forma permanente (FileTomb vuelve a comprobar en tiempo real bajo bloqueo que ya no existe en disco antes de borrar el registro).
- **Barra de estadísticas del cementerio, límite de capacidad, paginación y resumen mensual**: la barra de estadísticas de Graveyard separa las métricas de los botones de acción para adaptarse a ventanas estrechas, admite ordenación en servidor y paginación «Cargar más» (Load more) más allá de las primeras 200 tumbas, e incluye el **Monthly Review** y la tarjeta **Space Freed** 100 % locales, sin red y sin nombres de archivo ni rutas (exportación SVG/PNG o copia de texto). En Settings → Cleanup & policies puedes fijar un límite de capacidad del cementerio (preajustes o tamaño personalizado); al reducir el límite se muestra una vista previa de las tumbas que se eliminarán antes de confirmar. Con un límite activo, Graveyard muestra una barra de uso y cualquier elemento individual mayor que el límite permanece en su sitio dentro de For you para que puedas eliminarlo permanentemente, prolongarlo, dejar de seguirlo o subir el límite.
- **Tarjetas agregadas por política y aprobación en lote («Approve all»)**: las carpetas o directorios vacíos caducados bajo una misma política se agrupan en una tarjeta única por política (desplegable hasta 200 elementos con botón «Conservar» individual), y cuando haya dos o más propuestas aprobables en For you → Proposals (incluidas propuestas de entierro de carpetas caducadas, excluidos los excesos de cuota y contenedores no disponibles), aparece «Approve all» a la derecha del encabezado: un diálogo enumera la instantánea exacta e indica cuántas carpetas caducadas irán al cementerio de inmediato (recuperables durante la retención), valida cada una con todas las comprobaciones de seguridad e informa cualquier fallo parcial manteniendo lo ya aprobado.
- **Contenedores y confianza de `.obitrules`**: mientras Docker o Podman no estén en ejecución, no podrás aprobar las propuestas de contenedores de ese motor. La tarjeta explica el motivo. Podrás aprobarlas cuando el motor esté en marcha. Al confiar en un archivo `.obitrules`, solo confías en la versión exacta que aparece en la ventana; si un `.obitrules` ya confiado se borra del disco («File removed»), pulsa **Remove record** para limpiar el registro obsoleto con seguridad y actualizar de inmediato los contadores de la bandeja y de For you.
- **Resurrección y cuatro idiomas**: tras resucitar un elemento, el aviso permite abrir su carpeta en el Explorador. La ventana, la bandeja y el menú contextual admiten English (`en`), 简体中文 (`zh-CN`), 繁體中文 (`zh-TW`) y 日本語 (`ja`) según `[ui] language` en `config.toml` (`auto` sigue el idioma del sistema) o desde Settings → General.
- La ventana solo está disponible para x64 y requiere el entorno de ejecución de WebView2, incluido en Windows 11 y presente en la mayoría de los equipos con Windows 10.

### Actualizaciones

Instala una versión estable más reciente desde Settings → About. FileTomb cierra la ventana y la bandeja, actualiza por el canal de instalación original (instalador gráfico `.exe`, Scoop, WinGet o script) y luego intenta restaurar la bandeja y volver a abrir la ventana. Si falla, la misma página muestra el error y la ruta del log.

Una copia que descomprimiste tú mismo también se actualiza en su sitio; su botón dice «Download and restart to update». FileTomb descarga la versión desde GitHub (desde el espejo de China continental si GitHub no responde en diez segundos), comprueba su SHA-256 y solo entonces cierra la ventana y reemplaza los programas propios de FileTomb en esa carpeta (`obit`, `obitd`, `obit-gui` y `filetomb-shell.dll`). Los demás archivos de la carpeta no se tocan, y tampoco PATH ni el menú Inicio. Los programas anteriores esperan un día en una carpeta oculta `.obituary-update-…` del mismo lugar y luego pasan al cementerio, donde aún se pueden resucitar; si falla cualquier paso, incluido un `obit` nuevo que no arranca, se restaura la versión anterior. Hace falta una versión estable (no una compilación de desarrollo), todos los programas de la versión en la carpeta como archivos normales y una carpeta donde el usuario actual pueda escribir sin permisos de administrador. Si algo de esto no se cumple, la página indica qué y puedes descargar la copia nueva desde la página de versiones. Desde un terminal, `obit update --apply` hace lo mismo. «What changed» muestra las notas en el idioma de la ventana, o en inglés si no hay traducción.

### Ocho estilos

Elige uno en Settings → General → Appearance. El cambio es inmediato y solo afecta a la ventana de este equipo. El estilo predeterminado **Calendario** permite alternar el modo **Claro / Oscuro / Sistema** con la misma disposición junto al botón de actualizar superior (con transición circular que respeta `prefers-reduced-motion`) y desde un selector de tres estados en Appearance; los otros siete estilos mantienen sus paletas fijas.

| Estilo | Descripción |
|---|---|
| Calendario | Una columna por día. Cada archivo aparece en la fecha de su entierro o eliminación definitiva. Arrástralo a una fecha posterior para ampliar su vida útil, o haz clic en el encabezado de un día para seleccionar todos sus elementos y prolongar, enterrar, resucitar o eliminar definitivamente en lote desde la barra inferior (con confirmaciones distintas para entierro y eliminación definitiva). Cuatro o más elementos de la misma política recursiva en una columna se agrupan automáticamente en una cápsula de política (con selección grupal, acciones en lote o despliegue) y límites de renderizado por columna para mantener fluidas listas de 500–1000 elementos. Arrastra los bordes de columna para ajustar su ancho por vista (110–480 px), haz doble clic en el tirador para restablecer una columna, mantén `Shift` al arrastrar para ajustar todas juntas o usa `Shift+doble clic` para restablecerlas todas; las columnas anchas muestran nombres completos y las estrechas preservan prefijos, extensiones y emojis ZWJ sin cortar caracteres CJK iniciales. |
| Una línea | Un solo campo de entrada, todo desde el teclado: busca un archivo y pulsa Intro para resucitarlo o ampliar su vida útil. |
| Túnel | Un túnel temporal en 3D. Cuanto más cerca está un archivo, antes caduca. Usa la rueda para recorrer el tiempo. |
| Vigilia | Fondo oscuro con una luz por archivo. Cuanto más tenue es la luz, menos tiempo queda. |
| Esquelas | La página de esquelas de un periódico, con columnas en letra con serifa y un sello al resucitar un archivo. |
| Horizonte | Los archivos en seguimiento aparecen sobre el suelo; el cementerio, debajo. |
| Mica | Apariencia nativa de Windows 11 con una barra lateral. |
| Noche | Tema oscuro y discreto con una barra superior. |

## Menú contextual

`obit init` instala por defecto el menú contextual del Explorador solo para el usuario actual. Haz clic con el botón derecho en un archivo o carpeta, elige «Add to FileTomb» y selecciona:

- **1 día / 7 días / 30 días**: se entierra al caducar; hasta entonces puedes usarlo normalmente.
- **Conservar siempre (Spare)**: cancela la cuenta atrás activa y protege el archivo frente a la limpieza automática por políticas de carpetas.
- **Bury now (recoverable)**: va al cementerio de inmediato. Puedes resucitarlo durante la retención, que por defecto es de siete días.

Puedes seleccionar varios archivos a la vez. Una notificación muestra cuántos se añadieron, cuándo se enterrarán y cuántos fallaron. En Windows 11 con el modo de programador activado, `obit init` registra la entrada «FileTomb» directamente en el primer nivel del menú contextual sin permisos de administrador (tanto sobre archivos o carpetas seleccionados como en el fondo de la carpeta, limpiando automáticamente las entradas clásicas duplicadas). Si el modo de programador está desactivado, usa automáticamente el menú clásico («Mostrar más opciones» o Mayús+clic derecho) y la página de Ajustes ofrece un acceso directo a la configuración para desarrolladores de Windows para activarlo y actualizar el menú. `obit init --dry-run` enumera las entradas con sus comandos y `obit doctor` comprueba la instalación.

Si tras actualizar todas las etiquetas del menú del Explorador aparecen en otro idioma admitido, el menú sigue funcionando. `obit doctor` lo indica como información (JSON: `installation: label-language-mismatch`). `obit init --context-menu --yes` aplica el idioma actual de la interfaz.

En Finder usa Acciones rápidas; en Nautilus, Scripts → FileTomb. Dolphin pasa el mismo destino al pulsar un espacio vacío o una sola carpeta, por lo que no ofrece acciones en ninguno de esos casos. En Dolphin, el submenú FileTomb está disponible para un archivo o una selección múltiple, y una política requiere al menos dos carpetas seleccionadas. Para una sola carpeta seleccionada, usa la línea de comandos o Nautilus. Actualiza el menú existente con `obit init --context-menu --yes`.

## Iconos y menús

`obit init` configura estas opciones de forma predeterminada. Cada una tiene su propio interruptor en Settings → Integration → Icons and menus:

| Opción | Qué controla |
|---|---|
| Icono de la bandeja | Muestra FileTomb en el área de notificación. Ocultarlo no detiene la limpieza. |
| Icono de la barra de tareas | Si la ventana ocupa un lugar en la barra de tareas mientras está abierta. |
| Menú Inicio | La entrada «FileTomb» en Inicio. |
| Acceso directo del escritorio | «FileTomb» en el escritorio. |
| Menú contextual | La entrada «Add to FileTomb» del Explorador. |

Si no los quieres al instalar, añade `obit init --no-context-menu` para omitir el menú contextual o `--no-shortcuts` para omitir los accesos directos del menú Inicio y del escritorio. Las mismas opciones valen al desinstalar: `obit init --uninstall --no-shortcuts` deja los accesos directos existentes y retira lo demás como de costumbre, y `--no-context-menu` hace lo mismo con el menú contextual.

Las fechas de entierro del Explorador se explican en [Políticas de carpetas](./folder-policies#dates-in-explorer).
