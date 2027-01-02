# Política de firma de código

[SignPath.io](https://about.signpath.io/) ofrece la firma de código de forma gratuita. [SignPath Foundation](https://signpath.org/) proporciona el certificado.

## Lo que se firma

- Los ejecutables `obit.exe`, `obitd.exe` y `obit-gui.exe` incluidos en los archivos comprimidos de cada versión.
- El flujo de publicación de GitHub Actions ([`release.yml`](https://github.com/woodfishhhh/obituary/blob/main/.github/workflows/release.yml)) compila estos programas automáticamente y solo a partir de commits etiquetados de este repositorio. Los scripts de compilación y la configuración de CI se encuentran en el mismo repositorio.
- Cada solicitud de firma requiere la aprobación manual de una de las personas que figuran a continuación.
- En Propiedades → Detalles figuran el nombre del producto «FileTomb 文件墓碑» y la versión.

## Firma ad-hoc en macOS y verificación SHA-256

- El DMG universal de macOS (`FileTomb-<versión>-darwin-universal.dmg`) y `FileTomb.app` utilizan actualmente firma ad-hoc (`codesign --sign -`), sin certificado Apple Developer ID ni notarización.
- Antes de abrir o actualizar, descarga `checksums.txt` de la misma página de versión y verifica el resumen SHA-256 del DMG con `shasum -a 256 -c`; la actualización atómica integrada aplica la misma comprobación automáticamente.
- En el primer inicio, aprueba la app en Ajustes del Sistema → Privacidad y seguridad → Abrir igualmente (ver [guía de escritorio](desktop#primer-inicio-de-una-app-sin-firma)). Como el hash de la firma ad-hoc cambia en cada compilación, macOS puede pedir confirmar de nuevo los permisos TCC de carpetas tras una actualización.

## Funciones del equipo

| Función | Miembros |
| --- | --- |
| Responsables de incorporar y revisar cambios | [woodfishhhh](https://github.com/woodfishhhh) |
| Responsables de aprobar las firmas | [woodfishhhh](https://github.com/woodfishhhh) |

Un mantenedor revisa cada cambio que envía una persona ajena al equipo antes de integrarlo. Todos los miembros usan autenticación multifactor en GitHub.

## Privacidad

Puedes desactivar por separado las estadísticas de uso y la búsqueda automática de actualizaciones. Consulta la [política de privacidad](privacy).
