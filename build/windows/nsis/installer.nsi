Unicode true

!ifndef APP_VERSION
  !define APP_VERSION "0.0.1"
!endif
!ifndef WIN_VERSION
  !define WIN_VERSION "0.0.1.0"
!endif
!ifndef INSTALL_SCOPE
  !define INSTALL_SCOPE "user"
!endif
!ifndef TARGET_ARCH
  !define TARGET_ARCH "amd64"
!endif
!ifndef BINARY_PATH
  !define BINARY_PATH "..\..\..\bin\ClipHub.exe"
!endif
!ifndef OUT_FILE
  !define OUT_FILE "..\..\..\dist\ClipHub-setup.exe"
!endif

!define APP_NAME "ClipHub"
!define APP_COMPANY "ClipHub"
!define APP_EXE "ClipHub.exe"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\ClipHub"

!if "${INSTALL_SCOPE}" == "machine"
  RequestExecutionLevel admin
!else
  RequestExecutionLevel user
!endif

!include "MUI2.nsh"
!include "x64.nsh"
!include "LogicLib.nsh"
!include "FileFunc.nsh"

VIProductVersion "${WIN_VERSION}"
VIFileVersion    "${WIN_VERSION}"
VIAddVersionKey "CompanyName"     "${APP_COMPANY}"
VIAddVersionKey "FileDescription" "${APP_NAME} Installer"
VIAddVersionKey "ProductVersion"  "${APP_VERSION}"
VIAddVersionKey "FileVersion"     "${WIN_VERSION}"
VIAddVersionKey "LegalCopyright"  "Copyright © 2026 ${APP_COMPANY}"
VIAddVersionKey "ProductName"     "${APP_NAME}"

ManifestDPIAware true

Name "${APP_NAME}"
OutFile "${OUT_FILE}"
!if "${INSTALL_SCOPE}" == "machine"
  InstallDir "$PROGRAMFILES64\${APP_NAME}"
  InstallDirRegKey HKLM "${UNINST_KEY}" "InstallLocation"
!else
  InstallDir "$LOCALAPPDATA\Programs\${APP_NAME}"
  InstallDirRegKey HKCU "${UNINST_KEY}" "InstallLocation"
!endif
ShowInstDetails show

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP_EXE}"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "SimpChinese"

Function .onInit
  !if "${TARGET_ARCH}" == "arm64"
    ${IfNot} ${IsNativeARM64}
      MessageBox MB_OK|MB_ICONSTOP "This installer requires a 64-bit ARM (ARM64) version of Windows."
      Abort
    ${EndIf}
  !else
    ${IfNot} ${IsNativeAMD64}
      MessageBox MB_OK|MB_ICONSTOP "This installer requires a 64-bit (x64) version of Windows."
      Abort
    ${EndIf}
  !endif
  !if "${INSTALL_SCOPE}" == "machine"
    SetShellVarContext all
  !else
    SetShellVarContext current
  !endif
FunctionEnd

Function un.onInit
  !if "${INSTALL_SCOPE}" == "machine"
    SetShellVarContext all
  !else
    SetShellVarContext current
  !endif
FunctionEnd

!macro CloseRunningApp
  nsExec::Exec 'taskkill /IM "${APP_EXE}" /T'
  Pop $0
  ${If} $0 == 0
    Sleep 800
  ${EndIf}
  nsExec::Exec 'taskkill /F /IM "${APP_EXE}" /T'
  Pop $0
  ${If} $0 == 0
    Sleep 500
  ${EndIf}
!macroend

Section "Install"
  !insertmacro CloseRunningApp
  SetOutPath "$INSTDIR"
  File "/oname=${APP_EXE}" "${BINARY_PATH}"

  CreateShortcut "$SMPROGRAMS\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"
  CreateShortcut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"

  WriteUninstaller "$INSTDIR\uninstall.exe"

  SetRegView 64
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0

  !if "${INSTALL_SCOPE}" == "machine"
    WriteRegStr HKLM "${UNINST_KEY}" "DisplayName" "${APP_NAME}"
    WriteRegStr HKLM "${UNINST_KEY}" "DisplayVersion" "${APP_VERSION}"
    WriteRegStr HKLM "${UNINST_KEY}" "Publisher" "${APP_COMPANY}"
    WriteRegStr HKLM "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
    WriteRegStr HKLM "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\${APP_EXE}"
    WriteRegStr HKLM "${UNINST_KEY}" "UninstallString" "$\"$INSTDIR\uninstall.exe$\""
    WriteRegStr HKLM "${UNINST_KEY}" "QuietUninstallString" "$\"$INSTDIR\uninstall.exe$\" /S"
    WriteRegDWORD HKLM "${UNINST_KEY}" "NoModify" 1
    WriteRegDWORD HKLM "${UNINST_KEY}" "NoRepair" 1
    WriteRegDWORD HKLM "${UNINST_KEY}" "EstimatedSize" "$0"
  !else
    WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "${APP_NAME}"
    WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${APP_VERSION}"
    WriteRegStr HKCU "${UNINST_KEY}" "Publisher" "${APP_COMPANY}"
    WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
    WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\${APP_EXE}"
    WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" "$\"$INSTDIR\uninstall.exe$\""
    WriteRegStr HKCU "${UNINST_KEY}" "QuietUninstallString" "$\"$INSTDIR\uninstall.exe$\" /S"
    WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
    WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
    WriteRegDWORD HKCU "${UNINST_KEY}" "EstimatedSize" "$0"
  !endif
SectionEnd

Section "Uninstall"
  !insertmacro CloseRunningApp
  Delete "$SMPROGRAMS\${APP_NAME}.lnk"
  Delete "$DESKTOP\${APP_NAME}.lnk"

  Delete "$INSTDIR\${APP_EXE}"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"

  SetRegView 64
  !if "${INSTALL_SCOPE}" == "machine"
    DeleteRegKey HKLM "${UNINST_KEY}"
  !else
    DeleteRegKey HKCU "${UNINST_KEY}"
  !endif
SectionEnd
