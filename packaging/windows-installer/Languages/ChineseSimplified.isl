; *** Inno Setup 6 简体中文语言文件（FileTomb 安装向导内置）***

[LangOptions]
LanguageName=简体中文
LanguageID=$0804
LanguageCodePage=0
DialogFontName=Microsoft YaHei UI
DialogFontSize=9
WelcomeFontName=Microsoft YaHei UI
WelcomeFontSize=13

[Messages]

; *** 应用程序标题
SetupAppTitle=安装程序
SetupWindowTitle=%1 安装向导
UninstallAppTitle=卸载
UninstallAppFullTitle=卸载 %1

; *** 通用提示标题
InformationTitle=提示
ConfirmTitle=确认
ErrorTitle=错误

; *** SetupLdr 消息
SetupLdrStartupMessage=即将安装 %1，是否继续？
LdrCannotCreateTemp=无法创建临时文件，安装已中止。
LdrCannotExecTemp=无法在临时目录中执行文件，安装已中止。
HelpTextNote=

; *** 启动错误消息
LastErrorMessage=%1。%n%n错误 %2：%3
SetupFileMissing=安装目录中缺少文件 %1，请重新获取安装程序。
SetupFileCorrupt=安装文件已损坏，请重新获取安装程序。
SetupFileCorruptOrWrongVer=安装文件已损坏，或与当前安装程序版本不兼容。
InvalidParameter=命令行包含无效参数：%n%n%1
SetupAlreadyRunning=安装程序已在运行中。
WindowsVersionNotSupported=此程序不支持您当前的 Windows 版本。
WindowsServicePackRequired=此程序需要 %1 Service Pack %2 或更高版本。
NotOnThisPlatform=此程序无法在 %1 上运行。
OnlyOnThisPlatform=此程序只能在 %1 上运行。
OnlyOnTheseArchitectures=此程序仅支持以下处理器架构的 Windows：%n%n%1
WinVersionTooLowError=此程序需要 %1 %2 或更高版本。
WinVersionTooHighError=此程序不能安装在 %1 %2 或更高版本上。
AdminPrivilegesRequired=安装此程序需要管理员权限。
PowerUserPrivilegesRequired=安装此程序需要管理员或高级用户权限。
SetupAppRunningError=检测到 %1 正在运行。%n%n请先关闭它，然后点击「确定」继续，或点击「取消」退出。
UninstallAppRunningError=检测到 %1 正在运行。%n%n请先关闭它，然后点击「确定」继续，或点击「取消」退出。

; *** 通用错误
ErrorCreatingDir=安装程序无法创建目录“%1”
ErrorTooManyFilesInDir=无法在目录“%1”中创建文件，目录中的文件数量已达上限

; *** 安装程序通用消息
ExitSetupTitle=退出安装
ExitSetupMessage=安装尚未完成。如果现在退出，将不会安装此程序。%n%n您之后可以随时重新运行安装程序。%n%n确定要退出安装吗？
AboutSetupMenuItem=关于安装程序(&A)...
AboutSetupTitle=关于安装程序
AboutSetupMessage=%1 版本 %2%n%3%n%n主页：%n%4
AboutSetupNote=
TranslatorNote=

; *** 按钮
ButtonBack=< 上一步(&B)
ButtonNext=下一步(&N) >
ButtonInstall=立即安装(&I)
ButtonOK=确定
ButtonCancel=取消
ButtonYes=是(&Y)
ButtonYesToAll=全部是(&A)
ButtonNo=否(&N)
ButtonNoToAll=全部否(&L)
ButtonFinish=完成(&F)
ButtonBrowse=浏览(&R)...
ButtonWizardBrowse=浏览(&R)...
ButtonNewFolder=新建文件夹(&M)

; *** 选择语言对话框
SelectLanguageTitle=选择安装语言
SelectLanguageLabel=请选择安装过程中使用的语言：

; *** 通用向导文字
ClickNext=点击「下一步」继续，或点击「取消」退出安装。
BeveledLabel=FileTomb
BrowseDialogTitle=浏览文件夹
BrowseDialogLabel=请在下方列表中选择一个文件夹，然后点击「确定」。
NewFolderName=新建文件夹

; *** 欢迎页
WelcomeLabel1=欢迎安装 [name]
WelcomeLabel2=本向导将在您的电脑上安装 [name/ver]。%n%n免管理员权限，默认安装到当前用户目录，您的已有配置和墓地数据会被完整保留。

; *** 许可协议页
WizardLicense=许可协议
LicenseLabel=继续安装前，请阅读以下开源许可信息。
LicenseLabel3=请阅读以下许可协议，您需要同意协议条款才能继续安装。
LicenseAccepted=我同意此协议(&A)
LicenseNotAccepted=我不同意此协议(&D)

; *** 选择安装目录页
WizardSelectDir=选择安装位置
SelectDirDesc=您希望将 [name] 安装到哪里？
SelectDirLabel3=安装程序将把 [name] 安装到以下文件夹。
SelectDirBrowseLabel=点击「下一步」继续；如需更改位置，请点击「浏览」。
DiskSpaceGBLabel=至少需要 [gb] GB 可用磁盘空间。
DiskSpaceMBLabel=至少需要 [mb] MB 可用磁盘空间。
CannotInstallToNetworkDrive=无法安装到网络驱动器。
CannotInstallToUNCPath=无法安装到 UNC 网络路径。
InvalidPath=请输入包含盘符的完整路径，例如：%n%nC:\APP
InvalidDrive=您选择的驱动器或路径不存在，请重新选择。
DiskSpaceWarningTitle=磁盘空间不足
DiskSpaceWarning=安装至少需要 %1 KB 可用空间，但所选驱动器仅剩 %2 KB。%n%n仍要继续吗？
DirNameTooLong=文件夹名称或路径过长。
InvalidDirName=文件夹名称无效。
BadDirName32=文件夹名称不能包含以下字符：%n%n%1
DirExistsTitle=文件夹已存在
DirExists=文件夹：%n%n%1%n%n已经存在。是否覆盖安装到此文件夹？
DirDoesntExistTitle=文件夹不存在
DirDoesntExist=文件夹：%n%n%1%n%n不存在。是否创建该文件夹？

; *** 选择附加任务页
WizardSelectTasks=选择附加选项
SelectTasksDesc=您希望安装程序同时完成哪些设置？
SelectTasksLabel2=请选择安装 [name] 时要执行的附加选项，然后点击「下一步」。

; *** 准备安装页
WizardReady=准备就绪
ReadyLabel1=安装程序已准备好在您的电脑上安装 [name]。
ReadyLabel2a=点击「立即安装」开始安装，或点击「上一步」查看和修改设置。
ReadyLabel2b=点击「立即安装」开始安装。
ReadyMemoUserInfo=用户信息：
ReadyMemoDir=目标文件夹：
ReadyMemoType=安装类型：
ReadyMemoComponents=已选组件：
ReadyMemoGroup=开始菜单文件夹：
ReadyMemoTasks=附加选项：

; *** 准备中页
WizardPreparing=正在准备安装
PreparingDesc=安装程序正在准备安装 [name]。
PreviousInstallNotCompleted=上一次安装或卸载尚未完成，请重启电脑后再试。
CannotContinue=安装无法继续，请点击「取消」退出。
ApplicationsFound=以下程序正在使用需要更新的文件，建议允许安装程序自动关闭它们。
ApplicationsFound2=以下程序正在使用需要更新的文件，建议允许安装程序自动关闭它们。安装完成后将尝试重新启动。
CloseApplications=自动关闭这些程序(&A)
DontCloseApplications=不关闭这些程序(&D)
ErrorCloseApplications=安装程序无法自动关闭所有相关程序，建议您手动关闭后继续。

; *** 正在安装页
WizardInstalling=正在安装
InstallingLabel=正在将 [name] 安装到您的电脑，请稍候...

; *** 安装完成页
FinishedHeadingLabel=[name] 安装完成
FinishedLabelNoIcons=已在您的电脑上安装完成 [name]。
FinishedLabel=已在您的电脑上安装完成 [name]。您可以从开始菜单启动它。
ClickFinish=点击「完成」退出安装向导。
FinishedRestartLabel=需要重启电脑以完成 [name] 的安装。是否立即重启？
FinishedRestartMessage=需要重启电脑以完成 [name] 的安装。%n%n是否立即重启？
ShowReadmeCheck=查看说明文件
YesRadio=是，立即重启电脑(&Y)
NoRadio=否，稍后手动重启(&N)
RunEntryExec=运行 %1
RunEntryShellExec=查看 %1

; *** 状态消息
StatusExtractFiles=正在释放程序文件...
StatusCreateIcons=正在创建快捷方式...
StatusCreateIniEntries=正在写入配置项...
StatusCreateRegistryEntries=正在注册卸载信息...
StatusRegisterFiles=正在注册文件...
StatusSavingUninstall=正在保存卸载信息...
StatusRunProgram=正在完成安装...
StatusRestartingApplications=正在重启应用程序...
StatusRollback=正在回滚更改...

; *** 卸载消息
ConfirmUninstall=确定要彻底卸载 %1 及其程序组件吗？
UninstallNotFound=文件“%1”不存在，无法卸载。
UninstallOpenError=无法打开文件“%1”，无法卸载。
UninstallUnsupportedVer=卸载日志“%1”的格式不受当前版本支持，无法卸载。
UninstallUnknownEntry=卸载日志中遇到未知条目（%1）
UninstallStatusLabel=正在从您的电脑中移除 %1，请稍候...
UninstalledAll=已成功从您的电脑中移除 %1。
UninstalledMost=%1 卸载已完成。%n%n部分文件无法自动删除，您可以稍后手动清理。
UninstalledAndNeedsRestart=需要重启电脑以完成 %1 的卸载。%n%n是否立即重启？
UninstallDataCorrupted=“%1”文件已损坏，无法卸载。

ErrorRestartReplace=RestartReplace 失败：
