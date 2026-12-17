# Команды

Вместо `<id>` подставьте номер из ответа `obit add` или `obit bury` либо найдите его в списке `obit list` или `obit graveyard`. Единицы времени `s`, `m`, `h`, `d` и `w` можно сочетать, например `1d12h`.

## Срок жизни

```powershell
obit add debug.log 2h                       # bury it in 2 hours (alias: mark)
obit add output\shots 1d12h                 # folders work too
obit add report.zip --at "2026-12-01 18:00" # at a given moment
obit list                                   # what is left and for how long
obit extend <id> 1d                         # one more day
obit spare <id>                             # stop tracking, keep the file (alias: cancel)
obit reap                                   # bury everything that is due now (alias: sweep; --dry-run previews)
```

## Кладбище

```powershell
obit bury old-build                         # bury right away
obit graveyard                              # what is in the graveyard and when it will be purged (--here: this folder only)
obit resurrect <id>                         # put it back; if the name is taken, it comes back renamed, never overwriting
obit resurrect --last                       # undo the last deletion: everything one obit bury / obit rm buried comes back
obit purge                                  # purge what is past retention (--all for everything, after confirming; --dry-run previews)
obit purge <id>                             # purge this grave now (permanent; asks first, --yes outside a terminal)
```

В `resurrect` и `purge` число без пути (`5` или `#5`) всегда означает ID. Если такой ID не найден, команда вернёт ошибку и не станет искать файл с таким именем. Для файла с числовым именем укажите `./5` или абсолютный путь.

## Обёртки для команд удаления

```powershell
obit rm -rf build            # rm's common options; every path is buried
obit rmdir empty-dir
obit git-clean -fdx
obit remove-item .\build     # one literal path only
```

## Правила и предложения

```powershell
obit rules                       # the rules in effect here
obit rules check debug.log out/  # preview what would be registered and by which rule
obit rules apply debug.log       # register by rule
obit trust                       # trust this project's .obitrules (--yes when non-interactive)
obit proposals                   # proposals waiting for you, and what was registered without asking
obit approve 3                   # approve
obit reject 3                    # reject
$dir = obit mktemp 1d            # a temporary folder that buries itself
```

## Правила для папок, Docker и Podman

```powershell
obit watch C:\Users\you\Downloads 2w
obit watch C:\Users\you\Downloads 2w --ignore-dir "archive/**" --apply-existing
obit watch --list
obit watch --remove C:\Users\you\Downloads
obit docker add web-1 3d
obit docker list
obit podman add web-1 3d
obit podman list
obit nerdctl add web-1 3d
obit nerdctl list
```

Команда `obit mark --docker-volume cache 3d` (вместо `mark` можно написать `add`) назначает тому `cache` срок в три дня. Чтобы похоронить его сразу, выполните `obit bury --docker-volume -- cache`. Поддержка Podman охватывает только автономные контейнеры вне Pod и не трогает Pod, образы и тома. [Контейнеры Docker и Podman и тома](./docker)

## Интеграция и фоновая работа

```powershell
obit init                       # Claude Code hooks and Skill, context menu, Start menu and desktop shortcuts; the tray starts at login
obit init -g --agent codex      # Codex
obit init -g --guard-rm         # delete guard
obit init -g --mcp              # add the MCP server
obit init --no-context-menu --no-shortcuts --no-skill   # skip the context menu, shortcuts or Skill
obit init -g --uninstall --no-context-menu   # on uninstall keep the context menu and remove the rest; --no-shortcuts and --no-skill work the same way
obit init -g --show             # what is installed
obit daemon enable              # tray at login plus the fallback scheduled task
obit daemon status
obit daemon disable
```

Когда в настольной версии включён надзор, процесс в трее обрабатывает записи по истечении срока, а отдельное задание проверяет их раз в час. Если для этого каталога данных надзор за процессом в трее не включён, задание запускается каждые пять минут.

## Запросы и проверки

```powershell
obit doctor              # health check: short summary, full HTML report (--open, --verbose, --json)
obit stats               # eulogy: how much was buried, space freed, resurrections (alias: eulogy)
obit log                 # the full record of everything done
obit config              # show the configuration; --create writes a commented default
obit config telemetry off # disable usage reporting and clear the local installation ID; update checks are separate
obit hook audit          # with OBIT_HOOK_AUDIT=1: what each hook received and did
obit uninstall           # remove everything FileTomb set up (try --dry-run first)
```

Команды, возвращающие состояние или результат операции (`list`, `graveyard`, `proposals`, `stats`, `mark`, `bury`, `resurrect` и другие), поддерживают `--json` для скриптов и агентов. Обёртки для удаления, например `obit rm`, сохраняют формат вывода исходной команды и не поддерживают `--json`.

## Переменные окружения

| Переменная | Эффект |
|---|---|
| `OBIT_DISABLED=1` | Временно отключить хуки |
| `OBIT_TELEMETRY=0`, `DO_NOT_TRACK=1` | Отключить отправку статистики для этого процесса; в CI статистика не отправляется |
| `OBIT_GUARD_RM=0` | Временно отключить защиту удаления |
| `OBIT_HOOK_AUDIT=1` | Записывать, что получил и сделал каждый хук |
| `OBIT_TRUST_PROJECT_RULES=1` | доверять `.obitrules` проекта в CI |
| `OBIT_HOME`, `OBIT_CONFIG_DIR`, `OBIT_USER_HOME` | Изменить расположение каталогов данных, конфигурации и домашнего каталога пользователя |



## Совместимые параметры оболочек удаления

- git-clean принимает параметры Git clean -d, -f, -n, -q, -x, -X, -e pattern, --exclude pattern и --, а также --dry-run, --force и --quiet.
- rm принимает -r, -R, -f, -d, -v, --recursive, --force, --dir, --verbose, --preserve-root и -- с путями.
- rmdir принимает только -v или --verbose и пути; rmdir -p отклоняется.
- Windows remove-item принимает только -Recurse, -Force, -Path или -LiteralPath и ровно один буквальный путь. Для масок в Bash используйте obit rm.

<!-- generated-command-reference:start -->
## Справочник параметров

### `obit`

FileTomb (文件墓碑) — корзина для ИИ-агентов: задаёт файлам срок жизни; когда он истекает, файлы хоронят на кладбище, откуда их можно воскресить

Использование: `obit [command]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по obit |
| `--version` | `-v` | `false` | Версия obit |

### `obit add`

Задать путям срок жизни (повторная регистрация отслеживаемого пути сбрасывает срок его истечения)

Псевдонимы: `add`, `mark`
Использование: `obit add <path>... <duration> | add <path>... --at <time> [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--at` | нет | `""` | Задать местное время истечения срока: "2006-01-02 15:04", "2006-01-02" или "15:04" |
| `--docker-volume` | нет | `false` | Считать аргументы именами томов Docker |
| `--force` | нет | `false` | Разрешить папки, содержащие репозиторий .git |
| `--help` | `-h` | `false` | Справка по add |
| `--json` | нет | `false` | Вывести JSON |
| `--no-daemon` | нет | `false` | Не запускать фоновый процесс |
| `--note` | нет | `""` | Произвольная заметка, которая показывается в списке |

Примеры:

```text
obit add debug.log 2h
obit add output\shots 1d12h
obit add report.zip --at "2026-12-01 18:00"
```

### `obit approve`

Одобрить предложения: зарегистрировать то, что в них перечислено

Использование: `obit approve <proposal id>... [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по approve |
| `--json` | нет | `false` | Вывести JSON |

### `obit bury`

Переместить пути на кладбище сейчас (восстановление — obit resurrect)

Использование: `obit bury <path>... [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--docker-volume` | нет | `false` | Считать аргументы именами томов Docker |
| `--force` | нет | `false` | Разрешить папки, содержащие репозиторий .git |
| `--help` | `-h` | `false` | Справка по bury |
| `--json` | нет | `false` | Вывести JSON |
| `--note` | нет | `""` | Произвольная заметка, которая хранится вместе с захоронением |

### `obit cancel`

Пощадить пути или ID контейнеров: прекратить их отслеживание и оставить объекты как есть

Псевдонимы: `cancel`, `spare`
Использование: `obit cancel <id|path>... [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по cancel |
| `--json` | нет | `false` | Вывести JSON |

### `obit completion`

Создать скрипт автодополнения obit для указанной оболочки.

Использование: `obit completion [command]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по completion |

### `obit completion bash`

Создать скрипт автодополнения для оболочки bash.

Использование: `obit completion bash`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по bash |
| `--no-descriptions` | нет | `false` | Отключить описания в автодополнении |

### `obit completion fish`

Создать скрипт автодополнения для оболочки fish.

Использование: `obit completion fish [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по fish |
| `--no-descriptions` | нет | `false` | Отключить описания в автодополнении |

### `obit completion powershell`

Создать скрипт автодополнения для powershell.

Использование: `obit completion powershell [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по powershell |
| `--no-descriptions` | нет | `false` | Отключить описания в автодополнении |

### `obit completion zsh`

Создать скрипт автодополнения для оболочки zsh.

Использование: `obit completion zsh [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по zsh |
| `--no-descriptions` | нет | `false` | Отключить описания в автодополнении |

### `obit config`

Показать файл конфигурации и действующие настройки (--create записывает значения по умолчанию)

Использование: `obit config [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--create` | нет | `false` | Записать файл конфигурации со значениями по умолчанию |
| `--dry-run` | нет | `false` | Показать предпросмотр изменений и удаления для --max-size без изменения файлов |
| `--help` | `-h` | `false` | Справка по config |
| `--language` | нет | `""` | Задать язык: auto, en, zh-CN, zh-TW или ja |
| `--max-size` | нет | `""` | Задать лимит объёма кладбища (например, 5GB, 500MB, 0 или unlimited для отключения) |
| `--size-unit` | нет | `""` | Задать единицу отображения размера файлов: mb (десятичная, 1000) или mib (двоичная, 1024) |
| `--yes` | нет | `false` | Применить меньший --max-size и навсегда удалить самые старые могилы без подтверждения (агентам: сначала спросите пользователя) |

### `obit config telemetry`

Статистика использования: случайный ID установки, версия, ОС, архитектура, язык интерфейса и канал установки помогают оценивать число установок и использование версий. Файлы, пути и команды не отправляются; IP-адреса и User-Agent не сохраняются. Отключается командой obit config telemetry off или переменной OBIT_TELEMETRY=0.

Использование: `obit config telemetry on|off [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по telemetry |

### `obit daemon`

Управлять фоновым процессом (obitd)

Использование: `obit daemon [command]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по daemon |

### `obit daemon disable`

Удалить задание планировщика и постоянно работающий фоновый процесс

Использование: `obit daemon disable [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--dry-run` | нет | `false` | Только вывести изменения |
| `--help` | `-h` | `false` | Справка по disable |

### `obit daemon enable`

Включить задачу пользователя (раз в час при включённом надзоре за процессом в трее, иначе каждые 5 минут), а в Windows также запуск значка при входе

Использование: `obit daemon enable [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--dry-run` | нет | `false` | Только вывести изменения |
| `--help` | `-h` | `false` | Справка по enable |
| `--resident` | нет | `false` | Включить значок в области уведомлений, не меняя резервное задание планировщика |

### `obit daemon start`

Запустить фоновый процесс сейчас

Использование: `obit daemon start [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по start |

### `obit daemon status`

Показать состояние фонового процесса и время ближайшего истечения срока

Использование: `obit daemon status [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по status |
| `--json` | нет | `false` | Вывести JSON |

### `obit daemon stop`

Остановить фоновый процесс

Использование: `obit daemon stop [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по stop |

### `obit docker`

Отслеживать контейнеры Docker по неизменяемому полному ID и времени создания. По истечении срока контейнер останавливается, а его слой для записи сохраняется. Воскрешение запускает контейнер. Когда пройдёт [graveyard] retention_days, окончательное удаление убирает остановленные контейнеры, не трогая тома; в режиме корзины то же самое. Образы, тома и сети сохраняются.

Использование: `obit docker [command]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по docker |

### `obit docker add`

Зарегистрировать один контейнер Docker; по истечении срока он останавливается

Использование: `obit docker add <container name|ID> <lifespan> [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по add |
| `--json` | нет | `false` | Вывести JSON |

### `obit docker list`

Показать список зарегистрированных контейнеров Docker

Использование: `obit docker list [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по list |
| `--json` | нет | `false` | Вывести JSON |

### `obit doctor`

Проверить установку, интеграции и данные; записывает только собственный отчёт

Использование: `obit doctor [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по doctor |
| `--json` | нет | `false` | Вывести JSON |
| `--open` | нет | `false` | Открыть полный HTML-отчёт в браузере по умолчанию |
| `--verbose` | нет | `false` | Вывести все проверки полным текстом, с подробностями о возможностях агентов |

### `obit extend`

Продлить: сдвинуть сроки истечения вперёд (если срок уже вышел, отсчёт идёт от текущего момента)

Использование: `obit extend <id|path>... <duration> [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по extend |
| `--json` | нет | `false` | Вывести JSON |

Примеры:

```text
obit extend 3 1d
obit extend debug.log 30m
```

### `obit git-clean`

Похоронить пути, выбранные пробным запуском git clean

Использование: `obit git-clean [options] [--] [pathspec]... [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по git-clean |

### `obit graveyard`

Показать, что лежит на кладбище и ещё может быть воскрешено

Псевдонимы: `graveyard`, `graves`
Использование: `obit graveyard [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по graveyard |
| `--here` | нет | `false` | Показать только исходные пути в текущем каталоге и его подкаталогах |
| `--json` | нет | `false` | Вывести JSON |

### `obit help`

Показать справку по любой команде приложения.

Использование: `obit help [command] [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по help |

### `obit hook`

Точки входа хуков агентов (их вызывает агент, а не человек)

Использование: `obit hook [command]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по hook |

### `obit hook antigravity`

Обработать одно событие хука antigravity из stdin; при ошибке действие разрешается

Использование: `obit hook antigravity [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по antigravity |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook audit`

Показать журналы аудита хуков и защиты удаления

Использование: `obit hook audit [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по audit |
| `--lines` | `-n` | `40` | Число строк для каждого источника |

### `obit hook claude`

Обработать одно событие хука claude из stdin; при ошибке действие разрешается

Использование: `obit hook claude [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по claude |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook cline`

Обработать одно событие хука cline из stdin; при ошибке действие разрешается

Использование: `obit hook cline [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по cline |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook codebuddy`

Обработать одно событие хука codebuddy из stdin; при ошибке действие разрешается

Использование: `obit hook codebuddy [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по codebuddy |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook codebuddy-ide`

Обработать одно событие хука codebuddy-ide из stdin; при ошибке действие разрешается

Использование: `obit hook codebuddy-ide [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по codebuddy-ide |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook codex`

Обработать одно событие хука codex из stdin; при ошибке действие разрешается

Использование: `obit hook codex [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по codex |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook copilot`

Обработать одно событие хука copilot из stdin; при ошибке действие разрешается

Использование: `obit hook copilot [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по copilot |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook cursor`

Обработать одно событие хука cursor из stdin; при ошибке действие разрешается

Использование: `obit hook cursor [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по cursor |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook deepseek-harness`

Обработать одно событие хука deepseek-harness из stdin; при ошибке действие разрешается

Использование: `obit hook deepseek-harness [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по deepseek-harness |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook droid`

Обработать одно событие хука droid из stdin; при ошибке действие разрешается

Использование: `obit hook droid [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по droid |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook gemini`

Обработать одно событие хука gemini из stdin; при ошибке действие разрешается

Использование: `obit hook gemini [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по gemini |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook hermes`

Обработать одно событие хука hermes из stdin; при ошибке действие разрешается

Использование: `obit hook hermes [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по hermes |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook kilocode`

Обработать одно событие хука kilocode из stdin; при ошибке действие разрешается

Использование: `obit hook kilocode [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по kilocode |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook kimi`

Обработать одно событие хука kimi из stdin; при ошибке действие разрешается

Использование: `obit hook kimi [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по kimi |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook lingma`

Обработать одно событие хука lingma из stdin; при ошибке действие разрешается

Использование: `obit hook lingma [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по lingma |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook minimax-code`

Обработать одно событие хука minimax-code из stdin; при ошибке действие разрешается

Использование: `obit hook minimax-code [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по minimax-code |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook omp`

Обработать одно событие хука omp из stdin; при ошибке действие разрешается

Использование: `obit hook omp [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по omp |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook openclaw`

Обработать одно событие хука openclaw из stdin; при ошибке действие разрешается

Использование: `obit hook openclaw [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по openclaw |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook opencode`

Обработать одно событие хука opencode из stdin; при ошибке действие разрешается

Использование: `obit hook opencode [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по opencode |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook pi`

Обработать одно событие хука pi из stdin; при ошибке действие разрешается

Использование: `obit hook pi [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по pi |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook qoder`

Обработать одно событие хука qoder из stdin; при ошибке действие разрешается

Использование: `obit hook qoder [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по qoder |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook qoder-cn`

Обработать одно событие хука qoder-cn из stdin; при ошибке действие разрешается

Использование: `obit hook qoder-cn [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по qoder-cn |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook trae`

Обработать одно событие хука trae из stdin; при ошибке действие разрешается

Использование: `obit hook trae [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по trae |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook trae-cn`

Обработать одно событие хука trae-cn из stdin; при ошибке действие разрешается

Использование: `obit hook trae-cn [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по trae-cn |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook vibe`

Обработать одно событие хука vibe из stdin; при ошибке действие разрешается

Использование: `obit hook vibe [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по vibe |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook zcode`

Обработать одно событие хука zcode из stdin; при ошибке действие разрешается

Использование: `obit hook zcode [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--event` | нет | `""` | Имя события хоста, если его нет в payload |
| `--help` | `-h` | `false` | Справка по zcode |
| `--notice-only` | нет | `false` | Передавать только рекомендательный контекст, без защиты удаления |

### `obit hook finish`

Вычислить файлы, оставшиеся после сеанса (запускается хуками в фоне)

Использование: `obit hook finish [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по finish |
| `--project` | нет | `""` | Корень проекта |
| `--session` | нет | `""` | ID сеанса агента |

### `obit init`

Установить (или удалить с помощью --uninstall) хуки и инструкции FileTomb для агента

Использование: `obit init [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--agent` | нет | `[claude]` | Агенты для интеграции (параметр можно повторять или перечислить через запятую; по умолчанию: claude) |
| `--context-menu` | нет | `false` | Установить контекстные меню файлового менеджера (по умолчанию) |
| `--dry-run` | нет | `false` | Только вывести изменения |
| `--format` | нет | `"text"` | Формат вывода для --show: text или markdown (поддержка агентов) |
| `--global` | `-g` | `false` | Для всего пользователя, а не только для этого проекта |
| `--guard-rm` | нет | `false` | Отклонять поддерживаемые команды удаления и предлагать вместо них восстанавливаемые команды obit |
| `--help` | `-h` | `false` | Справка по init |
| `--mcp` | нет | `false` | Зарегистрировать MCP-сервер FileTomb для stdio |
| `--no-context-menu` | нет | `false` | Пропустить контекстные меню файлового менеджера |
| `--no-shortcuts` | нет | `false` | Не создавать ярлыки в меню «Пуск» и на рабочем столе |
| `--no-skill` | нет | `false` | Оставить Agent Skill для FileTomb без изменений |
| `--show` | нет | `false` | Показать, что установлено |
| `--skill` | нет | `false` | Установить Agent Skill для FileTomb (включено по умолчанию) |
| `--uninstall` | нет | `false` | Удалить то, что добавил FileTomb |
| `--verbose` | нет | `false` | Вместе с --show: перечислить возможности каждого агента подробно |
| `--yes` | нет | `false` | Применить без вопросов |

Примеры:

```text
obit init -g  # Claude Code, для всех проектов (~/.claude)
obit init  # Claude Code, только для этого проекта (.claude/)
obit init -g --agent codex  # Codex (~/.codex/hooks.json + AGENTS.md)
obit init -g --uninstall  # Удалить только то, что добавил FileTomb
obit init -g --show  # Что установлено
obit init --show --format markdown > docs/agents.md
```

### `obit list`

Показать отслеживаемые пути и контейнеры Docker, сначала с ближайшим сроком истечения

Псевдонимы: `list`, `ls`
Использование: `obit list [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по list |
| `--json` | нет | `false` | Вывести JSON |

### `obit log`

Показать журнал аудита всего, что сделал FileTomb

Использование: `obit log [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по log |
| `--json` | нет | `false` | Вывести JSON |
| `--lines` | `-n` | `20` | Число событий |

### `obit mcp`

Предоставлять инструменты FileTomb по MCP через stdio

Использование: `obit mcp [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по mcp |

### `obit mktemp`

Создать временный каталог, который сам будет похоронен, и вывести его путь

Использование: `obit mktemp <lifespan> [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по mktemp |
| `--json` | нет | `false` | Вывести JSON |
| `--name` | нет | `"tmp"` | Префикс имени каталога |
| `--session` | нет | `""` | Сеанс агента, которому принадлежит каталог |

Примеры:

```text
dir=$(obit mktemp 1d)
obit mktemp 2h --name screenshots
```

### `obit nerdctl`

Отслеживать автономные контейнеры nerdctl (containerd / Rancher Desktop, вне Compose и Kubernetes) по неизменяемому полному ID, пространству имён и времени создания. По истечении срока контейнер останавливается, а его слой для записи сохраняется. Воскрешение запускает контейнер. Когда пройдёт [graveyard] retention_days, окончательное удаление убирает остановленные контейнеры, не трогая тома и образы. Контейнеры Kubernetes (k8s.io), Compose, сервисные и с --rm отклоняются.

Использование: `obit nerdctl [command]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по nerdctl |

### `obit nerdctl add`

Зарегистрировать один автономный контейнер nerdctl; по истечении срока он останавливается

Использование: `obit nerdctl add <container name|ID> <lifespan> [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по add |
| `--json` | нет | `false` | Вывести JSON |

### `obit nerdctl list`

Показать список зарегистрированных автономных контейнеров nerdctl

Использование: `obit nerdctl list [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по list |
| `--json` | нет | `false` | Вывести JSON |

### `obit podman`

Отслеживать автономные контейнеры Podman (вне Pod) по неизменяемому полному ID и времени создания. По истечении срока контейнер останавливается, а его слой для записи сохраняется. Воскрешение запускает контейнер. Когда пройдёт [graveyard] retention_days, окончательное удаление убирает остановленные контейнеры, не трогая тома и образы. Участники Pod и контейнеры с --rm отклоняются.

Использование: `obit podman [command]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по podman |

### `obit podman add`

Зарегистрировать один автономный контейнер Podman; по истечении срока он останавливается

Использование: `obit podman add <container name|ID> <lifespan> [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по add |
| `--json` | нет | `false` | Вывести JSON |

### `obit podman list`

Показать список зарегистрированных автономных контейнеров Podman

Использование: `obit podman list [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по list |
| `--json` | нет | `false` | Вывести JSON |

### `obit proposals`

Регистрации, ожидающие одобрения, и те, что выполнены без вопросов

Использование: `obit proposals [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по proposals |
| `--json` | нет | `false` | Вывести JSON |

### `obit purge`

Удалить выбранные или с истёкшим сроком хранения захоронения файлов. --all и явно указанные ссылки пропускают срок хранения, поэтому сначала запрашивают подтверждение; вне терминала требуют --yes. Для контейнеров Docker должен пройти срок [graveyard] retention_days, в том числе с --all или явно указанным ID; работающие контейнеры считаются воскрешёнными. При удалении контейнеров Docker тома сохраняются, а принудительное удаление не применяется. В режиме корзины контейнеры обрабатываются так же.

Псевдонимы: `purge`, `cremate`
Использование: `obit purge [id|original path]... [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--all` | нет | `false` | Удалить навсегда все захоронения, а не только те, у которых истёк срок хранения |
| `--dry-run` | нет | `false` | Только показать, что произойдёт |
| `--help` | `-h` | `false` | Справка по purge |
| `--json` | нет | `false` | Вывести JSON |
| `--yes` | нет | `false` | Удалить навсегда --all или выбранные захоронения без вопросов (агентам: сначала спросить пользователя) |

### `obit reject`

Отклонить предложения

Использование: `obit reject <proposal id>... [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по reject |
| `--json` | нет | `false` | Вывести JSON |

### `obit remove-item`

Похоронить элементы файловой системы, используя ограниченный набор параметров PowerShell.

Использование: `obit remove-item [-Recurse] [-Force] [-Path|-LiteralPath] <path> [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по remove-item |

### `obit resurrect`

Восстановить файлы без перезаписи; запустить по ID похороненные контейнеры Docker

Псевдонимы: `resurrect`, `raise`
Использование: `obit resurrect <id|original path>... | --last [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по resurrect |
| `--json` | нет | `false` | Вывести JSON |
| `--last` | нет | `false` | Восстановить последнюю пачку удалений в текущем сеансе или Git-проекте |

### `obit rm`

Переместить пути на кладбище сейчас (восстановление — obit resurrect)

Использование: `obit rm [options] <path>... [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по rm |

### `obit rmdir`

Переместить пути на кладбище сейчас (восстановление — obit resurrect)

Использование: `obit rmdir [options] <path>... [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по rmdir |

### `obit rules`

Показать действующие здесь правила: встроенные плюс .obitrules проекта, когда ему доверяют

Использование: `obit rules [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по rules |
| `--json` | нет | `false` | Вывести JSON |

### `obit rules apply`

Зарегистрировать пути по правилам (файлы, отслеживаемые Git, никогда не регистрируются)

Использование: `obit rules apply <path>... [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по apply |
| `--json` | нет | `false` | Вывести JSON |
| `--session` | нет | `""` | Сеанс агента, из которого пришли пути |

### `obit rules check`

Показать, что правила зарегистрировали бы для путей (ничего не меняет)

Использование: `obit rules check <path>... [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по check |
| `--json` | нет | `false` | Вывести JSON |
| `--session` | нет | `""` | Сеанс агента, из которого пришли пути |

### `obit stats`

Что сделал FileTomb: отслеживание, захоронения, освобождённое место, воскрешения

Псевдонимы: `stats`, `eulogy`
Использование: `obit stats [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по stats |
| `--json` | нет | `false` | Вывести JSON |

### `obit sweep`

Собрать сейчас: похоронить всё, срок чего истёк, не дожидаясь фонового процесса

Псевдонимы: `sweep`, `reap`
Использование: `obit sweep [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--dry-run` | нет | `false` | Только показать, что произойдёт |
| `--help` | `-h` | `false` | Справка по sweep |
| `--json` | нет | `false` | Вывести JSON |

### `obit trust`

Проверить .obitrules проекта и довериться ему (после правки нужна новая проверка)

Использование: `obit trust [rules file] [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по trust |
| `--yes` | нет | `false` | Довериться без вопросов (только после проверки правил) |

### `obit uninstall`

Удалить интеграции и фоновые службы FileTomb; данные по умолчанию остаются

Использование: `obit uninstall [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--dry-run` | нет | `false` | Только вывести план удаления; не менять файлы и службы |
| `--help` | `-h` | `false` | Справка по uninstall |
| `--purge-data` | нет | `false` | Удалить навсегда перечисленные могилы и убрать данные, принадлежащие FileTomb; неизвестные файлы оставить |
| `--yes` | нет | `false` | Подтвердить план (а удаление данных — только если указан и --purge-data) |

### `obit untrust`

Больше не применять .obitrules проекта

Использование: `obit untrust [rules file] [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--help` | `-h` | `false` | Справка по untrust |

### `obit update`

Проверить или установить стабильное обновление

Использование: `obit update [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--apply` | нет | `false` | Скачать, проверить и установить кэшированную более новую стабильную версию (при ручной установке заменяются только собственные программы FileTomb) |
| `--check` | нет | `false` | Проверить GitHub сейчас, в том числе при отключённой автоматической проверке |
| `--help` | `-h` | `false` | Справка по update |
| `--relaunch-gui` | нет | `false` | Снова открыть небольшое окно после обновления (десктопное приложение для Windows и macOS) |
| `--wait-pid` | нет | `0` | Перед обновлением дождаться завершения этого процесса (десктопное приложение для Windows и macOS) |

### `obit watch`

Задать каждому элементу верхнего уровня в папке собственный срок жизни

Использование: `obit watch <directory> <lifespan> | watch --list | watch --remove <directory> [flags]`

| Параметр | Кратко | По умолчанию | Описание |
| --- | --- | --- | --- |
| `--age` | нет | `"first-seen"` | Основа возраста: first-seen или modified (требует одобрения) |
| `--apply-existing` | нет | `false` | Также пересчитать существующие активные элементы по этому правилу папки (вступит в силу после одобрения; вручную изменённые сроки сохраняются) |
| `--clean-empty-dirs` | нет | `false` | Предлагать захоронение конечных пустых подпапок, остававшихся пустыми весь срок жизни (только в режиме recursive; защищает desktop.ini) |
| `--clear-exclusion` | нет | `0` | Явно снять исключение с этим ID (вместе с --policy) |
| `--help` | `-h` | `false` | Справка по watch |
| `--ignore-dir` | нет | `` | Защитить указанные подпапки от очистки (можно повторять флаг или перечислять через запятую, синтаксис .gitignore, напр. deps,android/ndk/deps,**/vendor) |
| `--ignore-ext` | нет | `` | Защитить указанные расширения от очистки (можно повторять флаг или перечислять через запятую, напр. .pdf,.docx) |
| `--json` | нет | `false` | Вывести JSON |
| `--list` | нет | `false` | Показать список правил для папок |
| `--max-depth` | нет | `0` | Максимальная глубина папок для рекурсивных правил (1-8, по умолчанию 8) |
| `--max-items` | нет | `0` | Максимум активных отслеживаемых элементов для рекурсивных правил (1-1000, по умолчанию 500; скользящее окно по старейшему времени изменения) |
| `--max-size` | нет | `""` | Пропускать файлы больше этого размера; пока активен фильтр по размеру, каталоги также пропускаются (напр. 500MB, 2GB; 0 сбрасывает) |
| `--min-size` | нет | `""` | Пропускать файлы меньше этого размера; пока активен фильтр по размеру, каталоги также пропускаются (напр. 10MB, 500KB; 0 сбрасывает) |
| `--no-daemon` | нет | `false` | Не запускать фоновый процесс |
| `--only-ext` | нет | `` | Очищать только указанные расширения; каталоги пропускаются (напр. .exe,.msi,.zip) |
| `--policy` | нет | `0` | ID правила, исключение которого нужно снять |
| `--remove` | нет | `""` | Удалить правило и отменить зарегистрированные им сроки жизни |
| `--remove-id` | нет | `0` | Удалить правило для папки по ID, в том числе для отсутствующих путей |
| `--scope` | нет | `""` | Область сканирования: top-level (по умолчанию) или recursive (управляет только вложенными файлами; отключает метки Проводника/Finder) |

<!-- generated-command-reference:end -->
