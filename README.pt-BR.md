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
    <strong>FileTomb — Dê prazo de validade aos seus arquivos temporários</strong><br>
    Downloads, capturas de tela e arquivos temporários vão para um cemitério local ao expirar e podem ser restaurados em um clique por 7 dias — sem medo de apagar por engano nem faxina manual.<br>
    <sub>Grátis, código aberto e 100% local · FileTomb (antigo Obituary) — a CLI continua <code>obit</code>, 100% compatível com 1.x · <a href="https://filetomb.woodfish.site">filetomb.woodfish.site</a></sub>
  </p>
  <p>
    <a href="https://github.com/woodfishhhh/obituary/releases/latest"><strong>Baixar (Windows .exe / macOS .dmg / Linux)</strong></a> ·
    <a href="https://filetomb.woodfish.site">Site oficial</a> ·
    <a href="#para-os-arquivos-do-dia-a-dia">Uso diário</a> ·
    <a href="#para-desenvolvedores-e-agentes-de-ia">Desenvolvedores e IA</a> ·
    <a href="#instalação">Instalação</a> ·
    <a href="#início-rápido">Início rápido</a> ·
    <a href="docs/usage.en.md">Guia do usuário</a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/demo/demo-en-dark.gif">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/demo/demo-en-light.gif">
    <img alt="Demonstração do FileTomb: o rm -rf build de um agente é bloqueado pelo guardião de exclusão, obit rm -rf build o enterra em vez disso e obit resurrect --last traz tudo de volta" src="docs/assets/demo/demo-en-light.gif" width="100%">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/i18n/pt-BR/lifecycle-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/i18n/pt-BR/lifecycle-light.svg">
    <img alt="Ciclo de vida do FileTomb: registrar (obit add debug.log 2h ou pelo menu de contexto) → expirar (obit list mostra o que resta; antes disso use obit extend ou obit spare) → enterrar no cemitério (obit graveyard, mantido por sete dias por padrão) → ressuscitar (obit resurrect 3, voltar ao local sem sobrescrever), ou excluir permanentemente após a retenção (obit purge)" src="docs/assets/readme/i18n/pt-BR/lifecycle-light.svg" width="100%">
  </picture>
</p>

O FileTomb dá prazo de validade a arquivos e pastas temporários. Clique com o botão direito em um instalador ou captura, arraste arquivos para a janela pequena, faça um diagnóstico somente leitura com o Radar de Espaço ou ative regras automáticas com filtros de extensão e tamanho para Downloads, Área de Trabalho, Capturas e pastas de recebimento detectadas (WeChat, QQ, gravações de tela, Telegram, Feishu): ao vencer o prazo, tudo vai para um cemitério local na mesma unidade por 7 dias, pronto para restaurar em um clique sem sobrescrever arquivos novos. Por baixo do app desktop roda a CLI open source `obit`, com controle de vida útil, guardião de exclusão e limpeza de contêineres para desenvolvedores e mais de 30 agentes de IA. Funcionamento interno em [docs/architecture.md](docs/architecture.md) (em chinês).

## Para os arquivos do dia a dia

- **Botão direito em um segundo — e poupe arquivos importantes com um clique.** Clique com o botão direito no Explorer do Windows (menu **FileTomb** de primeiro nível no Windows 11 com Modo de Desenvolvedor ativo, sem direitos de administrador; fallback clássico caso contrário), Ações Rápidas do Finder (macOS) ou Nautilus / Dolphin (Linux) para definir 1, 7 ou 30 dias, enterrar agora ou escolher **Poupar** para manter para sempre. Datas de enterro aparecem no Explorer, Finder e Dolphin sem alterar o nome real.
- **Pastas de apps detectadas + proteção de subpastas, modo recursivo opcional, limpeza segura de pastas vazias e filtros de tamanho.** Além de Downloads, Área de Trabalho e Capturas, detecta em modo somente leitura pastas frequentes de recebimento (WeChat `FileStorage/File` e `xwechat_files/*/msg/file`, QQ `FileRecv`, gravações `Captures`, Telegram Desktop, Feishu — excluindo estritamente bancos de chat e configurações) para ativar em um clique. Por padrão as políticas rastreiam apenas itens de nível superior, ou você pode ativar o modo recursivo (`obit watch --scope recursive --max-depth 1..8 --max-items 1..1000`, profundidade padrão 8 e janela deslizante de 500 itens pelos mais antigos; ignora `.git`, links simbólicos/junctions e cemitérios, e desativa etiquetas do Explorer/Finder para evitar sobrecarga de escrita). Adicione `--clean-empty-dirs` para também propor o enterro de subpastas folha que permaneçam continuamente vazias por toda uma vida útil (protegendo pastas com `desktop.ini` personalizado). Proteja subpastas importantes (incluindo diretórios aninhados com regras `.gitignore` como `deps`, `android/ndk/deps`, `**/vendor`; diretórios pai descem de forma transparente para que pastas e arquivos irmãos expirem normalmente), documentos ou arquivos grandes (`obit watch --ignore-dir`, `--ignore-ext`, `--only-ext`, `--min-size`, `--max-size`, com mesclagem parcial por campo e limpeza pontual com `0` ou `""`, além de seleção de pastas e presets rápidos nas Configurações). Antes da primeira limpeza ou ao ampliar o alcance pede confirmação; subpastas expiradas (inclusive pastas mensais do WeChat) também aguardam aprovação.
- **Radar de Espaço somente leitura, janela arrastar-e-soltar e Resumo Mensal local.** Abra o **Radar de Espaço** limitado e somente leitura direto da tela inicial, do onboarding, da barra do cemitério ou do menu da bandeja: além de Downloads, Área de Trabalho, Capturas e itens `%TEMP%` parados há 7 dias (opcional), analisa pastas de recebimento de apps (WeChat, QQ, gravações, Telegram, Feishu — excluindo bancos de chat) e detecta arquivos compactados grandes que já têm a pasta extraída ao lado, respeitando os filtros aprovados para dar 7 dias de vida útil ou enviar em um clique ao cemitério recuperável por 7 dias. Arraste arquivos para a janela, pesquise, filtre, estenda prazos no calendário ou abra o **Resumo Mensal** anonimizado sem rede (exportação SVG/PNG e cópia em texto sem nomes de arquivos nem caminhos, com lembrete discreto silenciável). Disponível em inglês, chinês simplificado, chinês tradicional e japonês, com oito aparências.
- **Enterre primeiro, exclua depois (7 dias para desfazer por padrão).** Itens expirados ficam 7 dias na mesma unidade e voltam em um clique ou com `obit resurrect` sem sobrescrever arquivos mais novos; enterros de políticas recursivas também reconstroem com segurança pastas pai removidas no Windows, macOS e Linux usando âncoras verificadas da raiz da política e restauração topológica em lote. Um limite opcional `[graveyard] max_size` (`obit config --max-size` ou Configurações) remove primeiro as sepulturas mais antigas ao exceder a capacidade, enquanto itens individuais maiores que o limite ficam seguros para sua revisão.
- **Rastreamento por identidade, não por nome.** Cada registro guarda o número de série do volume e o ID de arquivo de 128 bits, encontrando arquivos renomeados ou movidos e deixando intacto outro arquivo no caminho antigo.
- **Inicialização rápida, autorreparo residente e armazenamento 100% local.** Inicialização a frio mais rápida para usuários antigos e ajuste suave de memória em repouso na bandeja (respeitando 100% `GOGC` / `GOMEMLIMIT` explícitos). O diagnóstico de autorreparo fica invisível quando está tudo saudável e exibe uma faixa compacta de reparo em um clique na janelinha caso o serviço pare, a inicialização automática ou bandeja seja desativada, uma pasta monitorada desapareça ou haja aviso do cemitério. Fica quieto na bandeja (clique duplo no Windows ou Activate no KDE abre a janela; clique direito abre o Radar de Espaço, restaura enterros recentes ou pausa). Seus arquivos nunca saem do computador.

## Para desenvolvedores e agentes de IA

O FileTomb nasceu quando agentes de código de IA enchiam nossos repositórios de scripts de depuração, logs, capturas e `test-results/` mais rápido do que conseguíamos limpar. Desde a versão 0.0.1, todas as entregas foram desenvolvidas em repositórios vigiados pelo próprio FileTomb.

- **O agente marca seus próprios arquivos temporários.** `obit init` conecta o FileTomb a mais de 30 agentes de IA (`OBIT.md`, Agent Skill e MCP opcional). O agente usa `obit mark` em scripts, logs e capturas, cria pastas temporárias com `obit mktemp`, enterra itens incertos com `obit bury` e registra `*.bak`. Se voltar a ler um arquivo enterrado dentro de 7 dias, recebe na hora o número da sepultura para restaurar com `obit resurrect`.
- **Guardião de exclusão contra um único `rm -rf` perigoso.** Quando ligado, bloqueia `rm -rf`, `git clean`, `Remove-Item`, `find -delete` e `xargs rm` e sugere o comando `obit` equivalente rumo ao cemitério. Também bloqueia `wsl --unregister` e comandos destrutivos do Podman / Docker / Compose (`podman volume rm`, `podman system reset`, `docker compose down -v`, `docker rm -v`), orientando o backup seguro antes.
- **Verificação do caminho real mesmo se o shell alterar o comando.** Aspas perdidas ou um proxy podem transformar `rm -rf "$OUT"/` em `rm -rf /`. Antes de agir, `obit rm` verifica o caminho real no disco, recusa raízes de unidade, pastas do sistema e o perfil do usuário, e enterra o resto de forma restaurável. No Windows, exclusões do Codex dentro de backticks ou `$(…)` são bloqueadas mesmo entre aspas.
- **Registro automático opcional e organização no fim da sessão.** Desligado por padrão; ao ativar nas Configurações oferece modo graduado, automático ou perguntar tudo com regras (`.playwright-mcp/`, `test-results/`, `*.log`, `*.bak`, `*.orig`, `*~`). Dependências, builds e caches nunca são registrados automaticamente, e arquivos rastreados pelo Git nunca são tocados. No fim da sessão, pode pedir ao agente uma vez que organize arquivos novos mantendo os entregáveis.
- **Contêineres Docker, Podman, nerdctl e volumes locais do Docker.** Dê vida útil a contêineres temporários com `obit docker add <container> 3d`, `obit podman add <container> 3d` ou `obit nerdctl add <container> 3d` (parados ao expirar, reiniciáveis com `obit resurrect`, removidos após a retenção). Gerencie volumes locais explicitamente com `obit mark --docker-volume cache 3d` ou `obit bury --docker-volume -- cache` (nunca auto-registrados; imagens e redes intactas).
- **100% compatível com 1.x.** A CLI continua `obit` / `obitd`, preservando configuração, registros, `.obitrules`, variáveis de ambiente e ferramentas MCP da 1.x; atualize sem quebras com `obit update`.

## Instalação

Windows 10 / 11, macOS e Linux (x64 e ARM64).

- **Usuários desktop (recomendado):** baixe o instalador em [GitHub Releases](https://github.com/woodfishhhh/obituary/releases/latest) ou em [filetomb.woodfish.site](https://filetomb.woodfish.site):
  - **Windows:** instalador gráfico `FileTomb-Setup-<version>-windows-amd64.exe` (sem privilégios de administrador, guia inicial de 30 segundos).
  - **macOS:** `.dmg` universal (arrastar para `Applications`) — janela pequena, barra de menus com indicador de pendências, notificações clicáveis, Ações Rápidas do Finder, etiquetas de data e guia de link simbólico CLI em Settings → About.
  - **Linux:** `.deb` para Ubuntu 24.04 amd64 (janela, bandeja, ações do Nautilus / Dolphin) ou o script `install.sh` para outras distribuições.
- **Gerenciadores de pacotes e scripts:** WinGet (`winget install woodfishhhh.FileTomb`), Scoop (`obituary`), Homebrew (`woodfishhhh/tap/obituary`), `install.ps1` / `install.sh` — instalação manual, atualização e desinstalação no [guia de instalação](docs/install.en.md).
- **Deixe seu agente de IA instalar e conectar:** envie esta frase ao agente que você usa; ele instalará o FileTomb, conectará a si mesmo e parará quando a decisão for sua:

```text
Read https://filetomb.woodfish.site/agent-install.md and follow it to install FileTomb and connect it to yourself.
```

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/agents/agents-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/agents/agents-light.svg">
    <img alt="Agentes aos quais o FileTomb se conecta: Claude Code, Codex, Cursor, GitHub Copilot, Gemini CLI, Windsurf, Trae, Qoder, CodeBuddy, Kimi, DeepSeek Harness, WorkBuddy, OpenCode, Cline, Roo Code, Kilo Code, OpenClaw, Hermes, MiniMax Code, Lingma, Google Antigravity, Mistral Vibe, Factory Droid, ZCode, Pi e Oh My Pi" src="docs/assets/readme/agents/agents-light.svg" width="100%">
  </picture>
</p>

Cada plataforma de relance:

| | Windows | macOS | Linux |
|---|---|---|---|
| Instalação | Instalador gráfico `FileTomb-Setup-<version>-windows-amd64.exe` (sem admin, guia de 30 s), WinGet (`winget install woodfishhhh.FileTomb`), Scoop (`obituary`), `install.ps1` | `.dmg` universal, Homebrew (`woodfishhhh/tap/obituary`), `install.sh` | `.deb` Ubuntu 24.04 amd64, `install.sh` |
| Verificação de vencimentos | processo residente na bandeja, Agendador de Tarefas como alternativa | agente launchd do usuário | timer `systemd --user`; crontab do usuário sem systemd |
| CLI, cemitério e ressurreição, registro automático opcional, guardião de exclusão, integração com agentes (Skill, MCP, CLI), contêineres Docker / Podman / nerdctl, políticas de pastas | sim | sim | sim |
| Bandeja, janela pequena, menus de contexto, datas de enterro no gerenciador de arquivos | sim (menu de primeiro nível no Win11 em Modo Desenvolvedor, sem UAC; fallback clássico) | Janela pequena e ícone da barra de menus (DMG universal) · Finder: Ações Rápidas, Etiquetas de data | Janela e bandeja no Ubuntu 24.04 amd64 (deb) · Nautilus: Scripts · Dolphin: menu, Etiquetas de data |
| Modo Lixeira | sim | sim (Lixo do macOS) | sim |

Com a supervisão de desktop ativa, a bandeja trata os vencimentos e uma tarefa independente verifica pendências a cada hora. Edições sem bandeja continuam verificando a cada cinco minutos.

## Trocar o idioma

O FileTomb oferece suporte a English (`en`), chinês simplificado (`zh-CN`), chinês tradicional (`zh-TW`) e japonês (`ja`) na CLI, bandeja, janela pequena e menus do gerenciador de arquivos.

- Troca temporária: defina `OBIT_LANG=en`, `OBIT_LANG=zh-CN`, `OBIT_LANG=zh-TW` ou `OBIT_LANG=ja` antes de executar um comando.
- Salvar a opção: execute `obit config --language en` / `zh-CN` / `zh-TW` / `ja` / `auto`, ou escolha nas Configurações.
- Escolha automática: remova `OBIT_LANG` e mantenha `ui.language = auto`; o FileTomb verifica a configuração, `LC_ALL`, `LC_MESSAGES`, `LANG` e o idioma da interface do sistema.
- Abrangência: a saída da CLI voltada para pessoas, a bandeja, a janela pequena e o menu do Explorer seguem essa configuração. O texto de protocolo do Hook e do MCP continua em inglês e estável.
- Unidade de tamanho: a CLI, a janela pequena e as notificações exibem tamanhos em `MB` decimais (base 1000) por padrão; execute `obit config --size-unit mib`, defina `OBIT_SIZE_UNIT=mib` ou troque nas Configurações para usar `MiB` binários (base 1024).

## Início rápido

Comandos comuns (substitua `<id>` pelo número do recibo de `obit add` ou `obit bury`, ou pelo número mostrado por `obit list` / `obit graveyard`):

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

Execução em segundo plano, conexão com cada agente, guardião de exclusão, MCP e Skill estão no [guia do usuário](docs/usage.en.md).

## Documentação

- [Guia do usuário](docs/usage.en.md): todos os recursos em detalhes
- [Guia de instalação](docs/install.en.md): instalação manual, atualização e desinstalação
- [Cobertura de agentes](docs/agents.md): até onde cada um dos 30 agentes se conecta
- [Índice de documentos](docs/README.md): todos os documentos, incluindo arquitetura e regras de código
- [Política de assinatura de código](https://filetomb.woodfish.site/docs/en/code-signing): assinatura gratuita fornecida por [SignPath.io](https://about.signpath.io/), com certificado da [SignPath Foundation](https://signpath.org/)
- [Política de privacidade](https://filetomb.woodfish.site/docs/en/privacy)

## Construa o FileTomb conosco

Issues e pull requests são bem-vindos. O mais útil é um issue que já venha com a correção: você encontra o problema, corrige e, após o merge, seu avatar aparece aqui. [CONTRIBUTING.md](CONTRIBUTING.md) explica como começar; relate em privado qualquer problema que possa excluir o arquivo errado, conforme [SECURITY.md](SECURITY.md).

<a href="https://github.com/woodfishhhh/obituary/graphs/contributors"><img alt="Colaboradores" src="https://contrib.rocks/image?repo=woodfishhhh/obituary&max=100"></a>

Usuários que falam chinês também conversam no grupo QQ **1135603207** e na comunidade [LINUX DO](https://linux.do).

<p>
  <a href="https://star-history.com/#woodfishhhh/obituary&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date&theme=dark">
      <img alt="Histórico de estrelas" src="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date" width="100%">
    </picture>
  </a>
</p>

## Licença

[MIT](LICENSE)
