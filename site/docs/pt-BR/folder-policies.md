# Políticas de pastas

Uma política de pasta atribui uma vida útil a cada item que chega à pasta. Um exemplo comum é a pasta Downloads:

```powershell
obit watch C:\Users\you\Downloads 2w        # files that land in Downloads are buried two weeks later
obit watch C:\Users\you\Archive 30d --scope recursive --clean-empty-dirs --max-depth 8 --max-items 500 # opt-in recursive mode (adds --clean-empty-dirs for safe leaf empty-folder cleanup)
obit watch --list                           # folder policies, their exemptions and quiet periods
obit watch --remove C:\Users\you\Downloads  # remove a policy and the lifespans it registered
```

No macOS e no Linux, depois da aprovação, cada item diretamente na pasta tem seu próprio prazo, contado por padrão desde a primeira detecção. A pasta monitorada permanece protegida; subpastas vencidas só geram propostas, e arquivos temporários de download são ignorados.

Por padrão, um arquivo comum precisa ficar sem alterações por mais dez minutos após vencer. Se o tamanho ou a data de modificação mudar ou se o arquivo estiver aberto, a contagem recomeça. O Windows bloqueia gravações durante a movimentação. No macOS e no Linux, um processo ainda pode abrir o arquivo entre a verificação e a renomeação.

O modo automático precisa verificar todos os processos do proprietário do arquivo. Só pode ignorar processos inacessíveis de outros usuários, inclusive root, quando o arquivo é seu e nem o grupo nem os demais têm permissão de escrita. Use `propose` para revisar cada arquivo. A aprovação aceita lacunas na lista de processos. Se o arquivo estiver comprovadamente aberto, ele permanece no lugar e o motivo é exibido.

Para aprovar cada arquivo, defina `file_expiry = "propose"` em `[watch]`. Consulte `obit proposals` e aprove com `obit approve <ID>`. Subpastas vencidas continuam gerando propostas e permanecem no local mesmo após aprovação no macOS e no Linux.

```sh
obit watch "$HOME/Downloads" 2w
```

## Como a política funciona

- **A política precisa da sua aprovação.** `obit watch` cria uma proposta. Ela entra em vigor quando você executa `obit approve` ou aprova a proposta na página “Para você” da janela.
- **O arquivo precisa ficar dez minutos sem alterações.** Ele só é enterrado se a vida útil tiver expirado e não houver alterações nos últimos dez minutos.
- **Cada subpasta tem uma proposta separada.** Quando a vida útil da subpasta expira, o FileTomb apenas cria uma proposta. Ela só é enterrada depois da sua aprovação.
- **Alterar o prazo vale apenas para arquivos novos por padrão (recalcular itens existentes é opcional).** Ao mudar a duração ou a base de idade de uma política de pasta, os itens existentes mantêm a data original. Para recalcular também os itens ativos existentes, marque a caixa nas Configurações (se houver prazos encurtados, uma prévia com as quantidades pede confirmação antes de salvar) ou passe `--apply-existing` na CLI (aplicado após a aprovação). Itens prorrogados manualmente nunca são sobrescritos, arquivos encurtados mantêm pelo menos 10 minutos de espera e subpastas continuam exigindo aprovação.
- **Proteger subpastas específicas (`--ignore-dir`).** Passe caminhos relativos, caminhos absolutos dentro da pasta monitorada ou padrões estilo `.gitignore` (como `deps`, `/top-only`, `android/ndk/deps`, `cache/*/deps`, `**/vendor`; passe `""` para limpar), ou escolha subpastas no aplicativo em “Protection & filters”. Os diretórios correspondentes e tudo dentro deles ficam fora da varredura e nunca são enterrados pela política, enquanto as pastas pai são percorridas de forma transparente para que irmãos continuem expirando normalmente. Adicionar pastas protegidas vale na hora; remover pede confirmação. Não bloqueia um `obit bury` ou `obit mark` explícito.
- **Área de Trabalho/Capturas, pastas de apps, filtros e varredura assíncrona.** Além de Downloads, Área de Trabalho (que isenta atalhos `.lnk`, `.url`, `.desktop`, `.appref-ms` e metadados `desktop.ini`, `.DS_Store`, `Thumbs.db`) e Capturas de tela, o app descobre em modo somente leitura pastas de recebimento frequentes (pastas mensais do WeChat `FileStorage/File` e `xwechat_files/*/msg/file`, QQ `FileRecv`, gravações `Captures`, Telegram Desktop, Feishu/Lark, excluindo bancos de conversas e configurações). Use `--ignore-ext`, `--only-ext`, `--min-size` e `--max-size` para filtrar extensões e tamanhos; adicionar uma política em uma pasta grande salva imediatamente e varre em segundo plano sem travar a janela (cancelando na hora se removida).
- Remover uma política cancela as vidas úteis que ela registrou.

## Base de idade e escopo de varredura

- **Acompanhamento por itens diretos (unidades de nível superior)**: Por padrão, uma política de pasta registra e conta o prazo de cada arquivo ou subpasta direta dentro da pasta monitorada como uma unidade isolada (`--scope top-level`). Apenas pastas pai acima de uma subpasta protegida (`--ignore-dir`) são percorridas de forma transparente para que os demais itens irmãos continuem expirando normalmente.
- **Modo recursivo opcional e limpeza segura de pastas vazias (`--scope recursive` / `--clean-empty-dirs`)**: Quando você quiser prazos individuais para cada arquivo aninhado, passe `--scope recursive` (ou selecione Subpastas recursivas em Settings → Cleanup & policies), com `--max-depth` (1–8, padrão 8) e `--max-items` (1–1000, padrão 500). Ao atingir o teto, uma janela deslizante prioriza os arquivos modificados há mais tempo e admite novos lotes conforme os antigos são enterrados; a varredura ignora estritamente repositórios `.git` e worktrees aninhados (se a própria raiz da política estiver dentro de um repositório Git, ignora apenas `.git` e arquivos rastreados pelo Git), links simbólicos/junctions/reparse points, outras políticas e cemitérios. Por padrão apenas arquivos são gerenciados; com `--clean-empty-dirs` (ou a opção nas Configurações), apenas **subpastas folha vazias** (sem subpastas, sem `desktop.ini` de ícone personalizado e sem arquivos reais, permitindo apenas `.DS_Store` / `Thumbs.db` de link único e ≤ 1 MiB) são acompanhadas a partir de `EmptySince` (primeiro instante contínuo em que são vistas vazias), agrupadas em um único cartão de aprovação por política, retiradas automaticamente se voltarem a ter conteúdo antes da aprovação e limpas de baixo para cima um nível por ciclo. Mudar o escopo, ativar limpeza de pastas vazias ou aumentar limites exige confirmação; usar recursos recursivos faz backup do registro antes de atualizá-lo para v20 (quem não usa permanece em v18/v19).
- **Diferença entre `first-seen` e `modified`**: O padrão `first-seen` (a partir da primeira detecção) faz a contagem regressiva desde quando o FileTomb encontra o item; **edições posteriores em um arquivo ou alterações dentro de uma subpasta não adiam o prazo** (arquivos comuns ainda aguardam 10 minutos sem alterações após vencer, e subpastas vencidas aguardam sua aprovação). Se você quiser que pastas ativas editadas com frequência sejam estendidas automaticamente, escolha `modified` (desde a última alteração, ou `--age modified` na CLI).
- **Ressurreição segura multiplataforma**: Enterros de políticas recursivas reconstroem com segurança pastas pai removidas no Windows, macOS e Linux. Registros não recursivos mantêm intacta a verificação estrita dos inodes originais em toda a cadeia, enquanto registros recursivos com âncora verificada da raiz da política (`WatchRootID`) reconstroem pais ausentes via `openat`/`mkdirat` e checagem de mesmo volume apenas quando a raiz está íntegra, nenhum ancestral ausente era symlink, a profundidade é ≤ 8 e o Guard permite, revalidando logo antes da renomeação atômica. A ressurreição em lote restaura pastas antes de arquivos, e restaurar uma pasta monitorada puramente vazia sobre um diretório comum existente reutiliza o diretório e limpa a sepultura vazia (pastas com arquivos reais ou `desktop.ini` mantêm a proteção `(resurrected)`).

## Por que não existe um modo por último acesso (`atime`)? {#why-not-atime}

A segurança vem em primeiro lugar, por isso o FileTomb opta explicitamente por não oferecer contagem baseada no horário de último acesso do sistema de arquivos (`atime`):

- **O Windows desativa a atualização de horário de acesso por padrão**: Em volumes NTFS maiores, o Windows 10 e o 11 mantêm `LastAccessTime` desativado por padrão, fazendo com que dependências ou arquivos usados todos os dias mantenham a data de download de meses atrás e acabem marcados por engano para limpeza.
- **Outras plataformas e verificações em segundo plano distorcem o `atime`**: Opções comuns de montagem no Linux como `relatime` / `noatime` e atualizações preguiçosas do APFS no macOS não gravam o acesso a cada leitura, enquanto antivírus, indexadores de busca e miniaturas podem alterar o `atime` sem você abrir o arquivo.
- **Alternativa mais segura**: Para caches ou pastas de dependências (como Gradle, Maven ou npm), combine `modified` com subpastas protegidas (`--ignore-dir`) para isentar diretórios essenciais de dependências e deixe a coleta granular de cache interno a cargo da própria ferramenta de build.

## Datas no Explorador de Arquivos {#dates-in-explorer}

Em Downloads, na Área de Trabalho e nas pastas com uma política, o Explorador exibe os itens monitorados como “name (11-13 burial)”. O nome real do arquivo não muda. O rótulo segue o idioma da interface do FileTomb: em chinês simplificado, aparece como “name（11-13 下葬）”; nos demais casos, fica em inglês.

- As datas vêm do arquivo oculto `desktop.ini` da pasta.
- Na seção `[explorer]` de `config.toml`, use `enabled = false` para ocultar as datas ou `everywhere = true` para exibi-las em todos os locais.
- Ao remover uma política de pasta, podar subpastas ignoradas (`--ignore-dir`) ou rejeitar uma proposta associada, os avisos `desktop.ini` do Explorador, atributos somente leitura e etiquetas do Finder/Dolphin são limpos na hora, sem esperar o próximo ciclo em segundo plano.
- **Etiquetas desativadas em políticas recursivas**: Para evitar tempestades de escrita de `desktop.ini` / xattr em árvores profundas e impedir que um `desktop.ini` do próprio FileTomb trave a detecção de pastas vazias, `--scope recursive` desativa etiquetas no Explorador, Finder e Dolphin (limpando etiquetas antigas ao migrar para recursivo); consulte as datas no Calendário, `obit list` e `obit watch --list`.
- O Explorador mantém as visualizações de pasta em cache. Depois de prolongar a vida útil, a mesma janela pode mostrar a data anterior por até um minuto.

O Finder e o Dolphin mostram a data de enterro em uma etiqueta, sem mudar o nome do arquivo. Prolongar o prazo atualiza a data. Ao encerrar o acompanhamento ou desinstalar, somente as etiquetas adicionadas pelo FileTomb são removidas. No Nautilus, consulte `obit list`.
