# Janela, bandeja e menu de contexto

Você pode ressuscitar arquivos, aprovar propostas e alterar as configurações sem usar a linha de comando.

## O que cada uma das três plataformas oferece

A janela, o ícone da bandeja e as notificações de desktop existem no Windows, no macOS e no Ubuntu 24.04. A edição de desktop para Ubuntu 24.04 é, por enquanto, uma versão de pré-lançamento; outras distribuições Linux não têm edição de desktop e usam a linha de comando.

| | Windows | macOS | Ubuntu 24.04 |
| --- | --- | --- | --- |
| Janela | `obit-gui.exe`, só x64 | `FileTomb.app` (migra facilmente do `Obituary.app`), universal para Intel e Apple Silicon | um pacote `.deb`, só amd64 |
| Ícone | área de notificação | barra de menus | ícone na bandeja; exige um desktop que ofereça StatusNotifierItem |
| Ícone no login | ativado por padrão após `obit init` | interruptor em Settings | interruptor em Settings |
| Verificação de expiração | processo residente do ícone | LaunchAgent | systemd |
| Notificações de desktop | sim | sim | sim |
| Menu de contexto | no Explorador de Arquivos | Finder: Ações Rápidas | Nautilus: Scripts · Dolphin |
| Etiquetas de data | sim | Finder | Dolphin |
| Modo Lixeira | sim | sim (Lixo do macOS) | sim |
| Instalado com | o instalador `.exe`, script de instalação, Scoop, WinGet ou arquivo compactado | o DMG universal (`FileTomb-<versão>-darwin-universal.dmg`) | o `.deb` |
| Primeira abertura | um instalador `.exe` ou arquivo baixado pelo navegador pode gerar um aviso do SmartScreen | exige aprovação manual, veja [abaixo](#primeira-abertura-de-um-app-sem-assinatura) | abre direto |
| Requisitos | o runtime do WebView2 | a 1.6.0 exige macOS 26 (corrigido na 1.6.1) | GTK 3 e WebKitGTK 4.1, instalados pelo apt |

O Windows usa uma tarefa no logon, o macOS usa um LaunchAgent do usuário e o Linux usa um serviço systemd do usuário na sessão gráfica. Depois de uma falha, o sistema aguarda 60 segundos para reiniciar; na terceira falha em 15 minutos, para de tentar.

Com a supervisão de desktop ativa, a bandeja trata os vencimentos e uma tarefa independente verifica pendências a cada hora. Sem supervisão da bandeja para esse diretório de dados, a tarefa é executada a cada cinco minutos.

No Windows, uma tarefa antiga só é migrada se corresponder à definição criada para essa instalação. O original é guardado para reversão; tarefas alteradas ou desativadas permanecem como estão.

## Janela pequena e ícone da barra de menus no macOS

Baixe o DMG universal (`FileTomb-<versão>-darwin-universal.dmg`) e o `checksums.txt` da página da versão, confira o SHA-256, abra o DMG e arraste `FileTomb.app` para o atalho `Applications` incluído (ou para `~/Applications`; atualizações migram automaticamente do `Obituary.app` e dos rótulos antigos do LaunchAgent), ejete o DMG e abra o app a partir da pasta de Aplicativos. Se executado direto de `/Volumes/` ou de um caminho isolado somente leitura (App Translocation), o banner de integridade orienta mover o app para `/Applications` ou `~/Applications` antes de ativar a inicialização ou atualizações.

O app contém a janela, o ícone da barra de menus e os programas `obit` e `obitd` que o acompanham. A barra de menus exibe um indicador discreto (`· N`) quando há itens pendentes, e clicar em uma notificação do macOS abre diretamente a página correspondente no `FileTomb.app` (próximos, decisões ou cemitério). Ativar a inicialização no login instala o LaunchAgent do usuário; se o item em segundo plano estiver desativado em Ajustes do Sistema → Geral → Itens de Início e Extensões, o FileTomb registra o motivo em `obitd.log`, inicia o ícone da barra de menus diretamente na sessão atual e diferencia “item de início desativado” de “processo parado” no diagnóstico.

A atualização atômica no app (verifica o SHA-256 do DMG e reverte automaticamente se falhar) exige permissão de escrita na pasta onde o app está: contas administradoras podem atualizar diretamente em `/Applications/FileTomb.app`, enquanto contas padrão devem usar `~/Applications/FileTomb.app`. Se as Ações Rápidas do Finder estiverem instaladas, a atualização também renova automaticamente os caminhos dos `.workflow` no idioma atual.

- **Ações Rápidas do Finder e permissões TCC**: o menu de contexto registra Ações Rápidas nativas do Finder (`com.apple.Automator.quickAction`), atualiza o cache de serviços automaticamente e exibe notificação com o resultado. Quando o macOS TCC restringe Mesa, Downloads, Documentos ou volumes externos, o Radar de Espaço e o `obit doctor` destacam as pastas bloqueadas com atalho direto para Privacidade e Segurança.
- **CLI no terminal (`obit`)**: o binário `obit` embutido não entra no `PATH` padrão e o FileTomb nunca altera seu `.zshrc`; em Settings → About há um comando `ln -sf` copiável em um clique para criar o link simbólico em `~/.local/bin/obit`.

Instale a tarefa independente com `obit daemon enable`. Fechar a janela ou sair pelo ícone da barra de menus não desativa a tarefa.

Remover `FileTomb.app` mantém seus dados no diretório padrão `~/Library/Application Support/obituary/`: `store.json` contém o registro, `config.toml` guarda as configurações e `graveyard/` contém os arquivos enterrados nesse volume.

### Primeira abertura de um app sem assinatura

A versão não tem assinatura Developer ID nem notarização, então o macOS a barra na primeira vez. Depois de confirmar que o download veio de uma página de versões confiável e de conferir o SHA-256, abra o app normalmente uma vez. Se o sistema disser que não consegue verificar o desenvolvedor, abra Ajustes do Sistema, depois Privacidade e Segurança, encontre FileTomb no fim da página, escolha “Abrir Mesmo Assim”, confirme mais uma vez e abra o app de novo. Não desative o Gatekeeper globalmente por causa disso nem apague o atributo de quarentena de forma recursiva. Se o sistema informar que o app está danificado ou contém malware, ou que uma política da empresa proíbe abri-lo, pare por aí.

### A 1.6.0 exige macOS 26

A janela do macOS na 1.6.0 exige o macOS 26. No macOS 15 e anteriores, o sistema diz que o app não é compatível com esta versão e ele não abre. Isso está corrigido na 1.6.1.

## Ubuntu 24.04 (amd64)

Baixe o pacote de desktop `obituary_<versão>_linux_amd64.deb` e o `checksums.txt` da página da versão. No diretório de download, execute os comandos abaixo, trocando `VERSION` pela versão que você baixou; o pacote só é instalado se a verificação for bem-sucedida:

```bash
file=obituary_VERSION_linux_amd64.deb
grep -F "  $file" checksums.txt | sha256sum --check --strict - && sudo apt install "./$file"
```

Depois, abra o FileTomb pela lista de aplicativos. A janela usa GTK 3 e WebKitGTK 4.1, e o apt os instala junto com o pacote. Os programas ficam em `/usr/libexec/obituary/`, que não está no seu PATH; para usar `obit` em um terminal, instale a linha de comando separadamente com o script de instalação.

A bandeja precisa de um desktop que ofereça StatusNotifierItem, e o GNOME não oferece por padrão. Ali você abre a mesma janela pela lista de aplicativos, sem nenhuma extensão, mas não há ícone na bandeja. Em desktops que enviam `Activate` pelo StatusNotifierItem (como o KDE), um clique esquerdo no ícone abre a janela diretamente e o clique direito abre o menu. Para que o ícone apareça no seu próximo login, ative “Start the tray at sign-in” em Settings; desativá-lo apaga a entrada de inicialização que o FileTomb escreveu. Para desinstalar, veja [Desinstalação](./uninstall).

## Bandeja do sistema

`obit init` configura o ícone da bandeja para aparecer no login. O ícone é carregado na memória sem gravar arquivos temporários em `%TEMP%`, aguarda a barra de tarefas do Explorador ficar pronta na inicialização e usa sincronização de escritor único quando o Explorador reinicia, evitando ícones em branco ou inicializações travadas no Windows 10/11. Um clique duplo com o botão esquerdo no ícone abre ou foca a pequena janela diretamente, e o clique direito abre o menu da bandeja. No menu, você pode:

- ver os itens enterrados recentemente e clicar em um deles para ressuscitá-lo;
- consultar itens que expiram nas próximas 24 horas;
- abrir o Space Checkup (vai direto para o Space Radar na janela, `--page radar`);
- pausar ou retomar a limpeza automática;
- abrir a janela com “Open FileTomb” (uma notificação explica o problema se `obit-gui.exe` não estiver na mesma pasta que `obitd.exe`);
- sair da bandeja sem interromper a tarefa agendada.

## A pequena janela

`obit-gui.exe` tem cinco páginas principais: Expiring, Graveyard, For you, Settings e Logs. A entrada “FileTomb” no menu Iniciar, o atalho da área de trabalho, um clique duplo no ícone da bandeja e “Open FileTomb” no menu da bandeja abrem a mesma janela. Em instalações novas, um assistente inicial de 30 segundos já marca o menu de contexto, a bandeja no login e uma política de 30 dias para Downloads (com 14 dias opcionais para Área de Trabalho); usuários existentes pulam essa etapa.

- **Cinco abas em Settings com links diretos**: Settings está organizado em cinco abas (General, Cleanup & policies, Integration, Advanced & AI, About) com navegação por teclado, memória de aba na sessão, indicadores de atualização ou menu clássico e links diretos a partir de avisos e For you que destacam a seção alvo. As verificações de sistema (menu de contexto, inicialização automática, atalhos e estado de pausa) são isoladas entre si para que uma falha isolada exiba um aviso na própria linha sem travar toda a página no esqueleto de carregamento (com botão de tentar novamente em falhas de leitura e o interruptor de pausa desativado como desconhecido em caso de erro), enquanto entradas antigas de `Run` no Windows sem aspas e com espaços são reconhecidas e normalizadas ao alternar.
- **Verificação Space Radar**: abra o **Space Radar** (somente leitura, limitado a 3 s / 5.000 entradas) pelo início, estados vazios, assistente inicial, barra do cemitério ou menu da bandeja (`--page radar`). A janela adapta sua altura em telas baixas ou com zoom mantendo a lista rolável sem cortar os botões do rodapé e oculta os resumos quando a leitura falha. Ele analisa Downloads, Área de Trabalho, Capturas de tela, pastas de recebimento detectadas (subpastas mensais do WeChat 3.x/4.x, QQ `FileRecv`, gravações `Captures`, Telegram Desktop, Feishu/Lark, excluindo estritamente bancos de conversa e caches), arquivos originais provavelmente já extraídos e itens `%TEMP%` sem uso há 7 dias (opcional), respeitando filtros aprovados para definir 7 dias de prazo ou enterrar em um clique com 7 dias de recuperação.
- **Autodiagnóstico do residente**: fica invisível quando tudo está saudável e exibe um banner compacto com diálogo de recuperação em um clique se o daemon parar, a inicialização automática ou a bandeja estiver desligada, alguma pasta monitorada sumir ou o cemitério tiver alertas de espaço, permissão ou registro, sem apagar arquivos pessoais ou sepulturas.
- **Registro automático**: a barra superior da página inicial mostra “Auto registration: off” ou “on”. Clique nela para abrir Settings → Advanced & AI. No topo de For you ou em Settings você pode desativar o registro (padrão: só entra o que você e o agente registram), usar o modo em camadas, deixar tudo automático ou perguntar sempre. Veja [O que é registrado](./auto-register). A seção “Handled automatically”, mais abaixo, lista os itens registrados sem perguntar. Um clique desfaz o registro (a contagem para e o item fica no lugar) ou estende a vida útil.
- **Varredura assíncrona em segundo plano e escopo recursivo opcional**: adicionar uma política para uma pasta grande em Settings → Cleanup & policies salva imediatamente e varre em segundo plano com progresso ao vivo sem travar a janela (cancelando na hora se você remover a política). Alterne para **Recursive subfolders** quando arquivos aninhados precisarem de prazos próprios (profundidade 1–8, limite 1–1000 e limpeza opcional de pastas vazias protegendo `desktop.ini`; etiquetas do gerenciador de arquivos ficam desativadas), com orientações claras para restringir usando `IgnoreDirs` / `OnlyExts`.
- **Enterros com falha e limpeza de discos ausentes**: se um item expirar e não puder ser enterrado, por exemplo porque outro programa mantém o arquivo aberto, ele aparecerá em “Burials that failed” na página For you, com o motivo e a hora da próxima tentativa. O FileTomb aumenta o intervalo entre as tentativas. Depois de repetidas falhas, ele espera sua decisão: “Retry” tenta de novo agora; “Stop tracking” encerra o acompanhamento e deixa o item no lugar. Quando uma unidade removível é desconectada ou uma pasta do cemitério deixa de existir no disco, For you e Graveyard exibem o cartão **Missing disk or grave**: reconecte um disco desconectado temporariamente e clique em **Refresh status** para retomar o reconhecimento automático, ou clique em **Confirm disk removed & clear record** somente quando a unidade ou pasta tiver sido removida de forma permanente (o FileTomb revalida em tempo real sob bloqueio que ela está ausente no disco antes de limpar o registro).
- **Barra de estatísticas do cemitério, limite de capacidade, paginação e resumo mensal**: a barra de estatísticas de Graveyard separa métricas dos botões de ação para se adaptar a janelas estreitas, oferece ordenação no servidor e paginação “Carregar mais” (Load more) além das primeiras 200 sepulturas, e traz o **Monthly Review** e o cartão **Space Freed** 100% locais, sem rede e sem nomes de arquivo ou caminhos (exportação SVG/PNG ou cópia em texto). Em Settings → Cleanup & policies você pode definir um limite de capacidade do cemitério (predefinições ou valor personalizado); antes de reduzir o limite, uma prévia mostra as sepulturas que serão excluídas para confirmação. Com o limite ativo, Graveyard exibe uma barra de uso e itens individuais maiores que o limite permanecem no lugar em For you para que você possa excluí-los permanentemente, prorrogá-los, parar de acompanhá-los ou aumentar o limite.
- **Cartões agregados por política e aprovação em lote (“Approve all”)**: pastas ou diretórios vazios expirados da mesma política são reunidos em um único cartão por política (expansível até 200 itens com botão “Manter” individual), e quando houver duas ou mais propostas aprovaveis em For you → Proposals (incluindo propostas de enterro de pastas expiradas, excluindo itens acima da cota e contêineres indisponíveis), o botão “Approve all” aparece à direita do cabeçalho: um diálogo lista exatamente o snapshot revisado e destaca quantas pastas expiradas irão para o cemitério imediatamente (recuperáveis durante a retenção), valida cada item pelas mesmas checagens de segurança e resume eventuais falhas parciais mantendo o que foi aprovado.
- **Contêineres e gestão de `.obitrules`**: com o Docker ou o Podman parado, o botão de aprovação da proposta de contêiner correspondente fica indisponível. O cartão explica o motivo. Você poderá aprovar quando o motor iniciar. Ao confiar em um arquivo `.obitrules`, você aprova exatamente a versão mostrada na janela; se um `.obitrules` já confiado tiver sido removido do disco (“File removed”), clique em **Remove record** para limpar o registro antigo com segurança e atualizar na hora as contagens na bandeja e em For you.
- **Ressurreição e quatro idiomas de interface**: após ressuscitar um item, a notificação permite abrir a pasta de destino no Explorador. A janela, a bandeja e o menu de contexto suportam English (`en`), 简体中文 (`zh-CN`), 繁體中文 (`zh-TW`) e 日本語 (`ja`) seguindo `[ui] language` em `config.toml` (`auto` segue o idioma do sistema), ou diretamente em Settings → General.
- A janela só está disponível em x64 e exige o runtime do WebView2. Ele já faz parte do Windows 11 e está presente na maioria dos computadores com Windows 10.

### Atualizações

Para instalar uma versão estável mais recente, abra Settings → About. O FileTomb fecha a janela e a bandeja, atualiza pelo mesmo canal usado na instalação (instalador gráfico `.exe`, Scoop, WinGet ou script) e tenta abrir a bandeja e a janela novamente. A mesma página exibe eventuais falhas e os caminhos dos logs.

Uma cópia que você extraiu manualmente também é atualizada no lugar; o botão diz “Download and restart to update”. O FileTomb baixa a versão do GitHub (do espelho da China continental se o GitHub não responder em dez segundos), confere o SHA-256 e só então fecha a janela e substitui os programas do próprio FileTomb nessa pasta (`obit`, `obitd`, `obit-gui` e `filetomb-shell.dll`). Os demais arquivos da pasta ficam como estão, e PATH e o menu Iniciar não são alterados. Os programas anteriores ficam um dia em uma pasta oculta `.obituary-update-…` no mesmo lugar e depois vão para o cemitério, de onde ainda podem ser ressuscitados; se qualquer etapa falhar, inclusive um novo `obit` que não inicia, a versão anterior é restaurada. É preciso uma versão estável (não uma compilação de desenvolvimento), todos os programas da versão na pasta como arquivos comuns e uma pasta em que o usuário atual possa gravar sem permissões de administrador. Se alguma condição não for atendida, a página informa qual, e você ainda pode baixar a nova cópia na página de versões. No terminal, `obit update --apply` faz o mesmo. “What changed” mostra as notas no idioma da janela, ou em inglês quando não há tradução.

### Oito temas

Escolha o tema em Settings → General → Appearance. A mudança é imediata e afeta apenas a aparência da janela neste computador. O tema padrão **Calendário** conta com alternância de modo **Claro / Escuro / Sistema** com o mesmo layout ao lado do botão de atualizar no topo (com transição circular que respeita `prefers-reduced-motion`) e seletor de três estados em Appearance; os outros sete temas mantêm suas paletas fixas.

| Tema | Descrição |
|---|---|
| Calendário | Uma coluna por dia. Cada arquivo aparece na data do enterro ou da exclusão permanente. Arraste-o para uma data posterior para prolongar a vida útil, ou clique no cabeçalho de um dia para selecionar todos os itens e prolongar, enterrar, ressuscitar ou excluir definitivamente em lote pela barra inferior (com confirmações separadas). Quatro ou mais itens da mesma política recursiva em uma coluna recolhem-se em uma cápsula de grupo (com seleção em grupo, ações em lote ou expansão) junto a limites de renderização por coluna para manter listas de 500–1.000 itens fluidas. Arraste as bordas das colunas para ajustar a largura de cada coluna por visualização (110–480 px), dê clique duplo na alça do cabeçalho para redefinir uma coluna, use `Shift+arrastar` para ajustar todas juntas ou `Shift+clique duplo` para redefinir todas; colunas largas revelam nomes completos e colunas estreitas preservam prefixos, extensões e emojis ZWJ sem cortar caracteres CJK iniciais. |
| Uma linha | Uma única linha de entrada, só pelo teclado: encontre o arquivo e pressione Enter para ressuscitá-lo ou prolongar a vida útil. |
| Túnel | Um túnel do tempo em 3D. Quanto mais perto o arquivo, mais cedo ele expira. Role para percorrer as datas. |
| Vigília | Uma luz por arquivo sobre fundo escuro. Quanto mais fraca a luz, mais próximo o vencimento. |
| Obituários | Página de obituários de jornal, com colunas em fonte serifada e um carimbo ao ressuscitar um arquivo. |
| Horizonte | Arquivos monitorados acima do solo, cemitério abaixo. |
| Mica | Visual nativo do Windows 11 com barra lateral. |
| Noite | Tema escuro e discreto com barra superior. |

## Menu de contexto

`obit init` instala por padrão o menu de contexto do Explorador de Arquivos, apenas para o usuário atual. Clique com o botão direito em um arquivo ou pasta, escolha “Add to FileTomb” e selecione:

- **1 dia / 7 dias / 30 dias**: o item é enterrado quando o prazo termina. Você pode usá-lo normalmente até lá.
- **Poupar (manter para sempre / Spare)**: cancela a contagem atual e protege o arquivo contra limpezas futuras das políticas de pastas.
- **Bury now (recoverable)**: envia o item ao cemitério imediatamente. É possível ressuscitá-lo durante o período de retenção (7 dias por padrão).

Você pode selecionar vários arquivos e adicioná-los de uma vez. A notificação informa quantos entraram, quando serão enterrados e quantos falharam. No Windows 11 com o Modo de Desenvolvedor ativado, `obit init` registra a entrada “FileTomb” diretamente no primeiro nível do menu de contexto sem privilégios de administrador (tanto para arquivos/pastas selecionados quanto para o fundo da pasta, removendo automaticamente entradas clássicas duplicadas). Quando o Modo de Desenvolvedor está desativado, o menu volta automaticamente ao modo clássico (“Mostrar mais opções” ou Shift+botão direito), e as Configurações trazem um atalho direto para as opções de desenvolvedor do Windows para ativar e atualizar o menu. `obit init --dry-run` lista cada entrada com o comando correspondente; `obit doctor` verifica se a instalação está correta.

Se após uma atualização todos os rótulos do menu do Explorer estiverem em outro idioma compatível, o menu continua funcionando. `obit doctor` mostra um aviso informativo (JSON: `installation: label-language-mismatch`). Execute `obit init --context-menu --yes` para aplicar o idioma atual da interface.

No Finder, use Ações Rápidas; no Nautilus, Scripts → FileTomb. O Dolphin passa o mesmo destino para uma área vazia e para uma única pasta selecionada; nenhum dos dois casos oferece ações do FileTomb. No Dolphin, o submenu aparece para um arquivo ou para uma seleção múltipla, e uma política exige pelo menos duas pastas selecionadas. Para uma única pasta selecionada, use a linha de comando ou o Nautilus. Atualize um menu existente com `obit init --context-menu --yes`.

## Ícones e menus

`obit init` configura todos os itens abaixo por padrão. Cada um tem seu próprio controle em Settings → Integration → Icons and menus:

| Opção | O que controla |
|---|---|
| Ícone da bandeja | FileTomb na área de notificação. A limpeza continua mesmo com o ícone oculto. |
| Ícone da barra de tarefas | Se a janela ocupa um espaço na barra de tarefas enquanto está aberta. |
| Menu Iniciar | Entrada “FileTomb” no menu Iniciar. |
| Atalho da área de trabalho | “FileTomb” na área de trabalho. |
| Menu de contexto | Entrada “Add to FileTomb” no Explorador de Arquivos. |

Se você não os quiser na instalação, acrescente `obit init --no-context-menu` para omitir o menu de contexto ou `--no-shortcuts` para omitir os atalhos do menu Iniciar e da área de trabalho. As mesmas opções valem na desinstalação: `obit init --uninstall --no-shortcuts` mantém os atalhos existentes e remove o restante como de costume, e `--no-context-menu` faz o mesmo com o menu de contexto.

Veja [Políticas de pastas](./folder-policies#dates-in-explorer) para saber como as datas de enterro aparecem no Explorador.
