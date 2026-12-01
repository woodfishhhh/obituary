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
    <strong>FileTomb — Корзина и страж срока жизни файлов для ИИ-агентов разработки</strong><br>
    То, что оставляет ваш ИИ, исчезает само после истечения срока; удалённое вашим ИИ можно вернуть в течение семи дней.<br>
    <sub>FileTomb (ранее Obituary) — команда CLI остаётся <code>obit</code>, 100% совместимость с 1.x · <a href="https://filetomb.woodfish.site">filetomb.woodfish.site</a></sub>
  </p>
  <p>
    <a href="#зачем-нужен-filetomb">Зачем нужен FileTomb</a> ·
    <a href="#установка">Установка</a> ·
    <a href="#быстрый-старт">Быстрый старт</a> ·
    <a href="docs/usage.en.md">Руководство пользователя</a> ·
    <a href="docs/README.md">Документация</a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/demo/demo-en-dark.gif">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/demo/demo-en-light.gif">
    <img alt="Демонстрация FileTomb: rm -rf build агента останавливается защитой удаления, obit rm -rf build вместо этого хоронит его, а obit resurrect --last возвращает всё обратно" src="docs/assets/demo/demo-en-light.gif" width="100%">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/i18n/ru/lifecycle-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/i18n/ru/lifecycle-light.svg">
    <img alt="Жизненный цикл FileTomb: зарегистрировать (obit add debug.log 2h или через контекстное меню) → истечь (obit list показывает оставшееся; до этого доступны obit extend и obit spare) → похоронить на кладбище (obit graveyard, по умолчанию хранится семь дней) → воскресить (obit resurrect 3, вернуть на место без перезаписи) или удалить навсегда после хранения (obit purge)" src="docs/assets/readme/i18n/ru/lifecycle-light.svg" width="100%">
  </picture>
</p>

FileTomb — это корзина и страж срока жизни файлов для ИИ-агентов разработки: агент и вы решаете, что туда попадает. Агент назначает срок жизни написанным им скриптам отладки, журналам и снимкам экрана, а вы добавляете свои файлы через контекстное меню; всё добавленное при истечении срока отправляется на кладбище и семь дней восстанавливается как было. Никому не нужно помнить об уборке, а `rm -rf` агента больше не уничтожает ничего навсегда. Внутреннее устройство описано в [docs/architecture.md](docs/architecture.md) (на китайском).

## Зачем нужен FileTomb

FileTomb появился потому, что агенты заставили нас его написать. Как только заработала версия 0.0.1, мы установили её на свои компьютеры; все последующие версии агенты писали в наблюдаемых ими репозиториях.

- **Агенты создают беспорядок быстрее, чем люди его убирают.** Если чередовать Claude Code, Codex, DeepSeek и WorkBuddy, проект быстро заполняется скриптами отладки, журналами, снимками и `test-results/`. Никто не знает, что ещё нужно, поэтому никто не решается удалять. FileTomb оставляет решение тому, кто знает лучше: агент назначает своим скриптам и журналам срок с помощью `obit mark`, а вы добавляете свои файлы через контекстное меню. После добавления они будут похоронены по сроку, и помнить об уборке не нужно.
- **Не уверены, что это ещё нужно? Похороните.** `obit bury` перемещает объект на кладбище, где семь дней его можно восстановить как было, прежде чем он будет удалён окончательно. Если агент обратится к нему в эти семь дней, FileTomb сразу сообщит, что объект на кладбище, и назовёт номер; `obit resurrect` вернёт его. В остальное время FileTomb не мешает работе.
- **Страшно от одного `rm -rf`.** Агент, стирающий домашний каталог или целый диск, уже не гипотетическая опасность. При включённой защите удаления `rm -rf`, `git clean` и `Remove-Item` останавливаются и заменяются эквивалентной командой `obit`. Объекты попадают на кладбище, а не исчезают. Обходы вроде `find -delete` и `xargs rm`, а также разрушительные `wsl --unregister` и команды удаления данных Podman / Docker / Compose тоже останавливаются.
- **Страшно, что команда изменится по дороге.** Между задуманной агентом командой и выполненной стоят кавычки и экранирование shell, а иногда прокси, переписывающий команды. Потеря одного символа превращает `rm -rf "$OUT"/` в `rm -rf /`. Поэтому перед действием `obit rm` проверяет настоящий путь на диске, отказывает для корней дисков, системных каталогов и самого профиля пользователя, а остальное хоронит с возможностью восстановления. В Windows Codex использует дополнительный shell, поэтому удаления внутри backtick или shell-подстановки останавливаются даже в кавычках.

## Что делает FileTomb

- **Назначайте срок жизни файлам и папкам.** `obit add debug.log 2h` похоронит объект по истечении времени. Укажите момент через `--at`, продлите срок через `extend` или пощадите объект через `spare`.
- **Агент сам решает, что добавить.** `obit init` добавляет FileTomb в инструкции агента (`OBIT.md`, Agent Skill и MCP необязательны). Агент назначает срок своим скриптам, журналам и снимкам через `obit mark`, получает временное пространство через `obit mktemp`, хоронит сомнительное через `obit bury` и регистрирует оставленные при редактировании файлы `*.bak`.
- **Вы добавляете свои файлы.** Нажмите правой кнопкой на файлы или папки в Проводнике (в Windows 11 с включённым Режимом разработчика — меню **FileTomb** верхнего уровня без прав администратора), в «Быстрых действиях» Finder (macOS) или в Nautilus / Dolphin (Linux), чтобы назначить 1, 7 или 30 дней либо похоронить сразу; для папки вроде Downloads можно задать политику.
- **Автоматическая регистрация по желанию.** По умолчанию отключена. После включения в Settings регистрация идёт по правилам (`.playwright-mcp/`, `test-results/`, `*.log`, `*.bak`, `*.orig`, `*~`) и по записям, замеченным hook. Есть ступенчатый, полностью автоматический режим и режим подтверждения всего. Зависимости, результаты сборки и кэши никогда не регистрируются автоматически, а файлы под контролем Git не трогаются. Фоновый процесс выполняет автоматическую регистрацию после записи, поэтому новый файл может появиться в `obit list` с небольшой задержкой.
- **Уборка в конце сессии.** Перед остановкой агента FileTomb перечисляет созданные в этой сессии ещё не классифицированные файлы и просит назначить скриптам, журналам и снимкам срок или похоронить их, сохранив результаты. Не чаще одного раза за сессию.
- **Удалённое агентом можно вернуть.** При включённой защите удаления `rm -rf`, `git clean`, `Remove-Item`, `wsl --unregister` и команды удаления данных Podman / Docker / Compose (`podman volume rm`, `podman system reset`, `docker compose down -v`, `docker rm -v`) останавливаются: удаления файлов получают эквивалент `obit` в кладбище, а команды WSL и Podman сначала предлагают безопасную резервную копию.
- **Сначала похоронить, потом удалить навсегда.** Кладбище по умолчанию хранит всё семь дней; `obit resurrect` возвращает объект на место и не перезаписывает то, что уже находится там. Необязательный лимит `[graveyard] max_size` (`obit config --max-size`) при превышении объёма сначала удаляет самые старые захоронения, а одиночный объект больше лимита остаётся на месте и ждёт вашего решения.
- **Отслеживание по идентичности, а не по имени.** Каждая запись хранит серийный номер тома и 128-битный ID файла, поэтому переименованный или перемещённый файл всё равно находится, а другой файл на старом пути остаётся нетронутым.
- **Claude Code и Codex.** `obit init` регистрирует hook и Agent Skill; MCP-сервер необязателен, а `--uninstall` удаляет только добавленное FileTomb.
- **Живёт в трее, как Everything (Windows).** `obit init` запускает значок при входе в систему. Двойной щелчок по значку в Windows (или Activate на Linux-рабочих столах вроде KDE) сразу открывает небольшое окно; контекстное меню показывает недавние захоронения, позволяет их воскресить, приостановить уборку и открыть настройки. Планировщик заданий Windows остаётся резервом.
- **Небольшое окно (Windows / macOS / Ubuntu 24.04 amd64).** Expiring, Graveyard, For you, Settings и Logs позволяют без командной строки воскрешать файлы, одобрять предложения, выбирать целый день в календаре для пакетных действий и менять настройки. Китайский и английский, восемь вариантов оформления.
- **Контекстное меню и даты захоронения.** В Windows 11 с Режимом разработчика FileTomb регистрирует нативное расширение с меню **FileTomb** верхнего уровня (для выделенных объектов и фона папки, без UAC и с автоматическим удалением дубликатов классического меню); без Режима разработчика используется классическое меню в «Показать дополнительные параметры» со ссылкой на настройки. Также поддерживаются «Быстрые действия» Finder (macOS) и сценарии Nautilus / меню Dolphin (Linux). Даты показываются в Проводнике (обновляются на языке интерфейса) и в виде системных меток в Finder и Dolphin без изменения реального имени файла.
- **Контейнеры Docker, Podman и nerdctl.** Назначайте срок контейнерам через `obit docker add <container> 3d`, `obit podman add <container> 3d` или `obit nerdctl add <container> 3d` (containerd / Rancher Desktop); по истечении они останавливаются (`obit resurrect` запускает снова) и удаляются только после хранения. При автоматической регистрации учитываются и автономные контейнеры, запущенные сессией агента для проекта.
- **Локальные тома Docker.** Команда `obit mark --docker-volume cache 3d` (вместо `mark` можно написать `add`) назначает тому `cache` срок в три дня. Чтобы похоронить его сразу, выполните `obit bury --docker-volume -- cache`. Тома не регистрируются автоматически. FileTomb обрабатывает только тома, которые вы явно зарегистрировали или похоронили, и не удаляет образы и сети.
- **Политики папок.** `obit watch Downloads 2w` хоронит каждый попавший туда файл через две недели. Просроченная подпапка только создаёт предложение и хоронится после одобрения; сама политика также требует одобрения.

## Установка

Windows 10 / 11, macOS и Linux (x64 и ARM64). Отправьте эту фразу используемому агенту: он установит FileTomb, подключит его к себе и остановится там, где решение за вами.

```text
Read https://filetomb.woodfish.site/agent-install.md and follow it to install FileTomb and connect it to yourself.
```

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/agents/agents-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/agents/agents-light.svg">
    <img alt="Агенты, к которым подключается FileTomb: Claude Code, Codex, Cursor, GitHub Copilot, Gemini CLI, Windsurf, Trae, Qoder, CodeBuddy, Kimi, DeepSeek Harness, WorkBuddy, OpenCode, Cline, Roo Code, Kilo Code, OpenClaw, Hermes, MiniMax Code, Lingma, Google Antigravity, Mistral Vibe, Factory Droid, ZCode, Pi и Oh My Pi" src="docs/assets/readme/agents/agents-light.svg" width="100%">
  </picture>
</p>

Платформы в кратком виде:

| | Windows | macOS | Linux |
|---|---|---|---|
| Установка | Scoop (`obituary`), WinGet (`winget install woodfishhhh.FileTomb`), скрипт `install.ps1` | Homebrew (`woodfishhhh/tap/obituary`), скрипт `install.sh` | скрипт `install.sh` |
| Проверка сроков | процесс в трее, Планировщик заданий как резерв | пользовательский агент launchd | таймер `systemd --user`; пользовательский crontab без systemd |
| CLI, кладбище и воскрешение, опциональная автоматическая регистрация, защита удаления, интеграция с агентами (hook, Skill, MCP), контейнеры Docker / Podman / nerdctl, политики папок | да | да | да |
| Трей, небольшое окно, контекстные меню, даты захоронения в Проводнике, ярлыки меню Пуск и рабочего стола | да (меню верхнего уровня в Win11 в Режиме разработчика без UAC; классический резерв) | Малое окно и значок в строке меню macOS через универсальный DMG · Finder: Быстрые действия, Метки с датой | Окно и трей в Ubuntu 24.04 amd64 (deb) · Nautilus: Сценарии · Dolphin: меню, Метки с датой |
| Режим корзины | да | только кладбище | да |

Когда в настольной версии включён надзор, процесс в трее обрабатывает записи по истечении срока, а отдельное задание проверяет их раз в час. В версиях без трея проверка по-прежнему идёт каждые пять минут.

Ручная установка, обновление и удаление описаны в [руководстве по установке](docs/install.en.md).

## Переключение языка

Сейчас FileTomb поддерживает English и упрощённый китайский. CLI, трей, небольшое окно и меню Проводника используют одну настройку языка.

- Временно: перед командой задайте OBIT_LANG=en или OBIT_LANG=zh-CN.
- Сохранить настройку: выполните obit config --language en, obit config --language zh-CN или obit config --language auto.
- Автоматический выбор: удалите OBIT_LANG и оставьте ui.language = auto; FileTomb проверит конфигурацию, LC_ALL, LC_MESSAGES, LANG и язык интерфейса операционной системы.
- Область действия: человекочитаемый вывод CLI, трей, небольшое окно и меню Проводника следуют этой настройке языка. Текст протоколов Hook и MCP остаётся стабильным английским.

## Быстрый старт

Основные команды (замените `<id>` номером из квитанции `obit add` или `obit bury` либо номером из `obit list` / `obit graveyard`):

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

Фоновый режим, подключение каждого агента, защита удаления, MCP и Skill описаны в [руководстве пользователя](docs/usage.en.md).

## Документация

- [Руководство пользователя](docs/usage.en.md): все функции подробно
- [Руководство по установке](docs/install.en.md): ручная установка, обновление и удаление
- [Охват агентов](docs/agents.md): насколько подключается каждый из 30 агентов
- [Индекс документов](docs/README.md): все документы, включая архитектуру и правила кода
- [Политика подписи кода](https://filetomb.woodfish.site/docs/en/code-signing): бесплатная подпись от [SignPath.io](https://about.signpath.io/), сертификат от [SignPath Foundation](https://signpath.org/)
- [Политика конфиденциальности](https://filetomb.woodfish.site/docs/en/privacy)

## Создавайте FileTomb вместе с нами

Issues и pull requests приветствуются. Особенно полезен issue с готовым исправлением: вы находите проблему, исправляете её, и после слияния ваш аватар появляется здесь. Как начать, описано в [CONTRIBUTING.md](CONTRIBUTING.md); о проблемах, которые могут удалить не тот файл, сообщайте приватно по [SECURITY.md](SECURITY.md).

<a href="https://github.com/woodfishhhh/obituary/graphs/contributors"><img alt="Участники" src="https://contrib.rocks/image?repo=woodfishhhh/obituary&max=100"></a>

Русскоязычные пользователи также общаются в QQ-группе **1135603207** и сообществе [LINUX DO](https://linux.do).

<p>
  <a href="https://star-history.com/#woodfishhhh/obituary&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date&theme=dark">
      <img alt="История звёзд" src="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date" width="100%">
    </picture>
  </a>
</p>

## Лицензия

[MIT](LICENSE)
