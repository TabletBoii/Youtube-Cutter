#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef AppVersionNumeric
  #define AppVersionNumeric AppVersion
#endif
#ifndef SourceDir
  #define SourceDir "..\..\..\dist\windows"
#endif

#define AppName "Нарезка звуков"
#define AppNameEN "YT Sound Cutter"
#define AppExe "YT-Sound-Cutter.exe"
#define AppURL "https://github.com/TabletBoii/yt-sound-cutter"

[Setup]
AppId={{55CECC11-AA35-4923-9F1A-AD526F10FA45}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
AppPublisher=TabletBoii
AppPublisherURL={#AppURL}
AppSupportURL={#AppURL}/issues
AppUpdatesURL={#AppURL}/releases
AppComments=Вырезать звук из видео YouTube и скачать в mp3, ogg, wav или m4a
VersionInfoVersion={#AppVersionNumeric}
VersionInfoProductName={#AppName}
VersionInfoDescription=Установка программы «{#AppName}»

DefaultDirName={autopf}\{#AppNameEN}
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=commandline
ArchitecturesAllowed=x64compatible or arm64
ArchitecturesInstallIn64BitMode=x64compatible or arm64
MinVersion=10.0

AppMutex=YTSoundCutter
CloseApplications=yes

OutputBaseFilename=YT-Sound-Cutter-Setup
SetupIconFile={#SourceDir}\app.ico
UninstallDisplayIcon={app}\{#AppExe}
UninstallDisplayName={#AppName}
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
ShowLanguageDialog=no
LanguageDetectionMethod=locale

[Languages]
Name: "russian"; MessagesFile: "compiler:Languages\Russian.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"

[Messages]
russian.SetupAppRunningError=Программа «%1» сейчас запущена.%n%nВыключите её кнопкой «Выключить» на её странице в браузере или закройте её окно, затем нажмите «OK».
russian.UninstallAppRunningError=Программа «%1» сейчас запущена.%n%nВыключите её кнопкой «Выключить» на её странице в браузере или закройте её окно, затем нажмите «OK».

[CustomMessages]
russian.DeleteData=Удалить также скачанные компоненты (yt-dlp, ffmpeg, deno), кэш и журнал?%n%nОни занимают около 150 МБ. Если их оставить, при повторной установке ничего не придётся скачивать заново.
english.DeleteData=Also delete the downloaded components (yt-dlp, ffmpeg, deno), cache and log?%n%nThey take about 150 MB. Keep them to skip downloading on reinstall.
russian.ShortcutComment=Вырезать звук из видео YouTube
english.ShortcutComment=Cut sounds from YouTube videos

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"

[Files]
Source: "{#SourceDir}\x64\{#AppExe}"; DestDir: "{app}"; Check: not IsArm64; Flags: ignoreversion
Source: "{#SourceDir}\arm64\{#AppExe}"; DestDir: "{app}"; Check: IsArm64; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\{#AppExe}"; Comment: "{cm:ShortcutComment}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExe}"; Comment: "{cm:ShortcutComment}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#AppExe}"; Description: "{cm:LaunchProgram,{#AppName}}"; Flags: nowait postinstall skipifsilent

[Code]
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  DataDir: String;
begin
  if CurUninstallStep <> usPostUninstall then
    Exit;
  DataDir := ExpandConstant('{localappdata}\YTSoundCutter');
  if DirExists(DataDir) and not UninstallSilent then
    if MsgBox(CustomMessage('DeleteData'), mbConfirmation, MB_YESNO) = IDYES then
      DelTree(DataDir, True, True, True);
end;
