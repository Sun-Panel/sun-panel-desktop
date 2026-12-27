Unicode true
Name "Sun-Panel Desktop"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\Sun-Panel Desktop"
InstallDirRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\SunPanelDesktop" "InstallLocation"
RequestExecutionLevel user
SetCompressor /SOLID lzma

!include "MUI2.nsh"
!define MUI_ICON "sun-panel.ico"
!define MUI_UNICON "sun-panel.ico"
!define MUI_FINISHPAGE_RUN "$INSTDIR\sun-panel-desktop.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Launch Sun-Panel Desktop"
!define MUI_DIRECTORYPAGE_TEXT_TOP "Choose the installation folder. Select a location your user account can write to (administrator privileges are not used)."
!insertmacro MUI_PAGE_WELCOME
!define MUI_PAGE_CUSTOMFUNCTION_LEAVE validateInstallDir
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "SimpChinese"

Function validateInstallDir
  ClearErrors
  CreateDirectory "$INSTDIR"
  IfErrors 0 check_write
  MessageBox MB_OK|MB_ICONSTOP "Cannot create the selected folder. Choose a location your user account can write to."
  Abort
check_write:
  ClearErrors
  FileOpen $0 "$INSTDIR\.sun-panel-write-test" w
  IfErrors 0 opened
  MessageBox MB_OK|MB_ICONSTOP "Cannot write to the selected folder. Choose a location your user account can write to."
  Abort
opened:
  FileClose $0
  Delete "$INSTDIR\.sun-panel-write-test"
FunctionEnd

Section "Install"
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  IfFileExists "$INSTDIR\sun-panel-desktop.exe" 0 install
  ClearErrors
  ExecWait '"$INSTDIR\sun-panel-desktop.exe" --shutdown' $0
  IfErrors stop_failed
  IntCmp $0 0 install
stop_failed:
  Abort "Close Sun-Panel Desktop before upgrading."
install:
  RMDir /r "$INSTDIR\server"
  File /r "${STAGE}\*"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\SunPanelDesktop" "InstallLocation" "$INSTDIR"
  CreateDirectory "$SMPROGRAMS\Sun-Panel Desktop"
  CreateShortCut "$SMPROGRAMS\Sun-Panel Desktop\Sun-Panel Desktop.lnk" "$INSTDIR\sun-panel-desktop.exe"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\SunPanelDesktop" "DisplayIcon" "$INSTDIR\sun-panel-desktop.exe,0"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\SunPanelDesktop" "DisplayName" "Sun-Panel Desktop"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\SunPanelDesktop" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\SunPanelDesktop" "UninstallString" '"$INSTDIR\Uninstall.exe"'
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  IfSilent preserve
  MessageBox MB_YESNOCANCEL|MB_ICONQUESTION|MB_DEFBUTTON2 "Also delete the database, configuration, and uploaded files?" IDYES purge IDNO preserve
  Abort
purge:
  ClearErrors
  ExecWait '"$INSTDIR\sun-panel-desktop.exe" --cleanup --purge-data' $0
  Goto cleaned
preserve:
  ClearErrors
  ExecWait '"$INSTDIR\sun-panel-desktop.exe" --cleanup' $0
cleaned:
  IfErrors cleanup_failed
  IntCmp $0 0 remove
cleanup_failed:
  Abort "Sun-Panel Desktop cleanup failed."
remove:
  Delete "$SMPROGRAMS\Sun-Panel Desktop\Sun-Panel Desktop.lnk"
  RMDir "$SMPROGRAMS\Sun-Panel Desktop"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\SunPanelDesktop"
  RMDir /r "$INSTDIR\server"
  Delete "$INSTDIR\sun-panel-desktop.exe"
  Delete "$INSTDIR\versions.json"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
SectionEnd
