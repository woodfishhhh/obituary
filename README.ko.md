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
    <strong>FileTomb — 임시 파일에 유효기간을 붙이세요</strong><br>
    다운로드 파일, 스크린샷, 임시 문서는 만료되면 자동으로 로컬 묘지로 이동하고 7일 동안 클릭 한 번으로 복원할 수 있습니다. 실수로 지울 걱정도, 수동 대청소도 필요 없습니다.<br>
    <sub>무료·오픈소스·100% 로컬 · FileTomb(구 Obituary) CLI는 <code>obit</code> 유지, 1.x와 100% 호환 · <a href="https://filetomb.woodfish.site">filetomb.woodfish.site</a></sub>
  </p>
  <p>
    <a href="https://github.com/woodfishhhh/obituary/releases/latest"><strong>다운로드 (Windows .exe / macOS .dmg / Linux)</strong></a> ·
    <a href="https://filetomb.woodfish.site">공식 웹사이트</a> ·
    <a href="#일상-파일-정리">일상 기능</a> ·
    <a href="#개발자-및-ai-에이전트">개발자 및 AI</a> ·
    <a href="#설치">설치</a> ·
    <a href="#빠른-시작">빠른 시작</a> ·
    <a href="docs/usage.en.md">사용자 가이드</a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/demo/demo-en-dark.gif">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/demo/demo-en-light.gif">
    <img alt="FileTomb 데모: 에이전트의 rm -rf build가 삭제 가드에 의해 중지되고, obit rm -rf build로 묘지에 매장된 뒤 obit resurrect --last로 모두 돌아옵니다" src="docs/assets/demo/demo-en-light.gif" width="100%">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/i18n/ko/lifecycle-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/i18n/ko/lifecycle-light.svg">
    <img alt="FileTomb 수명 주기: 등록(obit add debug.log 2h 또는 컨텍스트 메뉴) → 만료(obit list로 남은 항목 확인; 그 전에 obit extend 또는 obit spare) → 묘지에 매장(obit graveyard, 기본 7일 보관) → 부활(obit resurrect 3, 원래 위치로 복원하고 덮어쓰지 않음), 또는 보관 기간 후 영구 삭제(obit purge)" src="docs/assets/readme/i18n/ko/lifecycle-light.svg" width="100%">
  </picture>
</p>

FileTomb는 임시 파일과 폴더에 수명을 부여합니다. 설치 파일이나 스크린샷을 오른쪽 클릭하거나 작은 창으로 끌어다 놓고, 읽기 전용 공간 레이더로 점검하거나 다운로드·바탕 화면·스크린샷 및 자동 감지된 앱 수신 폴더(WeChat, QQ, 화면 녹화, Telegram, Feishu)에 확장자·크기 필터가 포함된 자동 만료 규칙을 설정하면 시간이 되었을 때 같은 드라이브의 로컬 묘지로 옮겨져 7일 동안 덮어쓰기 없이 한 번의 클릭으로 복원됩니다. 데스크톱 앱 아래에는 개발자와 30개 이상의 AI 코딩 에이전트를 위한 오픈소스 CLI `obit`(수명 추적, 삭제 가드, 컨테이너 정리)이 함께 동작합니다. 내부 동작은 [docs/architecture.md](docs/architecture.md)(중국어)를 참고하세요.

## 일상 파일 정리

- **오른쪽 클릭 1초 만에 수명 설정, 중요한 파일은 클릭 한 번으로 보호.** Windows 탐색기(개발자 모드가 켜진 Windows 11에서는 관리자 권한 없이 최상위 **FileTomb** 메뉴 표시, 꺼져 있으면 클래식 메뉴로 자동 폴백), macOS Finder 빠른 동작, Linux Nautilus / Dolphin에서 1일·7일·30일·즉시 매장 또는 영구 보관(보호)을 선택할 수 있습니다. 실제 파일명을 바꾸지 않고 탐색기, Finder, Dolphin에 매장 날짜를 표시합니다.
- **앱 수신 폴더 자동 감지 + 하위 폴더 보호·선택적 재귀 모드·빈 폴더 안전 정리.** 다운로드·바탕 화면·스크린샷은 물론 WeChat(`FileStorage/File`, `xwechat_files/*/msg/file`), QQ `FileRecv`, 화면 녹화(`Captures`), Telegram Desktop, Feishu 수신 폴더를 읽기 전용으로 감지해 원클릭으로 관리할 수 있습니다(채팅 데이터베이스와 설정은 철저히 제외). 정책은 기본으로 최상위 항목만 추적하며, 원할 경우 선택적 재귀 모드(`obit watch --scope recursive --max-depth 1..8 --max-items 1..1000`, 기본 깊이 8·최대 500개 오래된 수정 시각 우선 슬라이딩 윈도우, `.git`·심볼릭 링크/정션·묘지 제외, 쓰기 폭주를 막기 위해 파일 관리자 라벨 비활성화)를 켤 수 있습니다. `--clean-empty-dirs`를 추가하면 사용자 지정 `desktop.ini`나 하위 폴더·실제 파일이 없는 말단 빈 폴더가 한 수명 주기 동안 계속 비어 있을 때만 매장을 제안합니다. `.gitignore` 패턴(`deps`, `android/ndk/deps`, `**/vendor` 등)으로 중요한 하위 폴더를 보호하고(보호된 하위 폴더의 상위 디렉터리는 투명하게 내려가 같은 계층의 다른 폴더·파일은 정상 만료), 확장자 화이트리스트/제한 및 크기 필터(CLI `obit watch --ignore-dir / --ignore-ext / --only-ext / --min-size / --max-size`, 필드별 부분 병합 및 `0`/`""` 개별 초기화 지원, 설정 화면의 폴더 선택과 빠른 프리셋 칩 제공)로 중요한 문서와 대용량 파일을 지킵니다. 첫 자동 정리 전이나 범위를 넓힐 때 확인을 요청하며 만료된 하위 폴더(WeChat 월별 폴더 포함)도 승인 후 매장됩니다.
- **공간 레이더 심층 점검, 드래그 앤 드롭 창, 순수 로컬 월간 회고.** 홈 화면, 초기 온보딩, 묘지 달성 막대, 시스템 트레이 메뉴에서 바로 여는 엄격한 읽기 전용·제한 탐색 **공간 레이더**는 다운로드·바탕 화면·스크린샷 및 선택적 7일 미사용 `%TEMP%`는 물론 WeChat·QQ·화면 녹화·Telegram·Feishu 수신 폴더(채팅 DB 철저 제외)와 이미 압축이 풀린 것으로 보이는 대용량 압축 파일까지 찾아내며, 승인된 폴더 필터를 존중한 채 원클릭으로 7일 수명 부여나 7일 복원 가능한 묘지 이동을 지원합니다. 작은 창 드래그 앤 드롭, 검색·필터링, 달력 날짜별 일괄 작업과 함께 파일명·경로 없이 네트워크를 전혀 쓰지 않는 **월간 정리 회고**(SVG/PNG 카드 저장, 텍스트 복사, 음소거 가능한 차분한 알림)를 제공합니다. 영어, 간체 중국어, 번체 중국어, 일본어와 8가지 외관을 지원합니다.
- **먼저 매장하고 나중에 영구 삭제(기본 7일 복원).** 만료된 항목은 같은 드라이브의 묘지에 7일 동안 보관되며, 창·트레이·`obit resurrect`로 새 파일을 덮어쓰지 않고 되돌릴 수 있습니다. 재귀 정책으로 매장된 항목도 Windows·macOS·Linux에서 검증된 정책 루트 앵커와 위상 정렬 일괄 복원으로 사라진 상위 폴더를 안전하게 복구합니다. 선택 사항인 `[graveyard] max_size`(`obit config --max-size` 또는 설정)로 용량 한도를 정하면 초과 시 오래된 묘지부터 삭제되고, 단일 항목이 한도를 넘으면 안전하게 제자리에 남아 확인을 기다립니다.
- **이름이 아니라 파일 ID로 추적.** 볼륨 일련 번호와 128비트 파일 ID를 기록하므로 이름을 바꾸거나 이동해도 찾아내며, 원래 경로에 다른 파일이 들어와도 건드리지 않습니다.
- **빠른 콜드 스타트, 상주 자가 치유와 100% 로컬 저장.** 기존 사용자를 위한 빠른 콜드 스타트와 유휴 시 완만한 트레이 메모리 조정(명시적 `GOGC` / `GOMEMLIMIT` 설정을 100% 존중)을 제공합니다. 내장 상주 자가 치유 진단은 정상 상태에서는 화면을 전혀 차지하지 않으며, 데몬 중지·자동 실행/트레이 비활성·감시 폴더 누락·묘지 경고가 감지될 때만 작은 창에 컴팩트한 원클릭 복구 배너를 표시합니다. 트레이에 조용히 상주하며(Windows 더블클릭, Linux KDE Activate로 창 열기, 우클릭으로 공간 점검·최근 매장 복원·일시 중지) 파일은 PC 밖으로 나가지 않습니다.

## 개발자 및 AI 에이전트

FileTomb는 AI 코딩 에이전트가 프로젝트에 디버그 스크립트, 로그, 스크린샷, `test-results/`를 사람이 치우는 속도보다 빠르게 쌓아 두는 문제를 해결하며 시작되었습니다. 버전 0.0.1 이후의 모든 버전은 FileTomb가 감시하는 저장소에서 에이전트와 함께 개발되었습니다.

- **에이전트가 임시 산출물에 직접 수명 부여.** `obit init`으로 30개 이상의 AI 에이전트에 연결합니다(`OBIT.md`, Agent Skill, 선택적 MCP). 에이전트는 작성한 디버그 스크립트와 로그에 `obit mark`로 수명을 붙이고, `obit mktemp`로 임시 디렉터리를 만들며, 애매한 파일은 `obit bury`로 매장하고 편집 중 남긴 `*.bak`도 등록합니다. 7일 안에 매장된 파일을 다시 찾으면 묘지 번호를 즉시 알려 주어 `obit resurrect`로 복원할 수 있습니다.
- **위험한 `rm -rf`를 막는 삭제 가드.** 삭제 가드를 켜면 `rm -rf`, `git clean`, `Remove-Item`, `find -delete`, `xargs rm`을 차단하고 동등한 `obit` 명령으로 안내해 묘지로 보냅니다. 데이터를 파괴하는 `wsl --unregister`와 Podman / Docker / Compose 볼륨 삭제 명령(`podman volume rm`, `podman system reset`, `docker compose down -v`, `docker rm -v`)도 막고 안전한 백업을 먼저 안내합니다.
- **명령이 중간에 바뀌어도 실제 경로로 검증.** 셸 인용이나 이스케이프, 프록시 재작성으로 `rm -rf "$OUT"/`가 `rm -rf /`로 바뀌는 사고를 막기 위해 `obit rm`은 디스크의 실제 경로를 확인해 드라이브 루트, 시스템 디렉터리, 사용자 프로필 자체를 거부합니다. Windows의 Codex에서는 따옴표 안의 백틱이나 `$(…)` 속 삭제도 차단합니다.
- **선택적 자동 등록과 세션 종료 정리.** 기본값은 꺼짐이며, 설정에서 켜면 규칙(`.playwright-mcp/`, `test-results/`, `*.log`, `*.bak`, `*.orig`, `*~` 등)에 따라 단계형·완전 자동·전체 확인 모드로 등록합니다. 의존성, 빌드 출력, 캐시는 자동 등록하지 않고 Git 추적 파일은 절대 건드리지 않습니다. 세션 종료 전 미분류 파일을 정리하도록 세션당 최대 1회 요청합니다.
- **Docker·Podman·nerdctl 컨테이너와 Docker 로컬 볼륨.** `obit docker add <container> 3d`, `obit podman add <container> 3d`, `obit nerdctl add <container> 3d`로 임시 컨테이너에 수명을 부여합니다(만료 시 중지, `obit resurrect`로 재시작, 보관 기간 후 삭제). Docker 로컬 볼륨은 `obit mark --docker-volume cache 3d` 또는 `obit bury --docker-volume -- cache`로 명시적으로 관리합니다(자동 등록 없음, 이미지와 네트워크는 보존).
- **1.x와 100% 호환.** CLI는 `obit` / `obitd`를 유지하며 1.x 설정, 원장, `.obitrules`, 환경 변수, MCP 도구를 그대로 호환하고 `obit update`로 매끄럽게 업그레이드합니다.

## 설치

Windows 10 / 11, macOS, Linux(x64 및 ARM64)를 지원합니다.

- **데스크톱 사용자(권장):** [GitHub Releases](https://github.com/woodfishhhh/obituary/releases/latest) 또는 공식 웹사이트 [filetomb.woodfish.site](https://filetomb.woodfish.site)에서 바로 다운로드:
  - **Windows:** 그래픽 설치 프로그램 `FileTomb-Setup-<version>-windows-amd64.exe`(관리자 권한 불필요, 30초 첫 실행 안내 포함).
  - **macOS:** 유니버설 `.dmg`(`Applications`로 드래그 설치) — 작은 창, 대기 배지가 있는 메뉴 막대 트레이, 클릭 시 바로 이동하는 알림, Finder 빠른 동작, 날짜 태그 및 Settings → About의 `obit` CLI 심볼릭 링크 안내 포함.
  - **Linux:** Ubuntu 24.04 amd64용 `.deb`(창, 트레이, Nautilus / Dolphin 메뉴), 기타 배포판은 `install.sh` 스크립트.
- **패키지 관리자 및 스크립트:** WinGet(`winget install woodfishhhh.FileTomb`), Scoop(`obituary`), Homebrew(`woodfishhhh/tap/obituary`), `install.ps1` / `install.sh` — 수동 설치, 업데이트, 제거는 [설치 가이드](docs/install.en.md)를 참고하세요.
- **AI 에이전트에게 설치와 연결 맡기기:** 다음 문장을 사용하는 에이전트에게 보내면 FileTomb를 설치하고 연결하며 결정이 필요한 곳에서 멈춥니다.

```text
Read https://filetomb.woodfish.site/agent-install.md and follow it to install FileTomb and connect it to yourself.
```

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/agents/agents-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/agents/agents-light.svg">
    <img alt="FileTomb가 연결할 수 있는 에이전트: Claude Code, Codex, Cursor, GitHub Copilot, Gemini CLI, Windsurf, Trae, Qoder, CodeBuddy, Kimi, DeepSeek Harness, WorkBuddy, OpenCode, Cline, Roo Code, Kilo Code, OpenClaw, Hermes, MiniMax Code, Lingma, Google Antigravity, Mistral Vibe, Factory Droid, ZCode, Pi, Oh My Pi" src="docs/assets/readme/agents/agents-light.svg" width="100%">
  </picture>
</p>

각 플랫폼의 설치 방법과 기능:

| | Windows | macOS | Linux |
|---|---|---|---|
| 설치 방법 | 설치 프로그램 `FileTomb-Setup-<version>-windows-amd64.exe`(관리자 불필요, 30초 안내), WinGet(`winget install woodfishhhh.FileTomb`), Scoop(`obituary`), `install.ps1` | 유니버설 `.dmg`, Homebrew(`woodfishhhh/tap/obituary`), `install.sh` | Ubuntu 24.04 amd64 `.deb`, `install.sh` |
| 만료 확인 | 상주 트레이 프로세스, 작업 스케줄러를 예비로 사용 | 사용자 launchd 에이전트 | `systemd --user` 타이머; systemd가 없으면 사용자 crontab |
| CLI, 묘지와 부활, 선택적 자동 등록, 삭제 가드, 에이전트 통합(Skill, MCP, CLI 연계), Docker / Podman / nerdctl 컨테이너, 폴더 정책 | 있음 | 있음 | 있음 |
| 트레이, 작은 창, 컨텍스트 메뉴, 파일 관리자의 매장 날짜 | 있음(Win11 개발자 모드 시 UAC 없는 최상위 메뉴, 미사용 시 클래식 자동 폴백) | 유니버설 DMG에서 작은 창과 메뉴 막대 트레이 지원 · Finder: 빠른 동작, 날짜 태그 | Ubuntu 24.04 amd64용 deb에서 작은 창과 트레이 지원 · Nautilus: 스크립트 · Dolphin: 메뉴, 날짜 태그 |
| 휴지통 모드 | 있음 | 있음 (macOS 휴지통) | 있음 |

데스크톱에서 감독 기능을 켜면 트레이 프로세스가 만료 시점에 처리하고 별도 작업이 한 시간마다 누락된 항목을 확인합니다. 트레이가 없는 버전은 기존처럼 5분마다 확인합니다.

## 언어 전환

FileTomb는 English(`en`), 간체 중국어(`zh-CN`), 번체 중국어(`zh-TW`), 일본어(`ja`)를 지원합니다. CLI, 트레이, 작은 창, 파일 관리자 메뉴가 하나의 설정을 공유합니다.

- 임시 전환: 명령을 실행하기 전에 `OBIT_LANG=en`, `OBIT_LANG=zh-CN`, `OBIT_LANG=zh-TW`, `OBIT_LANG=ja`를 설정합니다.
- 저장: `obit config --language en` / `zh-CN` / `zh-TW` / `ja` / `auto`를 실행하거나 설정에서 선택합니다.
- 자동 선택: `OBIT_LANG`를 지우고 `ui.language = auto`로 두면 설정, `LC_ALL`, `LC_MESSAGES`, `LANG`, 운영체제 UI 언어를 차례로 확인합니다.
- 적용 범위: 사람용 CLI 출력, 트레이, 작은 창, 탐색기 메뉴가 이 언어 설정을 따릅니다. Hook과 MCP 프로토콜 텍스트는 영어로 안정적으로 유지됩니다.
- 크기 단위: CLI, 작은 창, 데스크톱 알림은 기본적으로 10진법 `MB`(1000 기준)로 파일 크기를 표시합니다. `obit config --size-unit mib` 실행, `OBIT_SIZE_UNIT=mib` 설정 또는 설정 화면에서 2진법 `MiB`(1024 기준)로 전환할 수 있습니다.

## 빠른 시작

자주 쓰는 명령(`<id>`를 `obit add` 또는 `obit bury` 영수증의 번호, 혹은 `obit list` / `obit graveyard`에 표시된 번호로 바꾸세요):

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

백그라운드 실행, 각 에이전트 연결, 삭제 가드, MCP와 Skill의 자세한 사용법은 [사용자 가이드](docs/usage.en.md)에 있습니다.

## 문서

- [사용자 가이드](docs/usage.en.md): 모든 기능의 자세한 설명
- [설치 가이드](docs/install.en.md): 수동 설치, 업데이트, 제거
- [에이전트 지원표](docs/agents.md): 30개 에이전트가 어느 단계까지 연결되는지
- [문서 색인](docs/README.md): 아키텍처와 코드 규칙을 포함한 모든 문서
- [코드 서명 정책](https://filetomb.woodfish.site/docs/en/code-signing): [SignPath.io](https://about.signpath.io/)가 무료 코드 서명을 제공하며 인증서는 [SignPath Foundation](https://signpath.org/)이 제공합니다
- [개인정보 보호정책](https://filetomb.woodfish.site/docs/en/privacy)

## FileTomb 함께 만들기

이슈와 PR을 환영합니다. 가장 좋은 이슈는 수정이 함께 오는 이슈입니다. 문제를 발견하고 고치면, 병합 후 여러분의 아바타가 여기에 표시됩니다. 시작 방법은 [CONTRIBUTING.md](CONTRIBUTING.md)에 있고, 잘못된 파일을 삭제할 수 있는 문제는 [SECURITY.md](SECURITY.md)의 안내에 따라 비공개로 신고해 주세요.

<a href="https://github.com/woodfishhhh/obituary/graphs/contributors"><img alt="기여자" src="https://contrib.rocks/image?repo=woodfishhhh/obituary&max=100"></a>

중국어 사용자는 QQ 그룹 **1135603207**과 [LINUX DO](https://linux.do) 커뮤니티에서도 대화할 수 있습니다.

<p>
  <a href="https://star-history.com/#woodfishhhh/obituary&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date&theme=dark">
      <img alt="Star history" src="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date" width="100%">
    </picture>
  </a>
</p>

## 라이선스

[MIT](LICENSE)
