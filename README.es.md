<p align="center"><a href="README.md"><img src="docs/assets/flags/us.svg" height="14" align="absmiddle" alt="">&nbsp;English</a> | <a href="README.zh-CN.md"><img src="docs/assets/flags/cn.svg" height="14" align="absmiddle" alt="">&nbsp;简体中文</a> | <a href="README.zh-TW.md"><img src="docs/assets/flags/cn.svg" height="14" align="absmiddle" alt="">&nbsp;繁體中文</a> | <a href="README.ja.md"><img src="docs/assets/flags/jp.svg" height="14" align="absmiddle" alt="">&nbsp;日本語</a> | <a href="README.ko.md"><img src="docs/assets/flags/kr.svg" height="14" align="absmiddle" alt="">&nbsp;한국어</a> | <a href="README.es.md"><img src="docs/assets/flags/es.svg" height="14" align="absmiddle" alt="">&nbsp;Español</a> | <a href="README.fr.md"><img src="docs/assets/flags/fr.svg" height="14" align="absmiddle" alt="">&nbsp;Français</a> | <a href="README.de.md"><img src="docs/assets/flags/de.svg" height="14" align="absmiddle" alt="">&nbsp;Deutsch</a> | <a href="README.pt-BR.md"><img src="docs/assets/flags/br.svg" height="14" align="absmiddle" alt="">&nbsp;Português (Brasil)</a> | <a href="README.ru.md"><img src="docs/assets/flags/ru.svg" height="14" align="absmiddle" alt="">&nbsp;Русский</a></p>
<div align="center">
  <h1>
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/brand/obituary-horizontal-dark.png">
      <source media="(prefers-color-scheme: light)" srcset="docs/assets/brand/obituary-horizontal-light.png">
      <img alt="FileTomb 文件墓碑" src="docs/assets/brand/obituary-horizontal-light.png" width="520">
    </picture>
  </h1>
  <p>
    <strong>FileTomb — Pon fecha de caducidad a tus archivos temporales</strong><br>
    Descargas, capturas y archivos temporales pasan a un cementerio local al caducar y se restauran en un clic durante 7 días: sin miedo a borrar por error ni limpiezas manuales.<br>
    <sub>Gratis, código abierto y 100 % local · FileTomb (antes Obituary) — la CLI sigue siendo <code>obit</code>, 100 % compatible con 1.x · <a href="https://filetomb.woodfish.site">filetomb.woodfish.site</a></sub>
  </p>
  <p>
    <a href="https://github.com/woodfishhhh/obituary/releases/latest"><strong>Descargar (Windows .exe / macOS .dmg / Linux)</strong></a> ·
    <a href="https://filetomb.woodfish.site">Sitio web</a> ·
    <a href="#para-el-día-a-día">Uso diario</a> ·
    <a href="#para-desarrolladores-y-agentes-de-ia">Desarrolladores e IA</a> ·
    <a href="#instalación">Instalación</a> ·
    <a href="#inicio-rápido">Inicio rápido</a> ·
    <a href="docs/usage.en.md">Guía de usuario</a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/demo/demo-en-dark.gif">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/demo/demo-en-light.gif">
    <img alt="Demostración de FileTomb: el rm -rf build de un agente es detenido por el guardia de eliminación, obit rm -rf build lo entierra en su lugar y obit resurrect --last lo devuelve todo" src="docs/assets/demo/demo-en-light.gif" width="100%">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/i18n/es/lifecycle-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/i18n/es/lifecycle-light.svg">
    <img alt="Ciclo de vida de FileTomb: registrar (obit add debug.log 2h o desde el menú contextual) → caducar (obit list muestra lo que queda; antes puedes usar obit extend u obit spare) → recoger en el cementerio (obit graveyard, conservado siete días por defecto) → resucitar (obit resurrect 3, vuelve a su lugar sin sobrescribir), o eliminar permanentemente después de la retención (obit purge)" src="docs/assets/readme/i18n/es/lifecycle-light.svg" width="100%">
  </picture>
</p>

FileTomb asigna una fecha de caducidad a archivos y carpetas temporales. Haz clic derecho en un instalador o captura, arrastra archivos a la ventana pequeña, ejecuta una revisión de solo lectura con Radar de Espacio o activa reglas automáticas con filtros de extensión y tamaño para Descargas, Escritorio, Capturas y carpetas de recepción detectadas (WeChat, QQ, grabaciones de pantalla, Telegram, Feishu): al vencer el plazo se mueven a un cementerio local en la misma unidad durante 7 días, listos para restaurarse en un clic sin sobrescribir archivos nuevos. Debajo de la app de escritorio funciona la CLI de código abierto `obit`, con control de vida útil, guardia de eliminación y limpieza de contenedores para desarrolladores y más de 30 agentes de IA. Funcionamiento interno en [docs/architecture.md](docs/architecture.md) (en chino).

## Para el día a día

- **Clic derecho en un segundo y perdón instantáneo para archivos importantes.** Haz clic derecho en el Explorador de Windows (menú **FileTomb** de primer nivel en Windows 11 con Modo desarrollador activo, sin privilegios de administrador; respaldo clásico si está desactivado), Acciones rápidas de Finder (macOS) o Nautilus / Dolphin (Linux) para elegir 1, 7 o 30 días, enterrar ahora o marcar **Perdonar** para conservarlo siempre. Las fechas de entierro se muestran en Explorador, Finder y Dolphin sin alterar el nombre real.
- **Carpetas de apps detectadas + protección de subcarpetas, modo recursivo opcional, limpieza segura de carpetas vacías y filtros de tamaño.** Además de Descargas, Escritorio y Capturas, detecta en modo solo lectura carpetas de recepción frecuentes (WeChat `FileStorage/File` y `xwechat_files/*/msg/file`, QQ `FileRecv`, grabaciones `Captures`, Telegram Desktop, Feishu — excluyendo estrictamente bases de datos de chat y configuraciones) para activarlas en un clic. Las políticas rastrean elementos de primer nivel por defecto, o puedes activar el modo recursivo (`obit watch --scope recursive --max-depth 1..8 --max-items 1..1000`, profundidad predeterminada 8 y ventana deslizante de 500 elementos por antigüedad de modificación; omite `.git`, enlaces simbólicos/junctions y cementerios, y desactiva las etiquetas en Explorador/Finder para evitar tormentas de escritura). Añade `--clean-empty-dirs` si también quieres proponer el entierro de subcarpetas hoja vacías tras permanecer vacías toda una vida útil (protegiendo carpetas con `desktop.ini` personalizado y árboles no vacíos). Protege subcarpetas importantes (incluidos directorios anidados con reglas `.gitignore` como `deps`, `android/ndk/deps`, `**/vendor`; los directorios padre descienden de forma transparente para que carpetas y archivos hermanos sigan caducando con normalidad), documentos o archivos grandes (`obit watch --ignore-dir`, `--ignore-ext`, `--only-ext`, `--min-size`, `--max-size`, con fusión parcial por campo y borrado selectivo con `0` o `""`, más selector de carpetas y chips predefinidos en Ajustes). Antes de la primera limpieza o al ampliar el alcance pide confirmación; las subcarpetas caducadas (incluidas las carpetas mensuales de WeChat) también esperan aprobación.
- **Radar de Espacio de solo lectura, ventana arrastrar-y-soltar y Resumen Mensual local.** Abre el **Radar de Espacio** acotado y de solo lectura desde el inicio, la bienvenida, la barra del cementerio o el menú de la bandeja: además de Descargas, Escritorio, Capturas y archivos `%TEMP%` inactivos durante 7 días (opcional), analiza carpetas de recepción de apps (WeChat, QQ, grabaciones, Telegram, Feishu — sin tocar bases de datos de chat) y detecta archivos comprimidos grandes con carpeta ya descomprimida al lado, respetando los filtros aprobados para asignar 7 días de vida útil o enterrar en un clic al cementerio recuperable durante 7 días. Arrastra archivos a la ventana, busca y filtra, amplía plazos en el calendario o abre el **Resumen Mensual** anonimizado y sin red (exportación SVG/PNG y copia en texto plano sin nombres de archivo ni rutas, con aviso mensual discreto y silenciable). Disponible en inglés, chino simplificado, chino tradicional y japonés, con ocho aspectos.
- **Entierra primero, elimina después (7 días para deshacer por defecto).** Lo caducado permanece 7 días en la misma unidad y vuelve a su sitio con un clic o `obit resurrect` sin sobrescribir archivos nuevos; los entierros de políticas recursivas también reconstruyen de forma segura las carpetas padre eliminadas en Windows, macOS y Linux mediante anclas de raíz de política verificadas y restauración topológica por lotes. Con el límite opcional `[graveyard] max_size` (`obit config --max-size` o Ajustes), al superar la capacidad se eliminan primero las tumbas más antiguas, mientras un elemento individual mayor que el límite queda seguro para tu revisión.
- **Seguimiento por identidad, no por nombre.** Cada registro guarda el número de serie del volumen y el ID de archivo de 128 bits, de modo que un archivo renombrado o movido sigue encontrándose y otro archivo en la ruta anterior queda intacto.
- **Arranque rápido, autorreparación residente y almacenamiento 100 % local.** Arranque en frío más rápido para usuarios existentes y ajuste suave de memoria en reposo para la bandeja (respetando al 100 % `GOGC` / `GOMEMLIMIT` explícitos). El diagnóstico de autorreparación permanece invisible cuando todo funciona bien y muestra una barra compacta de reparación en un clic en la pequeña ventana si el servicio se detiene, el inicio automático o la bandeja están desactivados, falta una carpeta vigilada o hay avisos del cementerio. Vive en la bandeja sin molestar (doble clic en Windows o Activate en KDE para abrir la ventana; clic derecho para abrir el Radar de Espacio, restaurar entierros recientes o pausar). Tus archivos nunca salen de tu equipo.

## Para desarrolladores y agentes de IA

FileTomb nació cuando los agentes de programación de IA llenaban nuestros repositorios de scripts de depuración, registros, capturas y `test-results/` más rápido de lo que podíamos limpiar. Desde la versión 0.0.1, todas las entregas se han construido en repositorios vigilados por el propio FileTomb.

- **El agente etiqueta su propio trabajo temporal.** `obit init` conecta FileTomb con más de 30 agentes de IA (`OBIT.md`, Agent Skill y MCP opcional). El agente da vida útil con `obit mark` a scripts, registros y capturas, pide espacio temporal con `obit mktemp`, entierra lo dudoso con `obit bury` y registra `*.bak`. Si vuelve a leer un archivo enterrado en esos 7 días, FileTomb le da su número al instante para restaurarlo con `obit resurrect`.
- **Guardia de eliminación frente a un mal `rm -rf`.** Con el guardia activo, `rm -rf`, `git clean`, `Remove-Item`, `find -delete` y `xargs rm` se detienen y se reemplazan por el comando `obit` equivalente rumbo al cementerio. También bloquea `wsl --unregister` y borrados destructivos de Podman / Docker / Compose (`podman volume rm`, `podman system reset`, `docker compose down -v`, `docker rm -v`), indicando antes cómo respaldar.
- **Verificación de ruta real aunque el shell altere el comando.** Un error de comillas o un proxy puede convertir `rm -rf "$OUT"/` en `rm -rf /`. Antes de actuar, `obit rm` comprueba la ruta real en disco, rechaza raíces de unidad, carpetas del sistema y el perfil de usuario, y entierra el resto de forma recuperable. En Windows, las eliminaciones de Codex en backticks o `$(…)` se detienen incluso entre comillas.
- **Registro automático opcional y orden al cerrar sesión.** Desactivado por defecto; al activarlo en Ajustes admite modo escalonado, automático o preguntar por todo según reglas (`.playwright-mcp/`, `test-results/`, `*.log`, `*.bak`, `*.orig`, `*~`). Nunca registra dependencias, artefactos ni cachés, y jamás toca archivos seguidos por Git. Al cierre de sesión puede pedir al agente una vez que clasifique los archivos nuevos conservando los entregables.
- **Contenedores Docker, Podman, nerdctl y volúmenes locales de Docker.** Usa `obit docker add <container> 3d`, `obit podman add <container> 3d` o `obit nerdctl add <container> 3d` para dar vida útil a contenedores temporales (se detienen al caducar, `obit resurrect` los reinicia y solo se borran tras la retención). Gestiona volúmenes locales explícitos con `obit mark --docker-volume cache 3d` o `obit bury --docker-volume -- cache` (sin registro automático ni borrado de imágenes o redes).
- **100 % compatible con 1.x.** La CLI sigue siendo `obit` / `obitd`, conservando configuración, registros, `.obitrules`, variables de entorno y herramientas MCP de 1.x; actualiza sin cortes con `obit update`.

## Instalación

Windows 10 / 11, macOS y Linux (x64 y ARM64).

- **Usuarios de escritorio (recomendado):** descarga el instalador desde [GitHub Releases](https://github.com/woodfishhhh/obituary/releases/latest) o en [filetomb.woodfish.site](https://filetomb.woodfish.site):
  - **Windows:** instalador gráfico `FileTomb-Setup-<version>-windows-amd64.exe` (sin permisos de administrador, asistente inicial de 30 segundos).
  - **macOS:** `.dmg` universal (arrastrar a `Applications`): ventana pequeña, bandeja en la barra de menús con insignia de pendientes, notificaciones clicables, Acciones rápidas de Finder, etiquetas de fecha y guía de enlace simbólico CLI en Settings → About.
  - **Linux:** paquete `.deb` para Ubuntu 24.04 amd64 (ventana, bandeja, acciones de Nautilus / Dolphin), o el script `install.sh` en otras distribuciones.
- **Gestores de paquetes y scripts:** WinGet (`winget install woodfishhhh.FileTomb`), Scoop (`obituary`), Homebrew (`woodfishhhh/tap/obituary`), `install.ps1` / `install.sh` — instalación manual, actualización y desinstalación en la [guía de instalación](docs/install.en.md).
- **Deja que tu agente de IA lo instale y conecte:** envíale esta frase; instalará FileTomb, se conectará y se detendrá cuando la decisión sea tuya:

```text
Read https://filetomb.woodfish.site/agent-install.md and follow it to install FileTomb and connect it to yourself.
```

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/agents/agents-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/agents/agents-light.svg">
    <img alt="Agentes a los que se conecta FileTomb: Claude Code, Codex, Cursor, GitHub Copilot, Gemini CLI, Windsurf, Trae, Qoder, CodeBuddy, Kimi, DeepSeek Harness, WorkBuddy, OpenCode, Cline, Roo Code, Kilo Code, OpenClaw, Hermes, MiniMax Code, Lingma, Google Antigravity, Mistral Vibe, Factory Droid, ZCode, Pi y Oh My Pi" src="docs/assets/readme/agents/agents-light.svg" width="100%">
  </picture>
</p>

Cada plataforma de un vistazo:

| | Windows | macOS | Linux |
|---|---|---|---|
| Instalación | Instalador gráfico `FileTomb-Setup-<version>-windows-amd64.exe` (sin admin, guía de 30 s), WinGet (`winget install woodfishhhh.FileTomb`), Scoop (`obituary`), `install.ps1` | `.dmg` universal, Homebrew (`woodfishhhh/tap/obituary`), `install.sh` | `.deb` Ubuntu 24.04 amd64, `install.sh` |
| Comprobación de caducidad | proceso residente en la bandeja, Programador de tareas como respaldo | agente launchd de usuario | temporizador `systemd --user`; crontab de usuario sin systemd |
| CLI, cementerio y resurrección, registro automático opcional, guardia de eliminación, integración con agentes (Skill, MCP, CLI), contenedores Docker / Podman / nerdctl, políticas de carpetas | sí | sí | sí |
| Bandeja, ventana pequeña, menús contextuales, fechas de entierro en el gestor de archivos | sí (menú de primer nivel en Win11 con Modo desarrollador, sin UAC; respaldo clásico) | Ventana y bandeja en macOS (DMG universal) · Finder: Acciones rápidas, Etiquetas de fecha | Ventana y bandeja en Ubuntu 24.04 amd64 (deb) · Nautilus: Scripts · Dolphin: menú, Etiquetas de fecha |
| Modo Papelera de reciclaje | sí | sí (Papelera de macOS) | sí |

Con la supervisión de escritorio activada, el proceso de la bandeja atiende los vencimientos y una tarea independiente comprueba los pendientes cada hora. Las ediciones sin bandeja mantienen el intervalo de cinco minutos.

## Cambiar el idioma

FileTomb admite English (`en`), chino simplificado (`zh-CN`), chino tradicional (`zh-TW`) y japonés (`ja`) en la CLI, la bandeja, la ventana pequeña y los menús del gestor de archivos.

- Cambio temporal: establece `OBIT_LANG=en`, `OBIT_LANG=zh-CN`, `OBIT_LANG=zh-TW` o `OBIT_LANG=ja` antes de un comando.
- Guardar la opción: ejecuta `obit config --language en` / `zh-CN` / `zh-TW` / `ja` / `auto`, o cámbialo en Ajustes.
- Selección automática: elimina `OBIT_LANG` y deja `ui.language = auto`; FileTomb revisa la configuración, `LC_ALL`, `LC_MESSAGES`, `LANG` y el idioma de la interfaz del sistema.
- Alcance: la salida de la CLI para personas, la bandeja, la ventana pequeña y el menú del Explorador siguen este idioma. El texto de protocolo de Hook y MCP permanece en inglés y estable.
- Unidad de tamaño: la CLI, la ventana pequeña y las notificaciones de escritorio muestran tamaños en `MB` decimales (base 1000) por defecto; ejecuta `obit config --size-unit mib`, define `OBIT_SIZE_UNIT=mib` o cámbialo en Ajustes para usar `MiB` binarios (base 1024).

## Inicio rápido

Comandos habituales (sustituye `<id>` por el número del recibo de `obit add` o `obit bury`, o por el número de `obit list` / `obit graveyard`):

```powershell
obit add debug.log 2h                       # bury it in 2 hours (alias: mark)
obit add output\shots 1d12h                 # folders work too
obit add report.zip --at "2026-12-01 18:00" # at a given moment
obit watch Downloads 30d --ignore-ext .pdf,.docx --max-size 500MB # folder policy with extension & size filters (--ignore-dir / --only-ext / --min-size; 0 or "" clears a field)
obit watch SDKCache 14d --ignore-dir android/ndk/deps,**/vendor    # protect nested subfolders (.gitignore rules); sibling folders still expire normally
obit watch Archive 30d --scope recursive --clean-empty-dirs --max-depth 8 --max-items 500 # opt-in recursive file + safe empty-dir cleanup (skips .git, links & desktop.ini; labels off)
obit list                                   # what is left and for how long
obit extend <id> 1d                         # one more day
obit spare <id>                             # stop tracking, keep the file (alias: cancel)
obit reap                                   # bury everything that is due now (alias: sweep; --dry-run previews)
obit bury old-build                         # bury right away
obit graveyard                              # what is in the graveyard and when it will be purged (--here: this folder only)
obit resurrect <id>                         # put it back; if the name is taken, it comes back renamed, never overwriting
obit resurrect --last                       # undo the last deletion: everything one obit bury / obit rm buried comes back
obit purge                                  # purge what is past retention (--all for everything, after confirming; --dry-run previews)
obit purge <id>                             # purge this grave now (permanent; asks first, --yes outside a terminal); also abandons an unverifiable interrupted resurrect
obit stats                                  # eulogy: how much was buried, space freed, resurrections (alias: eulogy)
obit log                                    # the full record of everything done
```

La ejecución en segundo plano, la conexión de cada agente, el guardia de eliminación, MCP y Skill se explican en la [guía de usuario](docs/usage.en.md).

## Documentación

- [Guía de usuario](docs/usage.en.md): todas las funciones en detalle
- [Guía de instalación](docs/install.en.md): instalación manual, actualización y desinstalación
- [Cobertura de agentes](docs/agents.md): hasta dónde se conecta cada uno de los 30 agentes
- [Índice de documentación](docs/README.md): todos los documentos, incluida la arquitectura y las normas de código
- [Política de firma de código](https://filetomb.woodfish.site/docs/en/code-signing): firma de código gratuita proporcionada por [SignPath.io](https://about.signpath.io/), con certificado de [SignPath Foundation](https://signpath.org/)
- [Política de privacidad](https://filetomb.woodfish.site/docs/en/privacy)

## Construye FileTomb con nosotros

Se aceptan issues y pull requests. Lo más útil es un issue que incluya su solución: encuentras el problema, lo arreglas y, cuando se integra, tu avatar aparece aquí. [CONTRIBUTING.md](CONTRIBUTING.md) explica cómo empezar; informa en privado de cualquier problema que pueda eliminar el archivo equivocado, como se describe en [SECURITY.md](SECURITY.md).

<a href="https://github.com/woodfishhhh/obituary/graphs/contributors"><img alt="Colaboradores" src="https://contrib.rocks/image?repo=woodfishhhh/obituary&max=100"></a>

Los usuarios de habla china también conversan en el grupo QQ **1135603207** y en la comunidad [LINUX DO](https://linux.do).

<p>
  <a href="https://star-history.com/#woodfishhhh/obituary&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date&theme=dark">
      <img alt="Historial de estrellas" src="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date" width="100%">
    </picture>
  </a>
</p>

## Licencia

[MIT](LICENSE)
