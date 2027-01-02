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
    <strong>FileTomb — Задайте временным файлам срок годности</strong><br>
    Загрузки, снимки экрана и временные документы по истечении срока переносятся на локальное кладбище и 7 дней восстанавливаются в один клик — без страха случайного удаления и ручных уборок.<br>
    <sub>Бесплатно, открытый код, 100% локально · FileTomb (ранее Obituary) — CLI остаётся <code>obit</code>, 100% совместимость с 1.x · <a href="https://filetomb.woodfish.site">filetomb.woodfish.site</a></sub>
  </p>
  <p>
    <a href="https://github.com/woodfishhhh/obituary/releases/latest"><strong>Скачать (Windows .exe / macOS .dmg / Linux)</strong></a> ·
    <a href="https://filetomb.woodfish.site">Официальный сайт</a> ·
    <a href="#для-повседневных-файлов">На каждый день</a> ·
    <a href="#для-разработчиков-и-ии-агентов">Разработчикам и ИИ</a> ·
    <a href="#установка">Установка</a> ·
    <a href="#быстрый-старт">Быстрый старт</a> ·
    <a href="docs/usage.en.md">Руководство пользователя</a>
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

FileTomb назначает временным файлам и папкам срок жизни. Кликните правой кнопкой по установщику или снимку экрана, перетащите файлы в небольшое окно, запустите проверку «Радаром места» только для чтения или включите автоистечение с фильтрами расширений и размера для «Загрузок», «Рабочего стола», «Снимков экрана» и найденных папок приёма приложений (WeChat, QQ, записи экрана, Telegram, Feishu): по истечении срока файлы переносятся на локальное кладбище на том же диске и ждут 7 дней, чтобы их можно было вернуть в один клик без перезаписи новых файлов. В основе настольного приложения лежит открытая CLI-утилита `obit` — трекер срока жизни, защита удаления и очистка контейнеров для разработчиков и 30+ ИИ-агентов. Внутреннее устройство: [docs/architecture.md](docs/architecture.md) (на китайском).

## Для повседневных файлов

- **Правый клик за секунду — и защита важных файлов в один клик.** Нажмите правой кнопкой в Проводнике Windows (в Windows 11 с Режимом разработчика — меню **FileTomb** верхнего уровня без прав администратора; иначе классическое меню), в «Быстрых действиях» Finder (macOS) или Nautilus / Dolphin (Linux), чтобы выбрать 1, 7 или 30 дней, похоронить сразу или нажать **Пощадить**, чтобы сохранить файл навсегда. Даты захоронения показываются в Проводнике, Finder и Dolphin без изменения реального имени файла.
- **Автопоиск папок приложений + защита подпапок, опциональный рекурсивный режим, безопасная очистка пустых папок и фильтры размера.** Помимо «Загрузок», «Рабочего стола» и «Снимков экрана», в режиме только для чтения определяет папки приёма файлов (WeChat `FileStorage/File` и `xwechat_files/*/msg/file`, QQ `FileRecv`, записи экрана `Captures`, Telegram Desktop, Feishu — строго исключая базы переписок и настройки) для включения в один клик. По умолчанию правила отслеживают только верхний уровень, либо можно включить рекурсивный режим (`obit watch --scope recursive --max-depth 1..8 --max-items 1..1000`, глубина по умолчанию 8 и скользящее окно на 500 самых старых по времени изменения элементов; пропускает `.git`, симлинки/junctions и кладбища, а также отключает метки Проводника/Finder во избежание штормов записи). Флаг `--clean-empty-dirs` дополнительно предлагает к захоронению конечные пустые подпапки, остававшиеся пустыми полный срок жизни (защищая папки с пользовательским `desktop.ini`). Защищайте важные подпапки (включая многоуровневые вложенные каталоги с правилами `.gitignore` вроде `deps`, `android/ndk/deps`, `**/vendor`; родительские каталоги проходятся прозрачно, чтобы соседние папки и файлы истекали как обычно), документы и крупные файлы (`obit watch --ignore-dir`, `--ignore-ext`, `--only-ext`, `--min-size`, `--max-size` с частичным слиянием по полям и точечной очисткой через `0` или `""`, плюс выбор папок и быстрые пресеты в настройках). Перед первой уборкой и при расширении правил запрашивается подтверждение; просроченные подпапки (включая помесячные папки WeChat) тоже ждут одобрения.
- **«Радар места» только для чтения, окно с перетаскиванием и локальный «Итог месяца».** Открывайте ограниченный **Радар места** только для чтения прямо с главного экрана, из мастера знакомства, панели кладбища или меню трея: помимо «Загрузок», «Рабочего стола», «Снимков экрана» и опциональных 7-дневных файлов `%TEMP%`, он проверяет папки приёма приложений (WeChat, QQ, записи экрана, Telegram, Feishu — строго без баз чатов) и находит крупные архивы рядом с уже распакованной папкой, уважая одобренные фильтры, чтобы в один клик дать 7 дней срока или отправить на кладбище с 7-дневным возвратом. Перетаскивание, поиск, фильтры, выбор целого дня в календаре и полностью локальный обезличенный **Итог месяца** без сети (экспорт SVG/PNG и копирование текста без имён файлов и путей, тихое отключаемое напоминание). Поддерживаются английский, упрощённый китайский, традиционный китайский и японский языки, восемь тем оформления.
- **Сначала похоронить, потом удалить навсегда (7 дней на отмену по умолчанию).** Просроченные файлы 7 дней хранятся на том же диске и возвращаются в один клик или командой `obit resurrect`, не перезаписывая более новые файлы; для захоронений из рекурсивных правил удалённые родительские каталоги безопасно воссоздаются в Windows, macOS и Linux по проверенным якорям корня правила и топологическому пакетному восстановлению. Необязательный лимит `[graveyard] max_size` (`obit config --max-size` или настройки) при превышении сначала удаляет самые старые захоронения, а одиночный объект больше лимита безопасно остаётся на месте до вашего решения.
- **Отслеживание по идентичности, а не по имени.** Каждая запись хранит серийный номер тома и 128-битный ID файла, поэтому переименованный или перемещённый файл находится снова, а другой файл на старом пути не затрагивается.
- **Быстрый холодный старт, самовосстановление фоновой службы и 100% локальное хранение.** Ускоренный старт для действующих пользователей и щадящая настройка памяти трея в простое (со 100% уважением к явным `GOGC` / `GOMEMLIMIT`). Встроенная диагностика самовосстановления невидима в норме и показывает компактную полосу починки в один клик в окне, если служба остановилась, отключён автозапуск или трей, пропала отслеживаемая папка или есть предупреждение кладбища. Спокойно живёт в трее (двойной щелчок в Windows или Activate в KDE открывает окно; правый клик запускает проверку места, возвращает недавние захоронения или ставит очистку на паузу). Ваши файлы никогда не покидают компьютер.

## Для разработчиков и ИИ-агентов

FileTomb появился, когда ИИ-агенты разработки начали заполнять наши репозитории скриптами отладки, журналами, снимками и `test-results/` быстрее, чем люди успевали их разбирать. Начиная с 0.0.1, каждая следующая версия создавалась в репозиториях под наблюдением самого FileTomb.

- **Агент сам помечает свои временные файлы.** `obit init` подключает FileTomb к 30+ ИИ-агентам (`OBIT.md`, Agent Skill, необязательный MCP). Агент задаёт срок скриптам, журналам и снимкам через `obit mark`, берёт временные папки через `obit mktemp`, хоронит сомнительное через `obit bury` и регистрирует `*.bak`. Если он снова обратится к похороненному файлу в течение 7 дней, FileTomb сразу сообщит номер захоронения для `obit resurrect`.
- **Защита удаления от одного опасного `rm -rf`.** При включённой защите `rm -rf`, `git clean`, `Remove-Item`, `find -delete` и `xargs rm` останавливаются и заменяются эквивалентной командой `obit` в кладбище. Также блокируются `wsl --unregister` и разрушительные команды Podman / Docker / Compose (`podman volume rm`, `podman system reset`, `docker compose down -v`, `docker rm -v`) с подсказкой безопасного резервного копирования.
- **Проверка реального пути, даже если shell изменит команду.** Ошибка кавычек или прокси может превратить `rm -rf "$OUT"/` в `rm -rf /`. Перед действием `obit rm` проверяет фактический путь на диске, отклоняет корни дисков, системные каталоги и профиль пользователя, а остальное хоронит с возможностью восстановления. В Windows удаления Codex в backtick или `$(…)` останавливаются даже внутри кавычек.
- **Необязательная авторегистрация и уборка в конце сессии.** По умолчанию выключена; в настройках доступны ступенчатый, автоматический и подтверждаемый режимы по правилам (`.playwright-mcp/`, `test-results/`, `*.log`, `*.bak`, `*.orig`, `*~`). Зависимости, сборки и кэши никогда не регистрируются автоматически, а файлы под Git не трогаются. В конце сессии агент может один раз получить предложение разобрать новые неклассифицированные файлы, оставив результаты работы.
- **Контейнеры Docker, Podman, nerdctl и локальные тома Docker.** Задавайте срок временным контейнерам через `obit docker add <container> 3d`, `obit podman add <container> 3d` или `obit nerdctl add <container> 3d` (остановка по сроку, перезапуск через `obit resurrect`, удаление после хранения). Управляйте локальными томами явно через `obit mark --docker-volume cache 3d` или `obit bury --docker-volume -- cache` (без авторегистрации; образы и сети не трогаются).
- **100% совместимость с 1.x.** CLI остаётся `obit` / `obitd`, сохраняя конфигурацию, журналы, `.obitrules`, переменные окружения и MCP-инструменты 1.x; плавное обновление через `obit update`.

## Установка

Windows 10 / 11, macOS и Linux (x64 и ARM64).

- **Для пользователей рабочего стола (рекомендуется):** скачайте установщик на [GitHub Releases](https://github.com/woodfishhhh/obituary/releases/latest) или на сайте [filetomb.woodfish.site](https://filetomb.woodfish.site):
  - **Windows:** графический установщик `FileTomb-Setup-<version>-windows-amd64.exe` (без прав администратора, 30-секундный мастер настройки).
  - **macOS:** универсальный `.dmg` (перетащите в `Applications`) — небольшое окно, значок в строке меню со счётчиком, кликабельные уведомления, «Быстрые действия» Finder, метки с датой и команда для символической ссылки CLI в Settings → About.
  - **Linux:** `.deb` для Ubuntu 24.04 amd64 (окно, трей, действия Nautilus / Dolphin) или скрипт `install.sh` для других дистрибутивов.
- **Пакетные менеджеры и скрипты:** WinGet (`winget install woodfishhhh.FileTomb`), Scoop (`obituary`), Homebrew (`woodfishhhh/tap/obituary`), `install.ps1` / `install.sh` — ручная установка, обновление и удаление описаны в [руководстве по установке](docs/install.en.md).
- **Поручите установку и подключение ИИ-агенту:** отправьте эту фразу своему агенту; он установит FileTomb, подключит к себе и остановится там, где решение за вами:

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
| Установка | Графический установщик `FileTomb-Setup-<version>-windows-amd64.exe` (без админа, гид 30 с), WinGet (`winget install woodfishhhh.FileTomb`), Scoop (`obituary`), `install.ps1` | Универсальный `.dmg`, Homebrew (`woodfishhhh/tap/obituary`), `install.sh` | `.deb` Ubuntu 24.04 amd64, `install.sh` |
| Проверка сроков | процесс в трее, Планировщик заданий как резерв | пользовательский агент launchd | таймер `systemd --user`; пользовательский crontab без systemd |
| CLI, кладбище и воскрешение, опциональная авторегистрация, защита удаления, интеграция с агентами (Skill, MCP, CLI), контейнеры Docker / Podman / nerdctl, политики папок | да | да | да |
| Трей, небольшое окно, контекстные меню, даты захоронения в файловом менеджере | да (меню верхнего уровня в Win11 в Режиме разработчика без UAC; классический резерв) | Окно и значок в строке меню (универсальный DMG) · Finder: Быстрые действия, Метки с датой | Окно и трей в Ubuntu 24.04 amd64 (deb) · Nautilus: Сценарии · Dolphin: меню, Метки с датой |
| Режим корзины | да | да (Корзина macOS) | да |

Когда в настольной версии включён надзор, процесс в трее обрабатывает записи по истечении срока, а отдельное задание проверяет их раз в час. В версиях без трея проверка по-прежнему идёт каждые пять минут.

## Переключение языка

FileTomb поддерживает English (`en`), упрощённый китайский (`zh-CN`), традиционный китайский (`zh-TW`) и японский (`ja`) в CLI, трее, небольшом окне и меню файлового менеджера.

- Временно: перед командой задайте `OBIT_LANG=en`, `OBIT_LANG=zh-CN`, `OBIT_LANG=zh-TW` или `OBIT_LANG=ja`.
- Сохранить настройку: выполните `obit config --language en` / `zh-CN` / `zh-TW` / `ja` / `auto` или выберите язык в настройках.
- Автоматический выбор: удалите `OBIT_LANG` и оставьте `ui.language = auto`; FileTomb проверит конфигурацию, `LC_ALL`, `LC_MESSAGES`, `LANG` и язык интерфейса операционной системы.
- Область действия: человекочитаемый вывод CLI, трей, небольшое окно и меню Проводника следуют этой настройке языка. Текст протоколов Hook и MCP остаётся стабильным английским.
- Единицы размера: CLI, небольшое окно и уведомления по умолчанию показывают размеры в десятичных `MB` (основание 1000); выполните `obit config --size-unit mib`, задайте `OBIT_SIZE_UNIT=mib` или переключите в настройках на двоичные `MiB` (основание 1024).

## Быстрый старт

Основные команды (замените `<id>` номером из квитанции `obit add` или `obit bury` либо номером из `obit list` / `obit graveyard`):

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

Китайскоязычные пользователи также общаются в QQ-группе **1135603207** и сообществе [LINUX DO](https://linux.do).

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
