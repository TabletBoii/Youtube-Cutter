param(
    [switch]$Test,
    [switch]$Run,
    [switch]$All,
    [string]$Only = ''
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
Set-Location $PSScriptRoot
$tools = Join-Path $PSScriptRoot '.tools'

function Get-File($url, $dest) {
    curl.exe -fL --retry 3 -o $dest $url
    if ($LASTEXITCODE) { throw "Не удалось скачать $url" }
}

function Expand-Single($zip, $dir) {
    New-Item -ItemType Directory -Force $dir | Out-Null
    tar.exe -xf $zip -C $dir
    if ($LASTEXITCODE) { throw "Не удалось распаковать $zip" }
    Remove-Item $zip
    return (Get-ChildItem $dir -Directory | Select-Object -First 1).FullName
}

function Get-AndroidTools {
    $jdkDir = Join-Path $tools 'jdk'
    $jdk = Get-ChildItem $jdkDir -Directory -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($jdk) { $jdk = $jdk.FullName } else {
        Write-Host 'Скачиваю JDK 17...'
        Get-File 'https://aka.ms/download-jdk/microsoft-jdk-17-windows-x64.zip' "$tools\jdk.zip"
        $jdk = Expand-Single "$tools\jdk.zip" $jdkDir
    }
    $env:JAVA_HOME = $jdk

    $sdk = Join-Path $tools 'android-sdk'
    $sdkmanager = "$sdk\cmdline-tools\latest\bin\sdkmanager.bat"
    if (-not (Test-Path $sdkmanager)) {
        Write-Host 'Скачиваю Android SDK...'
        $repo = (Invoke-WebRequest 'https://dl.google.com/android/repository/repository2-3.xml' -UseBasicParsing).Content
        $block = [regex]::Match($repo, '(?s)<remotePackage path="cmdline-tools;latest">.*?</remotePackage>').Value
        $name = [regex]::Match($block, 'commandlinetools-win-\d+_latest\.zip').Value
        Get-File "https://dl.google.com/android/repository/$name" "$tools\cmdline-tools.zip"
        $unpacked = Expand-Single "$tools\cmdline-tools.zip" "$tools\cmdline-tools-tmp"
        New-Item -ItemType Directory -Force "$sdk\cmdline-tools" | Out-Null
        Move-Item $unpacked "$sdk\cmdline-tools\latest"
        Remove-Item "$tools\cmdline-tools-tmp"
    }
    $env:ANDROID_HOME = $sdk
    if (-not (Test-Path "$sdk\platforms\android-35")) {
        $cli = "$sdk\cmdline-tools\latest\bin\android.exe"
        if (Test-Path $cli) {
            & $cli --no-metrics "--sdk=$sdk" sdk install 'platforms;android-35' 'build-tools;34.0.0' | Out-Host
        } else {
            @('y') * 30 | & $sdkmanager --licenses | Out-Null
            & $sdkmanager '"platforms;android-35"' '"build-tools;34.0.0"' | Out-Host
        }
        if ($LASTEXITCODE) { throw 'Не удалось поставить Android SDK' }
    }

    $gradleVersion = '8.11.1'
    $gradle = "$tools\gradle-$gradleVersion\bin\gradle.bat"
    if (-not (Test-Path $gradle)) {
        Write-Host "Скачиваю Gradle $gradleVersion..."
        Get-File "https://services.gradle.org/distributions/gradle-$gradleVersion-bin.zip" "$tools\gradle.zip"
        tar.exe -xf "$tools\gradle.zip" -C $tools
        Remove-Item "$tools\gradle.zip"
    }
    $env:GRADLE_USER_HOME = Join-Path $env:LOCALAPPDATA 'YTSoundCutter-build\gradle'
    return $gradle
}

function Build-Apk {
    $gradle = Get-AndroidTools
    & $gradle -p android --no-daemon assembleRelease
    if ($LASTEXITCODE) { throw 'Сборка APK не удалась' }
    $apks = 'android\app\build\outputs\apk\release'
    Copy-Item "$apks\app-arm64-v8a-release.apk" dist\YT-Sound-Cutter.apk
    Copy-Item "$apks\app-x86_64-release.apk" dist\YT-Sound-Cutter-emulator-x86_64.apk
    Write-Host 'APK: dist\YT-Sound-Cutter.apk (для телефонов), dist\YT-Sound-Cutter-emulator-x86_64.apk (для эмулятора)'
}

function Get-InnoSetup {
    $version = '7.1.1'
    $sha256 = '8A5A6711C3766A6E5FB74F280BA0E3551E719CE94538D901FDBD1F8F9920B3F0'
    $local = Join-Path $tools 'innosetup\ISCC.exe'
    if (Test-Path $local) { return $local }
    foreach ($dir in "${env:ProgramFiles(x86)}\Inno Setup 7", "$env:ProgramFiles\Inno Setup 7",
                     "$env:LOCALAPPDATA\Programs\Inno Setup 7", "${env:ProgramFiles(x86)}\Inno Setup 6") {
        if (Test-Path "$dir\ISCC.exe") { return "$dir\ISCC.exe" }
    }
    Write-Host "Скачиваю Inno Setup $version в .tools\ ..."
    New-Item -ItemType Directory -Force $tools | Out-Null
    $tag = 'is-' + $version.Replace('.', '_')
    $exe = Join-Path $tools "innosetup-$version.exe"
    Get-File "https://github.com/jrsoftware/issrc/releases/download/$tag/innosetup-$version-x64.exe" $exe
    if ((Get-FileHash $exe -Algorithm SHA256).Hash -ne $sha256) { throw 'Контрольная сумма Inno Setup не совпала' }
    $p = Start-Process $exe -Wait -PassThru -ArgumentList @(
        '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/SP-', '/CURRENTUSER', '/PORTABLE=1',
        "/DIR=`"$tools\innosetup`"")
    Remove-Item $exe
    if ($p.ExitCode -or -not (Test-Path $local)) { throw 'Не удалось распаковать Inno Setup' }
    return $local
}

function Get-Go {
    $local = Join-Path $tools 'go\bin\go.exe'
    if (-not (Test-Path $local)) {
        $system = Get-Command go -ErrorAction SilentlyContinue
        if ($system) { return $system.Source }

        $arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
        $release = (Invoke-RestMethod 'https://go.dev/dl/?mode=json')[0]
        $file = $release.files | Where-Object { $_.os -eq 'windows' -and $_.arch -eq $arch -and $_.kind -eq 'archive' }
        Write-Host "Go не найден — скачиваю портативный $($release.version) в .tools\ ..."
        New-Item -ItemType Directory -Force .tools | Out-Null
        $zip = Join-Path $PSScriptRoot ".tools\$($file.filename)"
        curl.exe -fL --retry 3 -o $zip "https://go.dev/dl/$($file.filename)"
        if ($LASTEXITCODE) { throw 'Не удалось скачать Go' }
        if ((Get-FileHash $zip -Algorithm SHA256).Hash -ne $file.sha256) { throw 'Контрольная сумма Go не совпала' }
        tar.exe -xf $zip -C .tools
        if ($LASTEXITCODE) { throw 'Не удалось распаковать Go' }
        Remove-Item $zip
    }
    $env:GOPATH = Join-Path $PSScriptRoot '.tools\gopath'
    $env:GOCACHE = Join-Path $PSScriptRoot '.tools\gocache'
    return $local
}

$go = Get-Go
& $go version

if ($Test) {
    & $go vet ./...
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
    & $go test ./...
    exit $LASTEXITCODE
}

if ($Run) {
    New-Item -ItemType Directory -Force dist\dev | Out-Null
    & $go build -o dist\dev\yt-sound-cutter.exe ./cmd/yt-sound-cutter
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
    & .\dist\dev\yt-sound-cutter.exe
    exit $LASTEXITCODE
}

$packArgs = @()
if ($Only) { $packArgs += @('-only', $Only) }
if (-not $Only -or $Only -eq 'windows') { $env:ISCC = Get-InnoSetup }
& $go run ./tools/package @packArgs
if ($LASTEXITCODE) { exit $LASTEXITCODE }
if ($All -or $Only -eq 'android') { Build-Apk }
