# Política de assinatura de código

A [SignPath.io](https://about.signpath.io/) fornece o serviço de assinatura de código gratuitamente. O certificado é fornecido pela [SignPath Foundation](https://signpath.org/).

## O que é assinado

- Os executáveis `obit.exe`, `obitd.exe` e `obit-gui.exe` incluídos nos arquivos compactados de cada versão.
- O fluxo de publicação no GitHub Actions ([`release.yml`](https://github.com/woodfishhhh/obituary/blob/main/.github/workflows/release.yml)) compila esses programas automaticamente, usando apenas commits deste repositório que tenham uma tag. Os scripts de compilação e a configuração de CI ficam no mesmo repositório.
- Cada solicitação de assinatura precisa da aprovação manual de uma das pessoas listadas abaixo.
- Em Propriedades → Detalhes, os programas exibem o nome do produto “FileTomb 文件墓碑” e a versão.

## Assinatura ad-hoc no macOS e verificação SHA-256

- O DMG universal para macOS (`FileTomb-<versão>-darwin-universal.dmg`) e o `FileTomb.app` usam atualmente assinatura ad-hoc (`codesign --sign -`), sem certificado Apple Developer ID nem notarização.
- Antes de abrir ou atualizar, baixe o `checksums.txt` da mesma página de versão e confira o SHA-256 do DMG com `shasum -a 256 -c`; a atualização atômica no app realiza a mesma validação automaticamente.
- Na primeira abertura, autorize o app em Ajustes do Sistema → Privacidade e Segurança → Abrir Mesmo Assim (veja o [guia de desktop](desktop#primeira-abertura-de-um-app-sem-assinatura)). Como o CDHash de uma assinatura ad-hoc muda a cada compilação, o macOS pode pedir nova confirmação das permissões TCC de pastas após uma atualização.

## Funções da equipe

| Função | Membros |
| --- | --- |
| Responsáveis por integrar e revisar alterações | [woodfishhhh](https://github.com/woodfishhhh) |
| Responsáveis por aprovar assinaturas | [woodfishhhh](https://github.com/woodfishhhh) |

Um mantenedor revisa cada alteração enviada por alguém de fora da equipe antes de integrá-la. Todos os membros usam autenticação multifator no GitHub.

## Privacidade

É possível desativar separadamente as estatísticas de uso e a verificação automática de atualizações. Consulte a [política de privacidade](privacy).
