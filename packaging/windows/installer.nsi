; ============================================================
; Nav Windows 安装包（NSIS 3 / Modern UI 2）
;
; 由发布流水线在 windows-latest 上用 makensis 编译（见 .github/workflows/release.yml）：
;   makensis -INPUTCHARSET UTF8 /DAPP_VERSION=1.0.12 /DAPP_EXE=<绝对路径> /DOUTFILE=<绝对路径> ^
;            /DLICENSE_FILE=<绝对路径> /DNOTICE_FILE=<绝对路径> /DREADME_FILE=<绝对路径> ^
;            /DICON_FILE=<绝对路径> packaging\windows\installer.nsi
; 注意：NSIS 里的相对路径是按脚本所在目录解析的，CI 里统一传绝对路径最省事
;
; 特点：
;   - 安装到 %LOCALAPPDATA%\Programs\Nav（当前用户，不需要管理员权限，数据目录可写）
;   - 在「设置 → 应用 → 安装的应用」里注册卸载项
;   - 创建开始菜单 / 可选桌面快捷方式，可选开机自启动（写 HKCU 的 Run 项）
;   - 卸载时保留 data 目录里的用户数据
; ============================================================

Unicode true

!ifndef APP_VERSION
  !define APP_VERSION "0.0.0"
!endif
!ifndef APP_EXE
  !define APP_EXE "..\..\bin\nav.exe"
!endif
!ifndef OUTFILE
  !define OUTFILE "nav-setup.exe"
!endif
!ifndef LICENSE_FILE
  !define LICENSE_FILE "..\..\LICENSE"
!endif
!ifndef NOTICE_FILE
  !define NOTICE_FILE "..\..\NOTICE"
!endif
!ifndef README_FILE
  !define README_FILE "..\..\README.md"
!endif
!ifndef ICON_FILE
  !define ICON_FILE "..\..\desktop\icon.ico"
!endif

!define APP_NAME "Nav"
!define APP_PUBLISHER "nickkk333"
!define APP_URL "https://github.com/nickkk333/nav"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Nav"
!define RUN_KEY "Software\Microsoft\Windows\CurrentVersion\Run"
!define STARTUP_APPROVED_KEY "Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run"

Name "${APP_NAME} ${APP_VERSION}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\Nav"
InstallDirRegKey HKCU "Software\Nav" "InstallDir"
RequestExecutionLevel user
SetCompressor /SOLID lzma
BrandingText "${APP_NAME} ${APP_VERSION}"

!include "MUI2.nsh"
!include "FileFunc.nsh"

!define MUI_ICON "${ICON_FILE}"
!define MUI_UNICON "${ICON_FILE}"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\nav.exe"
!define MUI_FINISHPAGE_RUN_TEXT "立即启动 ${APP_NAME}"
!define MUI_FINISHPAGE_LINK "项目主页"
!define MUI_FINISHPAGE_LINK_LOCATION "${APP_URL}"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "${LICENSE_FILE}"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

; ------------------------------------------------------------ 安装
Section "!${APP_NAME}" SEC_MAIN
  SectionIn RO
  ; 覆盖安装前先结束正在运行的实例，否则 exe 被占用导致拷贝失败
  nsExec::ExecToLog 'taskkill /IM nav.exe /F'
  ; taskkill 只是发出结束请求，等进程真正退出再拷贝
  Sleep 1000

  SetOutPath "$INSTDIR"
  File "${APP_EXE}"
  File "${LICENSE_FILE}"
  File "${NOTICE_FILE}"
  File "${README_FILE}"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateShortcut "$SMPROGRAMS\${APP_NAME}.lnk" "$INSTDIR\nav.exe"
  CreateShortcut "$SMPROGRAMS\卸载 ${APP_NAME}.lnk" "$INSTDIR\uninstall.exe"

  WriteRegStr HKCU "Software\Nav" "InstallDir" "$INSTDIR"

  ; 「设置 → 应用 → 安装的应用」里的条目
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "${APP_NAME}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${APP_VERSION}"
  WriteRegStr HKCU "${UNINST_KEY}" "Publisher" "${APP_PUBLISHER}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\nav.exe"
  WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegStr HKCU "${UNINST_KEY}" "URLInfoAbout" "${APP_URL}"
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${UNINST_KEY}" "EstimatedSize" "$0"
SectionEnd

Section "桌面快捷方式" SEC_DESKTOP
  CreateShortcut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\nav.exe"
SectionEnd

Section "开机自启动" SEC_AUTOSTART
  ; 与托盘菜单的「开机自启动」写的是同一个值，装完即生效，之后可在托盘里关掉
  WriteRegStr HKCU "${RUN_KEY}" "Nav" '"$INSTDIR\nav.exe"'
  ; 清掉系统「启动」里的禁用标记（在任务管理器里关过也能重新生效）
  DeleteRegValue HKCU "${STARTUP_APPROVED_KEY}" "Nav"
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SEC_MAIN} "Nav 主程序、许可与说明文件（必需）"
  !insertmacro MUI_DESCRIPTION_TEXT ${SEC_DESKTOP} "在桌面创建 Nav 的快捷方式"
  !insertmacro MUI_DESCRIPTION_TEXT ${SEC_AUTOSTART} "登录 Windows 后自动启动 Nav，之后可在托盘菜单里关闭"
!insertmacro MUI_FUNCTION_DESCRIPTION_END

; ------------------------------------------------------------ 卸载
Section "Uninstall"
  nsExec::ExecToLog 'taskkill /IM nav.exe /F'
  ; 等进程真正退出，否则 nav.exe 还占着文件，Delete 会失败
  Sleep 1500

  Delete /REBOOTOK "$INSTDIR\nav.exe"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\NOTICE"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\uninstall.exe"

  Delete "$SMPROGRAMS\${APP_NAME}.lnk"
  Delete "$SMPROGRAMS\卸载 ${APP_NAME}.lnk"
  Delete "$DESKTOP\${APP_NAME}.lnk"

  DeleteRegKey HKCU "${UNINST_KEY}"
  DeleteRegKey HKCU "Software\Nav"
  DeleteRegValue HKCU "${RUN_KEY}" "Nav"
  DeleteRegValue HKCU "${STARTUP_APPROVED_KEY}" "Nav"

  ; data 目录（数据库、附件、壁纸）保留，目录非空时 RMDir 不会删除
  RMDir "$INSTDIR"
SectionEnd
