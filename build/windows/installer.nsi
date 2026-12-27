; Per-user installer. It needs no administrator rights, except to make this
; computer a hub or an agent, which "sysvira setup" does.
Unicode true
!include "MUI2.nsh"
!include "x64.nsh"
!include "nsDialogs.nsh"
!include "LogicLib.nsh"

!ifndef VERSION
  !error "Pass -DVERSION=x.y.z"
!endif
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sysvira"

Name "Sysvira"
BrandingText "Sysvira ${VERSION}"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\Sysvira"
InstallDirRegKey HKCU "${UNINSTALL_KEY}" "InstallLocation"
RequestExecutionLevel user
SetCompressor /SOLID lzma
ManifestDPIAware true

Var Installed ; what this computer already is, or empty
Var Role      ; "none", "hub", "agent" or "update"
Var Address
Var Port
Var Admin
Var Password
Var Firewall
Var Key
Var Share
Var Done
Var RunText ; the finish page opens the hub or only this computer
Var RunArgs
Var Control1
Var Control2
Var Control3
Var Control4
Var Control5
Var Control6

VIProductVersion "${VERSION4}"
VIAddVersionKey "ProductName" "Sysvira"
VIAddVersionKey "FileDescription" "Sysvira installer"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Copyright (c) 2026 vanam-san"

!define MUI_ICON "${ICON}"
!define MUI_UNICON "${ICON}"
!define MUI_ABORTWARNING
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "${ROOT}\LICENSE"
!insertmacro MUI_PAGE_DIRECTORY
Page custom RolePage RoleLeave
Page custom HubPage HubLeave
Page custom AgentPage AgentLeave
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_TEXT "$Done"
!define MUI_FINISHPAGE_TEXT_LARGE
!define MUI_FINISHPAGE_RUN "$INSTDIR\sysvira-desktop.exe"
!define MUI_FINISHPAGE_RUN_TEXT "$RunText"
!define MUI_FINISHPAGE_RUN_PARAMETERS "$RunArgs"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONSTOP "Sysvira needs 64-bit Windows 10 or 11." /SD IDOK
    Abort
  ${EndIf}
  StrCpy $Done "Sysvira is installed."
  StrCpy $RunText "&Open Sysvira"
  StrCpy $RunArgs ""
  SetRegView 64
  ReadRegStr $0 HKLM "SYSTEM\CurrentControlSet\Services\sysvira-hub" "ImagePath"
  ReadRegStr $1 HKLM "SYSTEM\CurrentControlSet\Services\sysvira-agent" "ImagePath"
  ${If} $0 != ""
  ${AndIf} $1 != ""
    StrCpy $Installed "a hub and an agent"
  ${ElseIf} $0 != ""
    StrCpy $Installed "a hub"
  ${ElseIf} $1 != ""
    StrCpy $Installed "an agent"
  ${EndIf}
FunctionEnd

Function RolePage
  !insertmacro MUI_HEADER_TEXT "What should this computer do?" "You can change this later by running the installer again."
  nsDialogs::Create 1018
  Pop $0
  ${If} $Installed != ""
    ${NSD_CreateRadioButton} 0 0 100% 12u "&Update and keep the current role"
    Pop $Control4
    ${NSD_CreateLabel} 12u 13u 95% 10u "This computer is $Installed. The connection, settings and history stay."
    Pop $0
  ${EndIf}
  ${NSD_CreateRadioButton} 0 30u 100% 12u "&Only monitor this computer"
  Pop $Control1
  ${NSD_CreateLabel} 12u 43u 95% 10u "Nothing is sent anywhere and no port is open."
  Pop $0
  ${NSD_CreateRadioButton} 0 60u 100% 12u "&Hub"
  Pop $Control2
  ${NSD_CreateLabel} 12u 73u 95% 10u "Receive readings from other machines and show them in Sysvira or a browser."
  Pop $0
  ${NSD_CreateRadioButton} 0 90u 100% 12u "&Agent"
  Pop $Control3
  ${NSD_CreateLabel} 12u 103u 95% 10u "Send readings from this computer to a hub. You need a key from the hub."
  Pop $0
  ${NSD_CreateLabel} 0 125u 100% 10u "Hub and Agent need administrator approval."
  Pop $0
  ${If} $Role == "hub"
    ${NSD_Check} $Control2
  ${ElseIf} $Role == "agent"
    ${NSD_Check} $Control3
  ${ElseIf} $Installed != ""
  ${AndIf} $Role != "none"
    ${NSD_Check} $Control4
  ${Else}
    ${NSD_Check} $Control1
  ${EndIf}
  nsDialogs::Show
FunctionEnd

Function RoleLeave
  StrCpy $Role "none"
  ${NSD_GetState} $Control2 $0
  ${If} $0 == ${BST_CHECKED}
    StrCpy $Role "hub"
  ${EndIf}
  ${NSD_GetState} $Control3 $0
  ${If} $0 == ${BST_CHECKED}
    StrCpy $Role "agent"
  ${EndIf}
  ${If} $Installed != ""
    ${NSD_GetState} $Control4 $0
    ${If} $0 == ${BST_CHECKED}
      StrCpy $Role "update"
    ${EndIf}
  ${EndIf}
FunctionEnd

Function HubPage
  ${If} $Role != "hub"
    Abort
  ${EndIf}
  !insertmacro MUI_HEADER_TEXT "Set up the hub" "Agents and browsers connect to this address."
  ${If} $Address == ""
    ReadEnvStr $Address COMPUTERNAME
    StrCpy $Port "8443"
    StrCpy $Admin "admin"
    StrCpy $Firewall "0"
  ${EndIf}
  nsDialogs::Create 1018
  Pop $0
  ${NSD_CreateLabel} 0 0 60% 10u "Add&ress of this computer"
  Pop $0
  ${NSD_CreateText} 0 11u 62% 13u $Address
  Pop $Control1
  ${NSD_CreateLabel} 66% 0 34% 10u "&Port"
  Pop $0
  ${NSD_CreateNumber} 66% 11u 33% 13u $Port
  Pop $Control2
  ${NSD_CreateLabel} 0 32u 100% 10u "Administrator na&me"
  Pop $0
  ${NSD_CreateText} 0 43u 62% 13u $Admin
  Pop $Control3
  ${NSD_CreateLabel} 0 64u 100% 10u "Pass&word, at least 12 characters"
  Pop $0
  ${NSD_CreatePassword} 0 75u 62% 13u ""
  Pop $Control4
  ${NSD_CreateCheckbox} 0 98u 100% 12u "A&llow this port through Windows Firewall on private networks"
  Pop $Control5
  ${If} $Firewall == "1"
    ${NSD_Check} $Control5
  ${EndIf}
  ${NSD_CreateLabel} 0 116u 100% 20u "The hub runs as a Windows service, also when nobody is signed in. Without the firewall rule, other machines may not reach it."
  Pop $0
  nsDialogs::Show
FunctionEnd

Function HubLeave
  ${NSD_GetText} $Control1 $Address
  ${NSD_GetText} $Control2 $Port
  ${NSD_GetText} $Control3 $Admin
  ${NSD_GetText} $Control4 $Password
  ${NSD_GetState} $Control5 $Firewall
  StrLen $0 $Password
  ${If} $Address == ""
  ${OrIf} $Port == ""
  ${OrIf} $Admin == ""
    MessageBox MB_OK|MB_ICONEXCLAMATION "Fill in the address, port and name."
    Abort
  ${ElseIf} $0 < 12
    MessageBox MB_OK|MB_ICONEXCLAMATION "The password needs at least 12 characters."
    Abort
  ${EndIf}
FunctionEnd

Function AgentPage
  ${If} $Role != "agent"
    Abort
  ${EndIf}
  !insertmacro MUI_HEADER_TEXT "Connect to a hub" "A person has to accept this computer on the hub before it sends anything."
  nsDialogs::Create 1018
  Pop $0
  ${NSD_CreateLabel} 0 0 100% 10u "&Key from the hub"
  Pop $0
  ${NSD_CreateText} 0 11u 100% 13u $Key
  Pop $Control1
  ${NSD_CreateLabel} 0 32u 100% 20u "The hub gets readings: CPU, memory, disks, network and sensors. Command lines and file names are never sent. Also share:"
  Pop $0
  ${NSD_CreateCheckbox} 0 54u 100% 12u "&Events"
  Pop $Control2
  ${NSD_Check} $Control2
  ${NSD_CreateCheckbox} 0 68u 100% 12u "&Services and startup"
  Pop $Control3
  ${NSD_Check} $Control3
  ${NSD_CreateCheckbox} 0 82u 100% 12u "A&pp names and what each app uses"
  Pop $Control4
  ${NSD_CreateCheckbox} 0 96u 100% 12u "Netwo&rk connections"
  Pop $Control5
  ${NSD_CreateCheckbox} 0 110u 100% 12u "&Containers"
  Pop $Control6
  ${NSD_CreateLabel} 0 126u 100% 10u "The hub can't change anything on this computer."
  Pop $0
  nsDialogs::Show
FunctionEnd

!macro AddShare CONTROL NAME
  ${NSD_GetState} ${CONTROL} $0
  ${If} $0 == ${BST_CHECKED}
    StrCpy $Share "$Share,${NAME}"
  ${EndIf}
!macroend

Function AgentLeave
  ${NSD_GetText} $Control1 $Key
  StrCpy $0 $Key 4
  ${If} $0 != "svk_"
    MessageBox MB_OK|MB_ICONEXCLAMATION "Paste the whole key from the hub. It starts with svk_."
    Abort
  ${EndIf}
  StrCpy $Share "none"
  !insertmacro AddShare $Control2 "events"
  !insertmacro AddShare $Control3 "services"
  !insertmacro AddShare $Control4 "apps"
  !insertmacro AddShare $Control5 "connections"
  !insertmacro AddShare $Control6 "containers"
FunctionEnd

; Secrets go through a file that only this account and administrators can read,
; because other programs can see command lines. Setup deletes the file.
Function RunSetup
  InitPluginsDir
  System::Call 'kernel32::GetTickCount64() l.r1'
  FileOpen $0 "$PLUGINSDIR\answers" w
  FileWriteUTF16LE /BOM $0 "number=$1$\r$\nrole=$Role$\r$\naddress=$Address:$Port$\r$\nadmin=$Admin$\r$\n"
  FileWriteUTF16LE $0 "password=$Password$\r$\n"
  FileWriteUTF16LE $0 "firewall=$Firewall$\r$\nshare=$Share$\r$\n"
  FileWriteUTF16LE $0 "key=$Key$\r$\n"
  FileClose $0
  StrCpy $Password ""
  StrCpy $Key ""
  DetailPrint "Setting up the service. Windows asks for an administrator."
  ClearErrors
  ExecShellWait "runas" "$INSTDIR\sysvira.exe" 'setup --answers "$PLUGINSDIR\answers"' SW_HIDE
  ${If} ${Errors}
    Delete "$PLUGINSDIR\answers"
    StrCpy $Done "Sysvira is installed, but an administrator didn't approve the hub or agent. Run this installer again to try once more."
    Return
  ${EndIf}
  Delete "$PLUGINSDIR\answers"
  SetShellVarContext all
  StrCpy $2 ""
  ClearErrors
  FileOpen $0 "$APPDATA\Sysvira\setup-result.txt" r
  ${IfNot} ${Errors}
    FileRead $0 $2
    FileClose $0
  ${EndIf}
  SetShellVarContext current
  ; The result starts with the number, so an old one is never shown.
  StrLen $3 $1
  StrCpy $4 $2 $3
  IntOp $3 $3 + 1
  StrCpy $5 $2 5 $3
  IntOp $6 $3 + 5
  StrCpy $6 $2 "" $6
  ${If} $4 != $1
    StrCpy $Done "Sysvira is installed, but setting up the hub or agent failed. In an administrator's terminal, run: sysvira setup"
  ${ElseIf} $5 == "code "
    StrCpy $Done "This computer asked the hub to connect.$\r$\n$\r$\nCheck that the hub shows this code: $6$\r$\n$\r$\nYou can close this window. The agent keeps waiting for the hub's answer. Settings in Sysvira show the state."
  ${ElseIf} $5 == "error"
    StrCpy $Done "Sysvira is installed, but not everything worked:$\r$\n$\r$\n$6"
  ${ElseIf} $Role == "hub"
    StrCpy $RunText "&Open the hub in Sysvira"
    StrCpy $RunArgs "--hub"
    StrCpy $Done "The hub is running. It starts with this computer, also when nobody is signed in.$\r$\n$\r$\nSign in as $Admin, then create a key for each agent.$\r$\n$\r$\nPhones and other computers can open https://$Address:$Port in a browser. It warns the first time, because the hub made its own certificate."
  ${ElseIf} $Role == "none"
    StrCpy $Done "Sysvira is installed. This computer is no longer $Installed. Its data stays in ProgramData."
  ${Else}
    StrCpy $Done "Sysvira is updated. This computer is still $Installed."
  ${EndIf}
FunctionEnd

Section
  SetOutPath "$INSTDIR"
  ; A running copy locks its file, so ask for it to be closed.
  retry:
  ClearErrors
  File "/oname=sysvira-desktop.exe" "${BIN}\sysvira-desktop.exe"
  IfErrors 0 +3
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "Close Sysvira, also in the tray, and try again." /SD IDCANCEL IDRETRY retry
    Abort "Sysvira is still running."
  File "/oname=sysvira.exe" "${BIN}\sysvira.exe"
  File "/oname=LICENSE.txt" "${ROOT}\LICENSE"
  File "/oname=THIRD_PARTY_NOTICES.txt" "${ROOT}\THIRD_PARTY_NOTICES.md"

  ; Windows 11 and updated Windows 10 already include WebView2.
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  StrCmp $0 "" 0 webview_ready
  ReadRegStr $0 HKCU "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  StrCmp $0 "" 0 webview_ready
    DetailPrint "Installing Microsoft WebView2"
    InitPluginsDir
    File "/oname=$PLUGINSDIR\webview2.exe" "${WEBVIEW}"
    ExecWait '"$PLUGINSDIR\webview2.exe" /silent /install'
  webview_ready:

  ; Silent installs have no pages, so they never change the role.
  ${If} $Role == "hub"
  ${OrIf} $Role == "agent"
  ${OrIf} $Role == "update"
    Call RunSetup
  ${ElseIf} $Role == "none"
  ${AndIf} $Installed != ""
    Call RunSetup
  ${EndIf}

  CreateShortcut "$SMPROGRAMS\Sysvira.lnk" "$INSTDIR\sysvira-desktop.exe"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "Sysvira"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "vanam-san"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\sysvira-desktop.exe"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "URLInfoAbout" "https://github.com/vanam-san/sysvira"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
SectionEnd

; Removes only what the installer added. Settings and saved scans stay.
Section "Uninstall"
  SetRegView 64
  ReadRegStr $0 HKLM "SYSTEM\CurrentControlSet\Services\sysvira-hub" "ImagePath"
  ReadRegStr $1 HKLM "SYSTEM\CurrentControlSet\Services\sysvira-agent" "ImagePath"
  ${If} "$0$1" != ""
    MessageBox MB_YESNO|MB_ICONQUESTION "This computer is also a Sysvira hub or agent. Remove that service too? Its data stays. Windows asks for an administrator." /SD IDNO IDNO keep_service
    ExecShellWait "runas" "$INSTDIR\sysvira.exe" "setup --remove" SW_HIDE
    keep_service:
  ${EndIf}
  ClearErrors
  Delete "$INSTDIR\sysvira-desktop.exe"
  IfErrors 0 +3
    MessageBox MB_OK|MB_ICONEXCLAMATION "Close Sysvira, also in the tray, and uninstall again." /SD IDOK
    Abort
  Delete "$INSTDIR\sysvira.exe"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\THIRD_PARTY_NOTICES.txt"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\Sysvira.lnk"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
SectionEnd
