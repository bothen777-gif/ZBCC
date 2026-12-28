Unicode true
!include MUI2.nsh
!define APP "招标信息采集器"
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\ZhaobiaoCaiji"
Name "${APP}"
OutFile "ZhaobiaoCaiji-Setup-1.0.0.exe"
RequestExecutionLevel user
InstallDir "$LOCALAPPDATA\Programs\ZhaobiaoCaiji"
InstallDirRegKey HKCU "${KEY}" "InstallLocation"
SetCompressor /SOLID lzma
!define MUI_ICON app.ico
!define MUI_UNICON app.ico
!define MUI_FINISHPAGE_RUN "$INSTDIR\ZhaobiaoCaiji.exe"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE SimpChinese
VIProductVersion 1.0.0.0
VIAddVersionKey /LANG=2052 ProductName "${APP}"
VIAddVersionKey /LANG=2052 FileDescription "${APP} 安装程序"
VIAddVersionKey /LANG=2052 FileVersion 1.0.0
VIAddVersionKey /LANG=2052 LegalCopyright ""
!macro CLOSED un
Function ${un}WaitClosed
 again:
 IfFileExists "$INSTDIR\ZhaobiaoCaiji.exe" 0 ok
 ClearErrors
 FileOpen $0 "$INSTDIR\ZhaobiaoCaiji.exe" a
 IfErrors 0 closeok
 MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "软件正在运行，请先关闭它再点“重试”。" /SD IDCANCEL IDRETRY again
 Abort
 closeok:
 FileClose $0
 ok:
FunctionEnd
!macroend
!insertmacro CLOSED ""
!insertmacro CLOSED "un."
Section
 Call WaitClosed
 SetOutPath "$INSTDIR"
 File ZhaobiaoCaiji.exe
 WriteUninstaller "$INSTDIR\uninstall.exe"
 CreateShortcut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\ZhaobiaoCaiji.exe"
 CreateShortcut "$DESKTOP\${APP}.lnk" "$INSTDIR\ZhaobiaoCaiji.exe"
 WriteRegStr HKCU "${KEY}" DisplayName "${APP}"
 WriteRegStr HKCU "${KEY}" DisplayVersion 1.0.0
 WriteRegStr HKCU "${KEY}" DisplayIcon "$INSTDIR\ZhaobiaoCaiji.exe"
 WriteRegStr HKCU "${KEY}" InstallLocation "$INSTDIR"
 WriteRegStr HKCU "${KEY}" UninstallString '"$INSTDIR\uninstall.exe"'
SectionEnd
Section Uninstall
 Call un.WaitClosed
 Delete "$INSTDIR\ZhaobiaoCaiji.exe"
 Delete "$INSTDIR\uninstall.exe"
 RMDir "$INSTDIR"
 Delete "$SMPROGRAMS\${APP}.lnk"
 Delete "$DESKTOP\${APP}.lnk"
 DeleteRegKey HKCU "${KEY}"
 MessageBox MB_YESNO|MB_ICONQUESTION "采集到的招标信息也一起删除吗？" /SD IDNO IDNO keep
 RMDir /r "$LOCALAPPDATA\ZhaobiaoCaiji"
 keep:
SectionEnd
