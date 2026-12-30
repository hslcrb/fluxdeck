# Fluxdeck Recorder

<img src="docs/mark.svg" width="72" alt="Fluxdeck">

Windows x64용 터미널 녹음기입니다. 기본적으로 Windows 기본 마이크와 기본 출력 장치의 시스템 소리를 동시에 녹음해 48 kHz, 24비트 스테레오 FLAC 한 파일로 저장합니다.

[쇼케이스](https://dev.fluxdeck.rhee.life) · [Windows EXE](https://github.com/hslcrb/fluxdeck/releases/latest/download/fluxdeck.exe) · [릴리즈](https://github.com/hslcrb/fluxdeck/releases/latest)

## 대기 화면 설정

| 키 | 동작 |
| --- | --- |
| M | 마이크 + 시스템 → 마이크만 → 시스템만 |
| ↑ / ↓ | 자동 선택과 마이크 목록을 순환. 시스템 전용에서 장치를 선택하면 동시 녹음으로 전환 |
| F5 | 장치 목록을 갱신하고 자동 선택으로 복귀 |
| B | 24비트와 16비트 전환 |
| C | 스테레오와 모노 전환 |

녹음 중에는 설정이 고정됩니다. 선택한 장치를 사용할 수 없으면 M으로 한쪽만 선택하거나 F5로 장치를 갱신하세요. 동시 녹음은 마이크와 시스템 소리를 각각 50%로 혼합합니다. 입력별 원본 트랙은 따로 저장하지 않습니다. 스피커 소리가 마이크에 다시 들어오면 헤드폰을 사용하세요. 24비트 저장을 선택해도 장치 자체의 해상도가 높아지지는 않습니다.

## 첫 녹음

1. fluxdeck.exe를 실행하고 R을 누르세요. 실행 직후에는 녹음하지 않습니다.
2. REC 표시와 MIC·SYS 미터를 확인하세요. 무지개 파형은 두 입력을 합친 소리의 크기입니다. Space로 일시정지하고 다시 누르면 재개됩니다.
3. S로 파일을 저장하세요. R을 다시 누르면 새 파일로 녹음합니다.
4. Q 또는 Esc는 진행 중인 녹음을 저장하고 종료합니다. 터미널 창을 강제로 닫으면 마지막 구간과 재생 시간 정보가 누락될 수 있습니다.

기본 경로는 `%USERPROFILE%\Music\Fluxdeck`입니다. 파일 이름은 `Fluxdeck-YYYYMMDD-HHMMSS.flac` 형식이며 중복되면 번호가 붙습니다. PowerShell에서 저장 위치를 바꿀 수 있습니다.

```powershell
.\fluxdeck.exe -out "$HOME\Recordings"
```

실행 파일은 서명되지 않았습니다. Get-FileHash 결과를 릴리즈의 SHA256SUMS.txt와 대조하세요. Windows의 기본 녹음 장치와 개인정보 설정에서 데스크톱 앱의 마이크 권한을 확인하세요. WASAPI 루프백은 Windows 기본 출력 장치의 소리를 받습니다. 다른 출력 장치로 보낸 앱이나 보호된 오디오는 들리지 않을 수 있습니다. 입력 장치가 다른 형식이면 캡처 단계에서 변환되며 그 결과를 FLAC으로 무손실 저장합니다.

## 개발

Go 1.24.5 이상과 C 컴파일러가 필요합니다. Windows x64 릴리즈는 Linux에서 Zig 0.13.0으로 빌드했습니다.

```sh
go test -race ./...
go vet ./...
CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC="zig cc -target x86_64-windows-gnu" go build -trimpath -ldflags="-s -w" -o fluxdeck.exe .
```

[개발기](DEVLOG.md) · [의존성 라이선스](THIRD_PARTY.txt)
