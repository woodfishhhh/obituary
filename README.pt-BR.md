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
    <strong>FileTomb — A lixeira e guardião de vida útil para agentes de código de IA</strong><br>
    O que sua IA deixa para trás desaparece quando expira; o que sua IA apaga volta por sete dias.<br>
    <sub>FileTomb (antigo Obituary) — a CLI continua <code>obit</code>, 100% compatível com 1.x · <a href="https://filetomb.woodfish.site">filetomb.woodfish.site</a></sub>
  </p>
  <p>
    <a href="#por-que-filetomb">Por que FileTomb</a> ·
    <a href="#instalação">Instalação</a> ·
    <a href="#início-rápido">Início rápido</a> ·
    <a href="docs/usage.en.md">Guia do usuário</a> ·
    <a href="docs/README.md">Documentação</a>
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

FileTomb é a lixeira e o guardião de vida útil para agentes de código de IA: o agente e você decidem o que entra. O agente dá uma vida útil aos scripts de depuração, logs e capturas que escreve, e você adiciona seus próprios arquivos pelo menu de contexto; tudo que entra é enterrado ao expirar e pode ser restaurado como estava por sete dias. Ninguém precisa lembrar de limpar, e o `rm -rf` de um agente não destrói mais nada para sempre. Veja o funcionamento interno em [docs/architecture.md](docs/architecture.md) (em chinês).

## Por que FileTomb

Os agentes nos levaram a criar isso. Assim que a versão 0.0.1 funcionou, instalamos em nossas próprias máquinas, e todas as versões seguintes foram escritas por agentes nos repositórios que ele monitorava.

- **Agentes fazem sujeira mais rápido do que pessoas limpam.** Alternar entre Claude Code, Codex, DeepSeek e WorkBuddy logo enche um projeto de scripts de depuração, logs, capturas e `test-results/`. Ninguém sabe o que ainda importa, então ninguém ousa apagar. O FileTomb deixa a decisão com quem sabe melhor: o agente conhece seus scripts e logs e dá uma vida útil a eles com `obit mark`; você adiciona seus arquivos pelo menu de contexto. Quando entram, são enterrados no vencimento e ninguém precisa lembrar da limpeza.
- **Não sabe se ainda precisa? Enterre.** `obit bury` move o item para o cemitério, onde ele pode ser restaurado como estava por sete dias antes de ser realmente apagado. Se um agente precisar dele nesse período, o FileTomb avisa na hora que ele está no cemitério e informa seu número; `obit resurrect` o coloca de volta. No restante do tempo, fica fora do caminho.
- **Medo de um único `rm -rf`.** Agentes apagando uma pasta pessoal ou uma unidade inteira já não são uma hipótese. Com o guardião de exclusão ligado, `rm -rf`, `git clean` e `Remove-Item` são bloqueados e substituídos pelo comando `obit` equivalente. As coisas vão para o cemitério em vez de desaparecer. Desvios como `find -delete` e `xargs rm`, além de `wsl --unregister` e comandos destrutivos de dados do Podman / Docker / Compose, também são bloqueados.
- **Medo de o comando mudar no caminho.** Entre o comando pretendido pelo agente e o que roda ficam aspas e escapes do shell e, às vezes, um proxy que reescreve comandos. Um caractere perdido transforma `rm -rf "$OUT"/` em `rm -rf /`. O FileTomb verifica o caminho real antes de `obit rm` agir, recusa raízes de unidade, diretórios do sistema e o próprio perfil do usuário, e enterra todo o resto de forma restaurável. No Windows, o Codex passa por outro shell, então exclusões dentro de backticks ou substituições do shell também são bloqueadas.

## O que ele faz

- **Dê uma vida útil a arquivos e pastas.** `obit add debug.log 2h` enterra o item quando o tempo acaba. Use `--at` para escolher o momento, `extend` para prolongar ou `spare` para poupá-lo.
- **O agente decide o que entra.** `obit init` adiciona o FileTomb às instruções do agente (`OBIT.md`, Agent Skill e MCP são opcionais). O agente usa `obit mark` para dar vida útil a scripts, logs e capturas, usa `obit mktemp` para espaço temporário, `obit bury` para o que não tem certeza e registra arquivos `*.bak` deixados durante a edição.
- **Você pode adicionar os seus.** Clique com o botão direito em arquivos ou pastas no Explorer (Windows: menu **FileTomb** de primeiro nível no Windows 11 com Modo de Desenvolvedor ativo, sem privilégios de administrador), Ações Rápidas no Finder (macOS) ou Scripts / menus no Nautilus e Dolphin (Linux) para dar 1, 7 ou 30 dias ou enterrar agora; também é possível definir uma política para uma pasta como Downloads.
- **Registro automático quando você quiser.** Desligado por padrão, nada entra sozinho. Ao ligar em Settings, registra por regras (`.playwright-mcp/`, `test-results/`, `*.log`, `*.bak`, `*.orig` e `*~`) e pelas escritas vistas pelos hooks. Há modos graduado, totalmente automático e perguntar tudo. Dependências, saídas de build e caches nunca são registrados automaticamente, e arquivos rastreados pelo Git nunca são tocados. O processo residente cuida do registro automático após a gravação, então um arquivo novo pode levar um instante para aparecer em `obit list`.
- **Organização no fim da sessão.** Quando um agente está prestes a parar, o FileTomb lista os arquivos criados naquela sessão que ainda não foram classificados e pede que ele dê uma vida útil ou enterre scripts, logs e capturas, mantendo os entregáveis. No máximo uma vez por sessão.
- **Tudo que um agente apaga pode voltar.** Com o guardião ligado, `rm -rf`, `git clean`, `Remove-Item`, `wsl --unregister` e comandos destrutivos de Podman / Docker / Compose (`podman volume rm`, `podman system reset`, `docker compose down -v`, `docker rm -v`) são bloqueados: exclusões de arquivos recebem o `obit` equivalente rumo ao cemitério, e comandos de WSL e Podman orientam o backup seguro antes.
- **Enterre primeiro, exclua depois.** O cemitério mantém tudo por sete dias por padrão; `obit resurrect` devolve ao local original sem sobrescrever o que estiver lá. Com o limite opcional `[graveyard] max_size` (`obit config --max-size`), ao ultrapassar a capacidade as sepulturas mais antigas são excluídas primeiro, enquanto itens individuais maiores que o limite ficam seguros no lugar para sua revisão.
- **Arquivos são rastreados por identidade, não por nome.** Cada registro guarda o número de série do volume e o ID de arquivo de 128 bits, então arquivos renomeados ou movidos continuam sendo encontrados; outro arquivo no caminho antigo permanece intacto.
- **Claude Code e Codex.** `obit init` registra hooks e um Agent Skill; o servidor MCP é opcional e `--uninstall` remove apenas o que o FileTomb adicionou.
- **Fica na bandeja, como o Everything (Windows).** `obit init` inicia um ícone ao entrar. Dê um clique duplo no ícone no Windows (ou clique em Activate no Linux como KDE) para abrir a janela pequena diretamente; o clique direito mostra enterros recentes, ressuscita, pausa a limpeza automática e abre configurações. O Agendador de Tarefas do Windows fica como alternativa.
- **Uma janela pequena (Windows / macOS / Ubuntu 24.04 amd64).** Expiring, Graveyard, For you, Settings e Logs permitem ressuscitar arquivos, aprovar propostas, selecionar um dia inteiro no calendário para ações em lote e mudar configurações sem a linha de comando. Chinês e inglês, oito aparências.
- **Menu de contexto e datas de enterro.** No Windows 11 com Modo de Desenvolvedor ativo, o FileTomb registra uma extensão nativa para um menu **FileTomb** de primeiro nível (itens selecionados e fundo de pasta, sem UAC e removendo duplicatas do menu clássico); sem Modo de Desenvolvedor, recorre automaticamente ao menu clássico em “Mostrar mais opções” com atalho às configurações. Também disponível em Ações Rápidas do Finder (macOS) e Scripts do Nautilus / Dolphin (Linux). As datas aparecem no Explorer (atualizadas no idioma da interface) e como etiquetas nativas no Finder e no Dolphin sem mudar o nome real.
- **Contêineres Docker, Podman e nerdctl.** Dê vida útil a contêineres com `obit docker add <container> 3d`, `obit podman add <container> 3d` ou `obit nerdctl add <container> 3d` (containerd / Rancher Desktop); ao expirar eles são parados (`obit resurrect` inicia novamente) e só são removidos depois da retenção. Com o registro automático, contêineres autônomos iniciados por uma sessão do agente para o projeto também são registrados.
- **Volumes locais do Docker.** Use `obit mark --docker-volume cache 3d` (ou `add`) para enterrar `cache` em três dias, ou `obit bury --docker-volume -- cache` para enterrá-lo agora. Volumes nunca são registrados automaticamente. O FileTomb só trata os que você registra ou enterra explicitamente e não exclui imagens nem redes.
- **Políticas de pastas.** `obit watch Downloads 2w` enterra cada arquivo que chega ali duas semanas depois. Uma subpasta expirada apenas gera uma proposta e é enterrada após aprovação; a própria política também precisa de aprovação.

## Instalação

Windows 10 / 11, macOS e Linux (x64 e ARM64). Envie esta frase ao agente que você usa: ele instalará o FileTomb, conectará a si mesmo e parará quando a decisão for sua.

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
| Instalação | Scoop (`obituary`), WinGet (`winget install woodfishhhh.FileTomb`), o script `install.ps1` | Homebrew (`woodfishhhh/tap/obituary`), o script `install.sh` | o script `install.sh` |
| Verificação de vencimentos | processo residente na bandeja, Agendador de Tarefas como alternativa | agente launchd do usuário | timer `systemd --user`; crontab do usuário sem systemd |
| CLI, cemitério e ressurreição, registro automático opcional, guardião de exclusão, integração com agentes (hooks, Skill, MCP), contêineres Docker / Podman / nerdctl, políticas de pastas | sim | sim | sim |
| Bandeja, janela pequena, menus de contexto, datas de enterro no Explorer, atalhos do menu Iniciar e da área de trabalho | sim (menu de primeiro nível no Win11 em Modo Desenvolvedor, sem UAC; fallback clássico) | Janela pequena e ícone da barra de menus no macOS por DMG universal · Finder: Ações Rápidas, Etiquetas de data | Janela e bandeja no Ubuntu 24.04 amd64 (deb) · Nautilus: Scripts · Dolphin: menu, Etiquetas de data |
| Modo Lixeira | sim | somente cemitério | sim |

Com a supervisão de desktop ativa, a bandeja trata os vencimentos e uma tarefa independente verifica pendências a cada hora. Edições sem bandeja continuam verificando a cada cinco minutos.

Para instalar manualmente, atualizar e desinstalar, consulte o [guia de instalação](docs/install.en.md).

## Trocar o idioma

FileTomb oferece atualmente English e chinês simplificado. A CLI, a bandeja, a janela pequena e o menu do Explorer compartilham uma configuração.

- Troca temporária: defina OBIT_LANG=en ou OBIT_LANG=zh-CN antes de executar um comando.
- Salvar a opção: execute obit config --language en, obit config --language zh-CN ou obit config --language auto.
- Escolha automática: remova OBIT_LANG e mantenha ui.language = auto; o FileTomb verifica a configuração, LC_ALL, LC_MESSAGES, LANG e o idioma da interface do sistema.
- Abrangência: a saída da CLI voltada para pessoas, a bandeja, a janela pequena e o menu do Explorer seguem essa configuração. O texto de protocolo do Hook e do MCP continua em inglês e estável.

## Início rápido

Comandos comuns (substitua `<id>` pelo número do recibo de `obit add` ou `obit bury`, ou pelo número mostrado por `obit list` / `obit graveyard`):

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
