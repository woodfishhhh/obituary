; FileTomb (文件墓碑) Windows 每用户免管理员安装向导脚本（Inno Setup 6）
; 默认安装目录：%LOCALAPPDATA%\Programs\obituary（与 install.ps1 和 1.x 100% 兼容）

#ifndef MyAppVersion
  #define MyAppVersion "2.10.0-dev"
#endif
#ifndef MyNumericVersion
  #define MyNumericVersion "2.10.0.0"
#endif
#ifndef MySourceDir
  #define MySourceDir "..\..\bin\release"
#endif
#ifndef MyOutputDir
  #define MyOutputDir "..\..\dist-installer"
#endif
#ifndef MyIconFile
  #define MyIconFile "..\..\internal\tray\obituary.ico"
#endif
#ifndef MyDownloadSource
  #define MyDownloadSource "github"
#endif

[Setup]
AppId={{7A9B3F2E-4C1D-4E8A-9F5B-2D6C8A1E4B70}
AppName={cm:AppDisplayName}
AppVersion={#MyAppVersion}
AppVerName={cm:AppDisplayName} {#MyAppVersion}
AppPublisher=FileTomb
AppPublisherURL=https://filetomb.woodfish.site
AppSupportURL=https://github.com/woodfishhhh/obituary/issues
AppUpdatesURL=https://github.com/woodfishhhh/obituary/releases
VersionInfoVersion={#MyNumericVersion}
VersionInfoProductName=FileTomb
VersionInfoCompany=FileTomb
VersionInfoDescription=FileTomb Installer
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
PrivilegesRequired=lowest
DefaultDirName={localappdata}\Programs\obituary
DefaultGroupName={cm:StartMenuShortcut}
DisableProgramGroupPage=yes
DisableWelcomePage=no
DisableReadyPage=no
OutputDir={#MyOutputDir}
OutputBaseFilename=FileTomb-Setup-{#MyAppVersion}-windows-amd64
SetupIconFile={#MyIconFile}
UninstallDisplayIcon={app}\obit-gui.exe
UninstallDisplayName={cm:AppDisplayName}
WizardStyle=modern
SolidCompression=yes
Compression=lzma2/ultra64
ChangesEnvironment=yes
CloseApplications=no
LanguageDetectionMethod=uilanguage
ShowLanguageDialog=auto
LicenseFile={#MySourceDir}\LICENSE

[Languages]
Name: "chinese"; MessagesFile: "compiler:Default.isl,Languages\ChineseSimplified.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"

[CustomMessages]
chinese.AppDisplayName=文件墓碑 (FileTomb)
english.AppDisplayName=FileTomb
chinese.StartMenuShortcut=文件墓碑 FileTomb
english.StartMenuShortcut=FileTomb
chinese.TasksAdditional=附加设置：
english.TasksAdditional=Additional options:
chinese.TaskAddToPath=将安装目录加入当前用户 PATH（可在终端直接使用 obit 命令）
english.TaskAddToPath=Add install folder to user PATH (use obit in terminal)
chinese.TaskDesktopIcon=创建桌面快捷方式
english.TaskDesktopIcon=Create a desktop shortcut
chinese.LaunchAfterInstall=立即启动文件墓碑
english.LaunchAfterInstall=Launch FileTomb now
chinese.UninstallKeepDataTitle=卸载文件墓碑
english.UninstallKeepDataTitle=Uninstall FileTomb
chinese.UninstallKeepDataBody=即将卸载文件墓碑程序、右键菜单和开机自启项。%n%n您的墓地与账本数据（默认位于 %LOCALAPPDATA%\obituary）将被安全保留，待复活文件不会被删除。%n%n确定要继续卸载吗？
english.UninstallKeepDataBody=FileTomb programs, right-click menu entries and login autostart will be removed.%n%nYour graveyard and ledger data (under %LOCALAPPDATA%\obituary) are kept safely so restorable files are never lost.%n%nContinue uninstalling?

[Tasks]
Name: "addtopath"; Description: "{cm:TaskAddToPath}"; GroupDescription: "{cm:TasksAdditional}"; Flags: checkedonce
Name: "desktopicon"; Description: "{cm:TaskDesktopIcon}"; GroupDescription: "{cm:TasksAdditional}"; Flags: unchecked

[Files]
Source: "{#MySourceDir}\obit.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#MySourceDir}\obitd.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#MySourceDir}\obit-gui.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#MySourceDir}\filetomb-shell.dll"; DestDir: "{app}"; Flags: ignoreversion restartreplace
Source: "{#MySourceDir}\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#MySourceDir}\README.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\{cm:StartMenuShortcut}"; Filename: "{app}\obit-gui.exe"; WorkingDir: "{app}"; IconFilename: "{app}\obit-gui.exe"; Comment: "FileTomb installer shortcut"; Check: ShouldCreateShortcuts
Name: "{userdesktop}\{cm:StartMenuShortcut}"; Filename: "{app}\obit-gui.exe"; WorkingDir: "{app}"; IconFilename: "{app}\obit-gui.exe"; Comment: "FileTomb installer shortcut"; Tasks: desktopicon; Check: ShouldCreateShortcuts

[Run]
Filename: "{app}\obit-gui.exe"; Parameters: "--start-tray"; Description: "{cm:LaunchAfterInstall}"; Flags: nowait postinstall skipifsilent

[Code]
const
  { Must stay byte-identical to windows/shell-ext/src/clsid.h and AppxManifest.xml.tmpl. }
  ShellExtSelectionCLSID  = '{6E8C4D21-7B3A-4F91-9A52-F11E70B00001}';
  ShellExtBackgroundCLSID = '{6E8C4D21-7B3A-4F91-9A52-F11E70B00002}';

var
  PreviousPathAdded: Boolean;
  CurrentPathAdded: Boolean;

function HasCmdSwitch(const SwitchName: string): Boolean;
var
  I: Integer;
  Param: string;
begin
  Result := False;
  for I := 1 to ParamCount do
  begin
    Param := Uppercase(Trim(ParamStr(I)));
    if Param = Uppercase(SwitchName) then
    begin
      Result := True;
      Exit;
    end;
  end;
end;

function NormalizeDir(const Dir: string): string;
begin
  Result := RemoveBackslashUnlessRoot(Trim(Dir));
  if (Length(Result) >= 2) and (Result[1] = '"') and (Result[Length(Result)] = '"') then
    Result := RemoveBackslashUnlessRoot(Copy(Result, 2, Length(Result) - 2));
end;

function JsonEscape(const S: string): string;
var
  I: Integer;
  C: Char;
begin
  Result := '';
  for I := 1 to Length(S) do
  begin
    C := S[I];
    if C = '\' then
      Result := Result + '\\'
    else if C = '"' then
      Result := Result + '\"'
    else
      Result := Result + C;
  end;
end;

function ReadPreviousPathAdded(const Dir: string): Boolean;
var
  ReceiptFile: string;
  Content: AnsiString;
  Text: string;
begin
  Result := False;
  ReceiptFile := AddBackslash(Dir) + '.obituary-install.json';
  if not FileExists(ReceiptFile) then
    Exit;
  if LoadStringFromFile(ReceiptFile, Content) then
  begin
    Text := String(Content);
    if Pos('"pathAdded": true', Text) > 0 then
      Result := True
    else if Pos('"pathAdded":true', Text) > 0 then
      Result := True;
  end;
end;

function PathContainsDir(const PathValue, Dir: string): Boolean;
var
  Remaining, Entry, Target, CleanEntry: string;
  SepPos: Integer;
begin
  Result := False;
  Target := Uppercase(NormalizeDir(Dir));
  Remaining := PathValue;
  while Remaining <> '' do
  begin
    SepPos := Pos(';', Remaining);
    if SepPos > 0 then
    begin
      Entry := Copy(Remaining, 1, SepPos - 1);
      Delete(Remaining, 1, SepPos);
    end
    else
    begin
      Entry := Remaining;
      Remaining := '';
    end;
    CleanEntry := Uppercase(NormalizeDir(Entry));
    if (CleanEntry <> '') and (CleanEntry = Target) then
    begin
      Result := True;
      Exit;
    end;
  end;
end;

function AddDirToUserPath(const Dir: string): Boolean;
var
  CurrentPath, UpdatedPath, Target: string;
begin
  Result := False;
  Target := NormalizeDir(Dir);
  if Target = '' then
    Exit;
  if RegValueExists(HKCU, 'Environment', 'Path') then
  begin
    if not RegQueryStringValue(HKCU, 'Environment', 'Path', CurrentPath) then
      Exit;
  end
  else
    CurrentPath := '';
  if PathContainsDir(CurrentPath, Target) then
    Exit;
  if Trim(CurrentPath) = '' then
    UpdatedPath := Target
  else if CurrentPath[Length(CurrentPath)] = ';' then
    UpdatedPath := CurrentPath + Target
  else
    UpdatedPath := CurrentPath + ';' + Target;
  if RegWriteExpandStringValue(HKCU, 'Environment', 'Path', UpdatedPath) then
    Result := True;
end;

procedure RemoveDirFromUserPath(const Dir: string);
var
  CurrentPath, Remaining, Entry, Target, CleanEntry, Rebuilt: string;
  SepPos: Integer;
  Changed: Boolean;
begin
  Target := Uppercase(NormalizeDir(Dir));
  if Target = '' then
    Exit;
  if not RegQueryStringValue(HKCU, 'Environment', 'Path', CurrentPath) then
    Exit;
  Remaining := CurrentPath;
  Rebuilt := '';
  Changed := False;
  while Remaining <> '' do
  begin
    SepPos := Pos(';', Remaining);
    if SepPos > 0 then
    begin
      Entry := Copy(Remaining, 1, SepPos - 1);
      Delete(Remaining, 1, SepPos);
    end
    else
    begin
      Entry := Remaining;
      Remaining := '';
    end;
    CleanEntry := Uppercase(NormalizeDir(Entry));
    if (CleanEntry <> '') and (CleanEntry = Target) then
    begin
      Changed := True;
      Continue;
    end;
    if Trim(Entry) = '' then
      Continue;
    if Rebuilt = '' then
      Rebuilt := Entry
    else
      Rebuilt := Rebuilt + ';' + Entry;
  end;
  if Changed then
    RegWriteExpandStringValue(HKCU, 'Environment', 'Path', Rebuilt);
end;

procedure StopTargetProcesses(const TargetDir: string; const AllowDaemonStop: Boolean);
var
  ObitExe, EscapedDir, SelectionFlag, BackgroundFlag, PsArgs: string;
  ResultCode: Integer;
begin
  ObitExe := AddBackslash(TargetDir) + 'obit.exe';
  if AllowDaemonStop and FileExists(ObitExe) then
  begin
    Exec(ObitExe, 'daemon stop', TargetDir, SW_HIDE, ewWaitUntilTerminated, ResultCode);
  end;
  { Only stop obitd.exe / obit-gui.exe running from TargetDir and FileTomb's own Win11 COM surrogate DllHost.exe processes so unrelated instances stay untouched. }
  EscapedDir := AddBackslash(NormalizeDir(TargetDir));
  StringChangeEx(EscapedDir, '''', '''''', True);
  SelectionFlag := '/Processid:' + ShellExtSelectionCLSID;
  BackgroundFlag := '/Processid:' + ShellExtBackgroundCLSID;
  PsArgs := '-NoProfile -NonInteractive -WindowStyle Hidden -Command "' +
    '$dir = ''' + EscapedDir + '''; ' +
    'Get-CimInstance Win32_Process -Filter \"Name=''obitd.exe'' OR Name=''obit-gui.exe''\" -ErrorAction SilentlyContinue | ' +
    'Where-Object { $_.ExecutablePath -and $_.ExecutablePath.StartsWith($dir, [System.StringComparison]::OrdinalIgnoreCase) } | ' +
    'ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }; ' +
    'Get-CimInstance Win32_Process -Filter \"Name=''DllHost.exe''\" -ErrorAction SilentlyContinue | ' +
    'Where-Object { $_.CommandLine -and ($_.CommandLine.IndexOf(''' + SelectionFlag + ''', [System.StringComparison]::OrdinalIgnoreCase) -ge 0 -or $_.CommandLine.IndexOf(''' + BackgroundFlag + ''', [System.StringComparison]::OrdinalIgnoreCase) -ge 0) } | ' +
    'ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }"';
  Exec('powershell.exe', PsArgs, '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Sleep(350);
end;

function ShouldCreateShortcuts: Boolean;
begin
  Result := not HasCmdSwitch('/NOSHORTCUTS');
end;

procedure CleanupLegacyShortcuts;
var
  ProgramsDir: string;
begin
  if not ShouldCreateShortcuts then
    Exit;
  ProgramsDir := ExpandConstant('{userprograms}');
  DeleteFile(AddBackslash(ProgramsDir) + 'Obituary.lnk');
  DeleteFile(AddBackslash(ProgramsDir) + '讣告 Obituary.lnk');
end;

procedure WriteInstallReceipt(const TargetDir: string; const PathAdded: Boolean);
var
  Names: array[0..5] of string;
  I: Integer;
  FilePath, Hash, Json, Comma, PathBool, CleanDir: string;
begin
  Names[0] := 'obit.exe';
  Names[1] := 'obitd.exe';
  Names[2] := 'obit-gui.exe';
  Names[3] := 'filetomb-shell.dll';
  Names[4] := 'LICENSE';
  Names[5] := 'README.txt';
  CleanDir := NormalizeDir(TargetDir);
  if PathAdded then
    PathBool := 'true'
  else
    PathBool := 'false';
  Json := '{' + #13#10 +
    '  "owner": "obituary-install-v1",' + #13#10 +
    '  "installer": "inno-setup",' + #13#10 +
    '  "source": "' + JsonEscape('{#MyDownloadSource}') + '",' + #13#10 +
    '  "directory": "' + JsonEscape(CleanDir) + '",' + #13#10 +
    '  "pathAdded": ' + PathBool + ',' + #13#10 +
    '  "pathEntry": "' + JsonEscape(CleanDir) + '",' + #13#10 +
    '  "files": [' + #13#10;
  for I := 0 to 5 do
  begin
    FilePath := AddBackslash(CleanDir) + Names[I];
    Hash := '';
    if FileExists(FilePath) then
      Hash := Uppercase(GetSHA256OfFile(FilePath));
    if I < 5 then
      Comma := ','
    else
      Comma := '';
    Json := Json + '    { "name": "' + JsonEscape(Names[I]) + '", "sha256": "' + Hash + '" }' + Comma + #13#10;
  end;
  Json := Json + '  ]' + #13#10 + '}' + #13#10;
  SaveStringToFile(AddBackslash(CleanDir) + '.obituary-install.json', Utf8Encode(Json), False);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  TargetDir: string;
begin
  Result := '';
  TargetDir := ExpandConstant('{app}');
  PreviousPathAdded := ReadPreviousPathAdded(TargetDir);
  StopTargetProcesses(TargetDir, not HasCmdSwitch('/NOOBITUNINSTALL'));
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  TargetDir: string;
  AddedNow: Boolean;
begin
  if CurStep = ssPostInstall then
  begin
    TargetDir := ExpandConstant('{app}');
    AddedNow := False;
    if WizardIsTaskSelected('addtopath') and (not HasCmdSwitch('/NOPATH')) then
      AddedNow := AddDirToUserPath(TargetDir);
    CurrentPathAdded := PreviousPathAdded or AddedNow;
    WriteInstallReceipt(TargetDir, CurrentPathAdded);
    CleanupLegacyShortcuts;
  end;
end;

function InitializeUninstall(): Boolean;
begin
  Result := True;
  if not UninstallSilent then
  begin
    Result := MsgBox(CustomMessage('UninstallKeepDataBody'), mbConfirmation, MB_YESNO or MB_DEFBUTTON1) = IDYES;
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  TargetDir, ObitExe: string;
  ResultCode: Integer;
  ShouldRemovePath: Boolean;
begin
  if CurUninstallStep = usUninstall then
  begin
    TargetDir := ExpandConstant('{app}');
    ShouldRemovePath := ReadPreviousPathAdded(TargetDir);
    ObitExe := AddBackslash(TargetDir) + 'obit.exe';
    if (not HasCmdSwitch('/NOOBITUNINSTALL')) and FileExists(ObitExe) then
    begin
      Exec(ObitExe, 'uninstall --yes', TargetDir, SW_HIDE, ewWaitUntilTerminated, ResultCode);
    end;
    StopTargetProcesses(TargetDir, False);
    if (not HasCmdSwitch('/NOPATH')) and ShouldRemovePath then
      RemoveDirFromUserPath(TargetDir);
    DeleteFile(AddBackslash(TargetDir) + '.obituary-install.json');
  end;
end;
