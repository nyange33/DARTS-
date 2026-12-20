Unicode true

!include "MUI2.nsh"
!include "nsDialogs.nsh"
!include "LogicLib.nsh"

Name "DARTS"
OutFile "DARTS-Setup.exe"
InstallDir "$LOCALAPPDATA\DARTS"
RequestExecutionLevel user
ShowInstDetails show

!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "Установка DARTS"
!define MUI_WELCOMEPAGE_TEXT "Окно мастера сервисного центра.$\r$\n$\r$\nУстановщик положит программу в вашу папку и создаст ярлык на рабочем столе. Права администратора не нужны.$\r$\n$\r$\nДальше укажите название мастерской и подключение к базе. Если базы ещё нет, можно оставить значения по умолчанию и поправить их потом в окне DARTS."
!define MUI_FINISHPAGE_TITLE "DARTS установлен"
!define MUI_FINISHPAGE_TEXT "Ярлык DARTS лежит на рабочем столе.$\r$\n$\r$\nСайт клиента это же окно открывает на http://127.0.0.1:8741"
!define MUI_FINISHPAGE_RUN "$INSTDIR\DARTS.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Открыть DARTS"

Var CompanyName
Var CompanyAddress
Var DbHost
Var DbPort
Var DbUser
Var DbPassword
Var DbName
Var ServerURL
Var Dialog
Var Label
Var FieldCompany
Var FieldAddress
Var FieldHost
Var FieldPort
Var FieldUser
Var FieldPassword
Var FieldName
Var FieldServer

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
Page custom CompanyPage CompanyLeave
Page custom AddressPage AddressLeave
Page custom DatabasePage DatabaseLeave
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Russian"

Function .onInit
  StrCpy $CompanyName "DARTS"
  StrCpy $CompanyAddress ""
  StrCpy $DbHost "127.0.0.1"
  StrCpy $DbPort "5432"
  StrCpy $DbUser "darts"
  StrCpy $DbPassword ""
  StrCpy $DbName "darts"
  StrCpy $ServerURL ""
FunctionEnd

Function CompanyPage
  !insertmacro MUI_HEADER_TEXT "Мастерская" "Название увидят клиенты на сайте."
  nsDialogs::Create 1018
  Pop $Dialog
  ${If} $Dialog == error
    Abort
  ${EndIf}
  ${NSD_CreateLabel} 0 0 100% 24u "Название компании"
  Pop $Label
  ${NSD_CreateText} 0 28u 100% 14u "$CompanyName"
  Pop $FieldCompany
  nsDialogs::Show
FunctionEnd

Function CompanyLeave
  ${NSD_GetText} $FieldCompany $CompanyName
FunctionEnd

Function AddressPage
  !insertmacro MUI_HEADER_TEXT "Адрес" "Адрес мастерской для сайта и квитанций."
  nsDialogs::Create 1018
  Pop $Dialog
  ${If} $Dialog == error
    Abort
  ${EndIf}
  ${NSD_CreateLabel} 0 0 100% 24u "Адрес компании"
  Pop $Label
  ${NSD_CreateText} 0 28u 100% 14u "$CompanyAddress"
  Pop $FieldAddress
  nsDialogs::Show
FunctionEnd

Function AddressLeave
  ${NSD_GetText} $FieldAddress $CompanyAddress
FunctionEnd

Function DatabasePage
  !insertmacro MUI_HEADER_TEXT "База данных" "PostgreSQL на этом компьютере или в сети. Пароль скрыт."
  nsDialogs::Create 1018
  Pop $Dialog
  ${If} $Dialog == error
    Abort
  ${EndIf}

  ${NSD_CreateLabel} 0 0 48% 12u "Адрес (IP)"
  Pop $Label
  ${NSD_CreateText} 0 13u 48% 12u "$DbHost"
  Pop $FieldHost

  ${NSD_CreateLabel} 52% 0 48% 12u "Порт"
  Pop $Label
  ${NSD_CreateText} 52% 13u 48% 12u "$DbPort"
  Pop $FieldPort

  ${NSD_CreateLabel} 0 30u 48% 12u "Пользователь"
  Pop $Label
  ${NSD_CreateText} 0 43u 48% 12u "$DbUser"
  Pop $FieldUser

  ${NSD_CreateLabel} 52% 30u 48% 12u "Пароль"
  Pop $Label
  ${NSD_CreatePassword} 52% 43u 48% 12u "$DbPassword"
  Pop $FieldPassword

  ${NSD_CreateLabel} 0 60u 48% 12u "Имя базы"
  Pop $Label
  ${NSD_CreateText} 0 73u 48% 12u "$DbName"
  Pop $FieldName

  ${NSD_CreateLabel} 0 90u 100% 12u "Адрес центрального сервера (необязательно)"
  Pop $Label
  ${NSD_CreateText} 0 103u 100% 12u "$ServerURL"
  Pop $FieldServer

  ${NSD_CreateLabel} 0 120u 100% 24u "Для своего компьютера оставьте SERVER_URL пустым. Работник в другом месте указывает адрес сервера мастерской."
  Pop $Label
  nsDialogs::Show
FunctionEnd

Function DatabaseLeave
  ${NSD_GetText} $FieldHost $DbHost
  ${NSD_GetText} $FieldPort $DbPort
  ${NSD_GetText} $FieldUser $DbUser
  ${NSD_GetText} $FieldPassword $DbPassword
  ${NSD_GetText} $FieldName $DbName
  ${NSD_GetText} $FieldServer $ServerURL
FunctionEnd

Function WriteConfig
  FileOpen $0 "$INSTDIR\config.env" w
  FileWriteUTF16LE /BOM $0 "POSTGRES_USER=$DbUser$\r$\n"
  FileWriteUTF16LE $0 "POSTGRES_PASSWORD=$DbPassword$\r$\n"
  FileWriteUTF16LE $0 "POSTGRES_DB=$DbName$\r$\n"
  FileWriteUTF16LE $0 "DB_HOST=$DbHost$\r$\n"
  FileWriteUTF16LE $0 "DB_PORT=$DbPort$\r$\n"
  FileWriteUTF16LE $0 "ADDR=127.0.0.1:8741$\r$\n"
  FileWriteUTF16LE $0 "DATA_DIR=data$\r$\n"
  FileWriteUTF16LE $0 "DARTS_ENV=local$\r$\n"
  FileWriteUTF16LE $0 "COMPANY_NAME=$CompanyName$\r$\n"
  FileWriteUTF16LE $0 "COMPANY_ADDRESS=$CompanyAddress$\r$\n"
  ${If} $ServerURL != ""
    FileWriteUTF16LE $0 "SERVER_URL=$ServerURL$\r$\n"
  ${EndIf}
  FileClose $0
FunctionEnd

Section "DARTS"
  SetOutPath "$INSTDIR"
  File "DARTS.exe"
  Delete "$INSTDIR\potok.exe"
  Call WriteConfig
  CreateShortcut "$DESKTOP\DARTS.lnk" "$INSTDIR\DARTS.exe"
  CreateDirectory "$SMPROGRAMS\DARTS"
  CreateShortcut "$SMPROGRAMS\DARTS\DARTS.lnk" "$INSTDIR\DARTS.exe"
  CreateShortcut "$SMPROGRAMS\DARTS\Удалить.lnk" "$INSTDIR\Uninstall.exe"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
SectionEnd

Section "Uninstall"
  Delete "$INSTDIR\DARTS.exe"
  Delete "$INSTDIR\potok.exe"
  Delete "$INSTDIR\config.env"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$DESKTOP\DARTS.lnk"
  Delete "$SMPROGRAMS\DARTS\DARTS.lnk"
  Delete "$SMPROGRAMS\DARTS\Удалить.lnk"
  RMDir "$SMPROGRAMS\DARTS"
  RMDir "$INSTDIR"
SectionEnd
