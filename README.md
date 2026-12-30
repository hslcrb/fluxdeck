# Fluxdeck

<img src="docs/mark.svg" width="72" alt="Fluxdeck">

[쇼케이스](https://dev.fluxdeck.rhee.life) · [Windows 다운로드](https://github.com/hslcrb/fluxdeck/releases/latest/download/fluxdeck.exe)

Windows x64용 터미널 음악 플레이어. 설치 없이 로컬 FLAC 폴더를 재생합니다.

## 시작하기

[Releases](https://github.com/hslcrb/fluxdeck/releases/latest)에서 fluxdeck.exe를 내려받고 PowerShell에서 실행합니다. 서명되지 않은 실행 파일입니다. SHA256SUMS.txt와 Get-FileHash 결과를 비교할 수 있습니다.

```powershell
Get-FileHash .\fluxdeck.exe
.\fluxdeck.exe "$HOME\Music"
.\fluxdeck.exe -all "D:\Audio"
```

인자 없이 실행하면 현재 폴더부터 검색합니다. 파일이 없으면 폴더 경로를 입력하세요. 파일 하나를 직접 지정해도 됩니다. 기본은 FLAC이고 -all은 MP3와 WAV를 추가합니다. 읽을 수 없는 하위 디렉터리는 건너뜁니다. 파일명 기준 재귀 탐색 순서로 첫 곡부터 재생합니다.

| 키 | 기능 |
| --- | --- |
| ↑ ↓ Home End | 목록 이동 |
| Enter / Space | 선택 재생 / 일시정지·재개 |
| ← → | 앞뒤 5초 탐색 |
| + − | 음량 5% 조절 |
| N / P | 다음 곡 / 이전 곡 |
| R | 한 곡 반복 |
| Q / Esc | 종료 |

최소 44×15 터미널. 모노·스테레오 입력을 지원하며 출력은 48 kHz 16비트 스테레오로 변환됩니다. 비트 퍼펙트 출력, 태그 편집, 스트리밍 서비스는 지원하지 않습니다. 손상된 파일에서 멈추면 N으로 이동하세요.

## 개발

Go 1.24.5 이상. Linux에서 테스트하려면 pkg-config와 libasound2-dev가 필요합니다.

```sh
go test ./...
go vet ./...
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o fluxdeck.exe .
```

아이콘 변경 시 rsrc v0.10.2로 갱신합니다.

```sh
go run github.com/akavel/rsrc@v0.10.2 -ico fluxdeck.ico -o resource_windows_amd64.syso
```

[개발기](DEVLOG.md) · [의존성 라이선스](THIRD_PARTY.txt)
