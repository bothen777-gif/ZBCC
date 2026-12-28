Unicode true
!include MUI2.nsh
!include WinVer.nsh
!include x64.nsh
!define APP "招标信息采集器"
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\ZhaobiaoCaiji"
Name "${APP}"
!ifdef WIN7
OutFile "ZhaobiaoCaiji-Setup-Win7-1.3.2.exe"
!else
OutFile "ZhaobiaoCaiji-Setup-1.3.2.exe"
!endif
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
VIProductVersion 1.1.3.2
VIAddVersionKey /LANG=2052 ProductName "${APP}"
VIAddVersionKey /LANG=2052 FileDescription "${APP} 安装程序"
VIAddVersionKey /LANG=2052 FileVersion 1.3.2
VIAddVersionKey /LANG=2052 LegalCopyright ""
Function .onInit
 ${IfNot} ${RunningX64}
  MessageBox MB_ICONSTOP "这个软件只支持 64 位 Windows。" /SD IDOK
  Abort
 ${EndIf}
!ifdef WIN7
 ${IfNot} ${AtLeastWin7}
  MessageBox MB_ICONSTOP "这个安装包需要 Windows 7 SP1 或更新的系统。" /SD IDOK
  Abort
 ${EndIf}
 ${If} ${IsWin7}
 ${AndIfNot} ${AtLeastServicePack} 1
  MessageBox MB_ICONSTOP "请先给 Windows 7 安装 SP1 补丁。" /SD IDOK
  Abort
 ${EndIf}
!else
 ${IfNot} ${AtLeastWin10}
  MessageBox MB_ICONSTOP "这个安装包只支持 Windows 10 和 11。$\r$\nWindows 7 请下载名字里带 Win7 的安装包。" /SD IDOK
  Abort
 ${EndIf}
!endif
FunctionEnd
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
!ifdef WIN7
 File /r win7\*.*
!else
 File ZhaobiaoCaiji.exe
!endif
 WriteUninstaller "$INSTDIR\uninstall.exe"
 ; Windows 按文件路径缓存图标，所以用单独的新文件名，并通知系统刷新
 File "/oname=gavel.ico" app.ico
 Delete "$SMPROGRAMS\${APP}.lnk"
 Delete "$DESKTOP\${APP}.lnk"
 CreateShortcut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\ZhaobiaoCaiji.exe" "" "$INSTDIR\gavel.ico" 0
 CreateShortcut "$DESKTOP\${APP}.lnk" "$INSTDIR\ZhaobiaoCaiji.exe" "" "$INSTDIR\gavel.ico" 0
 System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0x1000, p 0, p 0)'
 WriteRegStr HKCU "${KEY}" DisplayName "${APP}"
 WriteRegStr HKCU "${KEY}" DisplayVersion 1.3.2
 WriteRegStr HKCU "${KEY}" DisplayIcon "$INSTDIR\gavel.ico"
 WriteRegStr HKCU "${KEY}" InstallLocation "$INSTDIR"
 WriteRegStr HKCU "${KEY}" UninstallString '"$INSTDIR\uninstall.exe"'
SectionEnd
Section Uninstall
 Call un.WaitClosed
 Delete "$INSTDIR\ZhaobiaoCaiji.exe"
 Delete "$INSTDIR\uninstall.exe"
 Delete "$INSTDIR\gavel.ico"
 RMDir /r "$INSTDIR\resources"
 RMDir /r "$INSTDIR\locales"
 Delete "$INSTDIR\*.dll"
 Delete "$INSTDIR\*.pak"
 Delete "$INSTDIR\*.bin"
 Delete "$INSTDIR\icudtl.dat"
 Delete "$INSTDIR\vk_swiftshader_icd.json"
 Delete "$INSTDIR\LICENSE*"
 Delete "$INSTDIR\version"
 RMDir "$INSTDIR"
 Delete "$SMPROGRAMS\${APP}.lnk"
 Delete "$DESKTOP\${APP}.lnk"
 DeleteRegKey HKCU "${KEY}"
 MessageBox MB_YESNO|MB_ICONQUESTION "采集到的招标信息也一起删除吗？" /SD IDNO IDNO keep
 RMDir /r "$LOCALAPPDATA\ZhaobiaoCaiji"
 keep:
SectionEnd
