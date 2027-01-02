# 코드 서명 정책

[SignPath.io](https://about.signpath.io/)는 코드 서명 서비스를 무료로 제공하고 [SignPath Foundation](https://signpath.org/)은 인증서를 발급합니다.

## 서명 대상

- 릴리스 압축 파일에 포함된 `obit.exe`, `obitd.exe`, `obit-gui.exe`입니다.
- GitHub Actions의 릴리스 워크플로([`release.yml`](https://github.com/woodfishhhh/obituary/blob/main/.github/workflows/release.yml))는 이 저장소에서 태그가 붙은 커밋만 사용해 프로그램을 자동으로 빌드합니다. 빌드 스크립트와 CI 설정도 같은 저장소에 있습니다.
- 아래 표에 있는 승인자가 서명 요청을 건별로 직접 승인합니다.
- 파일 속성의 ‘자세히’ 탭에서 제품 이름 ‘FileTomb 文件墓碑’와 버전을 확인할 수 있습니다.

## macOS 애드혹 서명 범위와 SHA-256 검증

- macOS 유니버설 DMG(`FileTomb-<버전>-darwin-universal.dmg`)와 `FileTomb.app`은 현재 애드혹 서명(`codesign --sign -`)만 적용되어 있으며 Apple Developer ID 인증서나 공증(Notarization)은 포함되지 않습니다.
- 열거나 업그레이드하기 전에 같은 릴리스 페이지의 `checksums.txt`로 `shasum -a 256 -c` 명령을 실행해 DMG의 SHA-256 해시를 확인하세요. 앱 내 원자적 업데이트도 동일한 SHA-256 검증을 자동으로 수행합니다.
- 처음 실행할 때 Gatekeeper가 차단하면 ‘시스템 설정 → 개인정보 보호 및 보안’에서 ‘그래도 열기’로 허용하세요([데스크톱 안내](desktop#서명되지-않은-app을-처음-열기) 참고). 애드혹 서명 해시는 빌드마다 달라지므로 자체 업데이트 이후 데스크톱·다운로드·외장 볼륨에 대한 macOS TCC 폴더 권한을 다시 확인해야 할 수 있습니다.

## 팀 역할

| 역할 | 멤버 |
| --- | --- |
| 커미터와 리뷰어 | [woodfishhhh](https://github.com/woodfishhhh) |
| 승인자 | [woodfishhhh](https://github.com/woodfishhhh) |

팀 외부에서 제출한 변경 사항은 유지보수자가 검토한 뒤 병합합니다. 모든 팀원은 GitHub에서 다중 인증을 사용합니다.

## 개인 정보 보호

사용 통계 전송과 자동 업데이트 확인은 각각 끌 수 있습니다. 자세한 내용은 [개인정보 처리방침](privacy)을 참고하세요.
