#define AppName "Divine DPS"
#define AppVersion "1.6.2"
#define AppExe "DivineDPS.exe"

[Setup]
AppId=mzencoder.DivineDPS
AppName={#AppName}
AppVersion={#AppVersion}
AppPublisher=mzencoder
VersionInfoVersion={#AppVersion}.0
VersionInfoDescription=Divine DPS Setup
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
DefaultDirName={localappdata}\Programs\{#AppName}
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableWelcomePage=yes
DisableFinishedPage=yes
ShowLanguageDialog=auto
WizardStyle=modern
UninstallDisplayIcon={app}\{#AppExe}
OutputDir=..\dist
OutputBaseFilename=DivineDPS-Setup
SetupIconFile=..\assets\divine.ico
Compression=lzma2
SolidCompression=yes
CloseApplications=yes
RestartApplications=no

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
Name: "russian"; MessagesFile: "compiler:Languages\Russian.isl"

[Files]
Source: "..\dist\{#AppExe}"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\THIRD_PARTY_NOTICES.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\{#AppExe}"; WorkingDir: "{app}"; IconFilename: "{app}\{#AppExe}"; IconIndex: 0
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExe}"; WorkingDir: "{app}"; IconFilename: "{app}\{#AppExe}"; IconIndex: 0

[Run]
Filename: "{app}\{#AppExe}"; WorkingDir: "{app}"; IconFilename: "{app}\{#AppExe}"; IconIndex: 0; Flags: nowait; Check: ShouldLaunchApp

Filename: "{app}\{#AppExe}"; Parameters: "--tray"; WorkingDir: "{app}"; IconFilename: "{app}\{#AppExe}"; IconIndex: 0; Flags: nowait; Check: RestartInTray

[Code]
function RestartInTray: Boolean;
begin
  Result := ExpandConstant('{param:DIVINERESTART|}') = 'tray';
end;

function ShouldLaunchApp: Boolean;
begin
  Result := (ExpandConstant('{param:DIVINEUPDATE|0}') <> '1') or (ExpandConstant('{param:DIVINERESTART|}') = 'open');
end;
