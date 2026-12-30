# Fluxdeck Recorder

<img src="docs/mark.svg" width="72" alt="Fluxdeck">

Windows x64용 터미널 녹음기입니다. 기본 마이크 입력을 48 kHz, 16비트, 모노 FLAC으로 저장합니다.

[쇼케이스](https://dev.fluxdeck.rhee.life) · [Windows EXE](https://github.com/hslcrb/fluxdeck/releases/latest/download/fluxdeck.exe) · [릴리즈](https://github.com/hslcrb/fluxdeck/releases/latest)

## 첫 녹음

1. fluxdeck.exe를 실행하고 R을 누르세요. 실행 직후에는 녹음하지 않습니다.
2. REC 표시와 입력 레벨을 확인하세요. Space로 일시정지하고 다시 누르면 재개됩니다.
3. S로 파일을 저장하세요. R을 다시 누르면 새 파일로 녹음합니다.
4. Q 또는 Esc는 진행 중인 녹음을 저장하고 종료합니다. 터미널 창을 강제로 닫으면 마지막 구간과 재생 시간 정보가 누락될 수 있습니다.

기본 경로는 `%USERPROFILE%\Music\Fluxdeck`입니다. 파일 이름은 `Fluxdeck-YYYYMMDD-HHMMSS.flac` 형식이며 중복되면 번호가 붙습니다. PowerShell에서 저장 위치를 바꿀 수 있습니다.

```powershell
.\fluxdeck.exe -out "$HOME\Recordings"
```

실행 파일은 서명되지 않았습니다. Get-FileHash 결과를 릴리즈의 SHA256SUMS.txt와 대조하세요. Windows의 기본 녹음 장치와 개인정보 설정에서 데스크톱 앱의 마이크 권한을 확인하세요. 시스템 소리 녹음과 장치 선택은 지원하지 않습니다. 입력 장치가 다른 형식이면 캡처 단계에서 변환되며 그 결과를 FLAC으로 무손실 저장합니다.

## 개발

Go 1.24.5 이상과 C 컴파일러가 필요합니다. Windows x64 릴리즈는 Linux에서 Zig 0.13.0으로 빌드했습니다.

```sh
go test -race ./...
go vet ./...
CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC="zig cc -target x86_64-windows-gnu" go build -trimpath -ldflags="-s -w" -o fluxdeck.exe .
```

[개발기](DEVLOG.md) · [의존성 라이선스](THIRD_PARTY.txt)
