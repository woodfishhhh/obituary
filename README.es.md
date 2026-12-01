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
    <strong>FileTomb — La papelera y guardia de vida útil para agentes de programación de IA</strong><br>
    Lo que tu IA deja atrás se va solo cuando caduca; lo que tu IA elimina vuelve durante siete días.<br>
    <sub>FileTomb (antes Obituary) — la CLI sigue siendo <code>obit</code>, 100 % compatible con 1.x · <a href="https://filetomb.woodfish.site">filetomb.woodfish.site</a></sub>
  </p>
  <p>
    <a href="#por-qué-filetomb">Por qué FileTomb</a> ·
    <a href="#instalación">Instalación</a> ·
    <a href="#inicio-rápido">Inicio rápido</a> ·
    <a href="docs/usage.en.md">Guía de usuario</a> ·
    <a href="docs/README.md">Documentación</a>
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

FileTomb es la papelera y guardia de vida útil para agentes de programación de IA: el agente y tú decidís qué entra. El agente da una vida útil a los scripts de depuración, registros y capturas que escribe, y tú añades tus propios archivos desde el menú contextual; todo lo que entra se entierra al caducar y puede restaurarse tal como estaba durante siete días. Nadie tiene que acordarse de limpiar y el `rm -rf` de un agente ya no destruye nada para siempre. Consulta [docs/architecture.md](docs/architecture.md) para conocer su funcionamiento interno (en chino).

## Por qué FileTomb

Los agentes nos llevaron a escribirlo. En cuanto la versión 0.0.1 funcionó, la instalamos en nuestros propios equipos, y desde entonces cada versión ha sido escrita por agentes en los repositorios que vigilaba.

- **Los agentes ensucian más rápido de lo que las personas limpian.** Alternar entre Claude Code, Codex, DeepSeek y WorkBuddy llena pronto un proyecto de scripts de depuración, registros, capturas y `test-results/`. Nadie sabe qué sigue siendo útil, así que nadie se atreve a borrarlo. FileTomb deja la decisión en manos de quien mejor lo sabe: el agente reconoce sus scripts y registros y les da una vida útil con `obit mark` al escribirlos; tú añades tus archivos desde el menú contextual. Una vez dentro, se entierran al caducar y nadie tiene que recordar la limpieza.
- **¿No sabes si todavía hace falta? Entiérralo.** `obit bury` lo mueve al cementerio, donde puede restaurarse tal como estaba durante siete días antes de eliminarse de verdad. Si un agente lo necesita durante esos siete días, FileTomb le avisa al instante de que está en el cementerio y le da su número; `obit resurrect` lo devuelve. El resto del tiempo no molesta: el agente puede empezar sabiendo solo que FileTomb está allí, sin leer primero una lista.
- **Miedo a un solo `rm -rf`.** Que un agente borre un directorio personal o una unidad completa ya no es una hipótesis. Con el guardia de eliminación activado, `rm -rf`, `git clean` y `Remove-Item` se detienen y se sustituyen por el comando `obit` equivalente: las cosas van al cementerio en lugar de desaparecer. También se detienen rodeos como `find -delete` y `xargs rm`, además de `wsl --unregister` y comandos destructivos de datos en Podman / Docker / Compose.
- **Miedo a que el comando cambie por el camino.** Entre el comando que pretende el agente y el que se ejecuta están las comillas y escapes del shell, y a veces un proxy que reescribe comandos. Si se pierde un carácter, `rm -rf "$OUT"/` se convierte en `rm -rf /`. FileTomb no confía solo en el texto: antes de que `obit rm` toque nada comprueba la ruta real del disco, rechaza raíces de unidad, directorios del sistema y el propio perfil del usuario, y entierra todo lo demás de forma recuperable. En Windows, Codex pasa el comando por otro shell, así que también se detiene una eliminación dentro de backticks o sustituciones de shell aunque esté entre comillas.

## Qué hace FileTomb

- **Da una vida útil a archivos y carpetas.** `obit add debug.log 2h` lo entierra cuando se acaba el tiempo. Elige un momento con `--at`, amplíalo con `extend` o perdónalo con `spare`.
- **El agente decide qué entra.** `obit init` añade FileTomb a las instrucciones del agente (`OBIT.md`, Agent Skill y MCP son opcionales). El agente da una vida útil con `obit mark` a sus scripts, registros y capturas, obtiene espacio temporal con `obit mktemp`, entierra lo dudoso con `obit bury` y registra los archivos `*.bak` que deja al editar.
- **Tú también puedes añadir archivos.** Haz clic derecho en archivos o carpetas en el Explorador de Windows (menú **FileTomb** de primer nivel en Windows 11 con el Modo de desarrollador activo, sin privilegios de administrador), Acciones rápidas en Finder (macOS) o Scripts / menús en Nautilus y Dolphin (Linux) para darles 1, 7 o 30 días o enterrarlos ahora; también puedes dar una política a una carpeta como Downloads.
- **Registro automático cuando lo quieras.** Está desactivado por defecto. Al activarlo en Settings, registra por reglas (`.playwright-mcp/`, `test-results/`, `*.log`, copias `*.bak`, `*.orig` o `*~`) y por las escrituras que ven los hooks. Hay tres modos: escalonado, totalmente automático o preguntar por todo. Las dependencias, salidas de compilación y cachés nunca se registran automáticamente y los archivos seguidos por Git nunca se tocan. El proceso residente registra los archivos después de la escritura, por lo que un archivo nuevo puede tardar un momento en aparecer en `obit list`.
- **Orden al terminar la sesión.** Cuando un agente está a punto de detenerse, FileTomb enumera los archivos que creó en esa sesión y aún no se han clasificado, y le pide que dé una vida útil o entierre scripts, registros y capturas, conservando los entregables. Como máximo una vez por sesión.
- **Lo que elimina un agente puede volver.** Con el guardia activado, `rm -rf`, `git clean`, `Remove-Item`, `wsl --unregister` y los comandos de borrado de datos de Podman / Docker / Compose (`podman volume rm`, `podman system reset`, `docker compose down -v`, `docker rm -v`) se detienen: los borrados de archivos reciben el `obit` equivalente para ir al cementerio, y los de WSL / Podman indican primero cómo hacer copia de seguridad.
- **Entierra primero, elimina después.** El cementerio conserva todo durante siete días por defecto; `obit resurrect` lo devuelve a su lugar y nunca sobrescribe lo que hay allí. Con un límite opcional `[graveyard] max_size` (`obit config --max-size`), al superar la capacidad se eliminan primero las tumbas más antiguas, mientras que un elemento individual mayor que el límite permanece a salvo en su sitio para tu revisión.
- **Los archivos se siguen por identidad, no por nombre.** Cada registro conserva el número de serie del volumen y el ID de archivo de 128 bits, así que un archivo renombrado o movido sigue encontrándose; si otro archivo ocupa la ruta anterior, se deja intacto.
- **Claude Code y Codex.** `obit init` registra hooks y un Agent Skill; el servidor MCP es opcional y `--uninstall` solo elimina lo que añadió FileTomb.
- **Vive en la bandeja, como Everything (Windows).** `obit init` inicia un icono en la bandeja al entrar. Haz doble clic en el icono de bandeja en Windows (o Activate en escritorios Linux como KDE) para abrir la ventana pequeña directamente; el menú contextual muestra entierros recientes, permite resucitarlos, pausar la limpieza automática y abrir ajustes. El Programador de tareas de Windows queda como respaldo.
- **Una ventana pequeña (Windows / macOS / Ubuntu 24.04 amd64).** Expiring, Graveyard, For you, Settings y Logs permiten resucitar archivos, aprobar propuestas, seleccionar un día entero en el calendario para acciones en lote y cambiar ajustes sin la línea de comandos. Incluye chino e inglés, con ocho aspectos.
- **Menú contextual y fechas de entierro.** En Windows 11 con Modo de desarrollador activo, FileTomb registra una extensión nativa para un menú **FileTomb** de primer nivel (en archivos seleccionados y fondo de carpeta, sin UAC y evitando duplicados con el menú clásico); sin Modo de desarrollador vuelve automáticamente al menú clásico en “Mostrar más opciones” con acceso a Configuración. También disponible en Acciones rápidas de Finder (macOS) y Scripts de Nautilus / Dolphin (Linux). Los elementos seguidos muestran fechas en el Explorador (actualizadas en el idioma de la interfaz) y como etiquetas nativas en Finder y Dolphin sin cambiar el nombre real.
- **Contenedores Docker, Podman y nerdctl.** Da vida útil a contenedores con `obit docker add <container> 3d`, `obit podman add <container> 3d` o `obit nerdctl add <container> 3d` (containerd / Rancher Desktop); al caducar se detienen (`obit resurrect` los inicia de nuevo) y solo se eliminan después de la retención. Con el registro automático, también se registran contenedores independientes iniciados por una sesión del agente para el proyecto.
- **Volúmenes locales de Docker.** Con `obit mark --docker-volume cache 3d` (también `add`), `cache` se enterrará dentro de tres días. Para enterrarlo ahora, usa `obit bury --docker-volume -- cache`. Los volúmenes nunca se registran automáticamente. FileTomb solo trata los que registres o entierres expresamente y no elimina imágenes ni redes.
- **Políticas de carpetas.** `obit watch Downloads 2w` entierra cada archivo que llega allí dos semanas después. Una subcarpeta caducada solo crea una propuesta y se entierra cuando la apruebas; la política también necesita tu aprobación.

## Instalación

Windows 10 / 11, macOS y Linux (x64 y ARM64). Envía esta frase al agente que uses: instalará FileTomb, se conectará a sí mismo y se detendrá cuando la decisión sea tuya.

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
| Instalación | Scoop (`obituary`), WinGet (`winget install woodfishhhh.FileTomb`), el script `install.ps1` | Homebrew (`woodfishhhh/tap/obituary`), el script `install.sh` | el script `install.sh` |
| Comprobación de caducidad | proceso residente en la bandeja, Programador de tareas como respaldo | agente launchd de usuario | temporizador `systemd --user`; crontab de usuario sin systemd |
| CLI, cementerio y resurrección, registro automático opcional, guardia de eliminación, integración con agentes (hooks, Skill, MCP), contenedores Docker / Podman / nerdctl, políticas de carpetas | sí | sí | sí |
| Bandeja, ventana pequeña, menús contextuales, fechas de entierro en el Explorador, accesos del menú Inicio y del escritorio | sí (menú de primer nivel en Win11 con Modo desarrollador, sin UAC; respaldo clásico) | Ventana y bandeja en macOS mediante DMG universal · Finder: Acciones rápidas, Etiquetas de fecha | Ventana y bandeja en Ubuntu 24.04 amd64 (deb) · Nautilus: Scripts · Dolphin: menú, Etiquetas de fecha |
| Modo Papelera de reciclaje | sí | solo cementerio | sí |

Con la supervisión de escritorio activada, el proceso de la bandeja atiende los vencimientos y una tarea independiente comprueba los pendientes cada hora. Las ediciones sin bandeja mantienen el intervalo de cinco minutos.

Para instalar manualmente, actualizar y desinstalar, consulta la [guía de instalación](docs/install.en.md).

## Cambiar el idioma

FileTomb admite actualmente English y chino simplificado. La CLI, la bandeja, la ventana pequeña y el menú del Explorador comparten una sola configuración.

- Cambio temporal: establece OBIT_LANG=en o OBIT_LANG=zh-CN antes de ejecutar un comando.
- Guardar la opción: ejecuta obit config --language en, obit config --language zh-CN u obit config --language auto.
- Selección automática: elimina OBIT_LANG y deja ui.language = auto; FileTomb revisa la configuración, LC_ALL, LC_MESSAGES, LANG y el idioma de la interfaz del sistema.
- Alcance: la salida de la CLI para personas, la bandeja, la ventana pequeña y el menú del Explorador siguen este idioma. El texto de protocolo de Hook y MCP permanece en inglés y estable.

## Inicio rápido

Comandos habituales (sustituye `<id>` por el número del recibo de `obit add` o `obit bury`, o por el número de `obit list` / `obit graveyard`):

```powershell
obit add debug.log 2h                       # bury it in 2 hours (alias: mark)
obit add output\shots 1d12h                 # folders work too
obit add report.zip --at "2026-12-01 18:00" # at a given moment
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
