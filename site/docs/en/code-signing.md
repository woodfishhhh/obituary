# Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/).

## What is signed

- `obit.exe`, `obitd.exe` and `obit-gui.exe` in the release archives.
- They are built only from tagged commits of this repository, automatically, by the release workflow on GitHub Actions ([`release.yml`](https://github.com/woodfishhhh/obituary/blob/main/.github/workflows/release.yml)); the build scripts and CI configuration live in the repository.
- Every signing request is approved by hand by an approver listed below.
- The programs carry the product name "FileTomb 文件墓碑" and the version, shown under Properties → Details.

## macOS ad-hoc signing and SHA-256 verification

- The macOS universal DMG (`FileTomb-<version>-darwin-universal.dmg`) and `FileTomb.app` currently use ad-hoc signing (`codesign --sign -`) without an Apple Developer ID certificate or notarization.
- Before opening or upgrading, download `checksums.txt` from the same release page and verify the DMG digest with `shasum -a 256 -c`; in-app atomic updates enforce the same SHA-256 check automatically.
- On first launch, approve the app through System Settings → Privacy & Security → Open Anyway (see [Desktop guide](desktop#first-opening-an-unsigned-app)). Because an ad-hoc code signature's CDHash changes across builds, macOS may ask to re-confirm TCC folder permissions (Desktop, Downloads, or removable volumes) after a self-update.

## Team roles

| Role | Members |
| --- | --- |
| Committers and reviewers | [woodfishhhh](https://github.com/woodfishhhh) |
| Approvers | [woodfishhhh](https://github.com/woodfishhhh) |

Every change from anyone outside the team is reviewed by a maintainer before it is merged. All members use multi-factor authentication on GitHub.

## Privacy

Usage statistics and automatic update checks can be disabled independently. See the [privacy policy](privacy).
