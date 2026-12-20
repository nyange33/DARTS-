Unicode true

!include "MUI2.nsh"

Name "DARTS"
OutFile "DARTS-Setup.exe"
InstallDir "$LOCALAPPDATA\DARTS"
RequestExecutionLevel user
ShowInstDetails show

!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "Установка DARTS"
!define MUI_WELCOMEPAGE_TEXT "Окно мастера сервисного центра.$\r$\n$\r$\nУстановщик положит программу в вашу папку и создаст ярлык на рабочем столе. Права администратора не нужны.$\r$\n$\r$\nПользователь, пароль и база записаны в config.env рядом с программой. Для локальной базы в этом файле: пользователь darts, пароль 123, база darts, порт 5432. В рабочей среде пароль замените."
!define MUI_FINISHPAGE_TITLE "DARTS установлен"
!define MUI_FINISHPAGE_TEXT "Ярлык DARTS лежит на рабочем столе.$\r$\n$\r$\nСайт клиента это же окно открывает на http://127.0.0.1:8741"
!define MUI_FINISHPAGE_RUN "$INSTDIR\potok.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Открыть DARTS"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Russian"

Section "DARTS"
  SetOutPath "$INSTDIR"
  File "potok.exe"
  File "/oname=config.env" "../../config.env.example"
  CreateShortcut "$DESKTOP\DARTS.lnk" "$INSTDIR\potok.exe"
  CreateDirectory "$SMPROGRAMS\DARTS"
  CreateShortcut "$SMPROGRAMS\DARTS\DARTS.lnk" "$INSTDIR\potok.exe"
  CreateShortcut "$SMPROGRAMS\DARTS\Удалить.lnk" "$INSTDIR\Uninstall.exe"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
SectionEnd

Section "Uninstall"
  Delete "$INSTDIR\potok.exe"
  Delete "$INSTDIR\config.env"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$DESKTOP\DARTS.lnk"
  Delete "$SMPROGRAMS\DARTS\DARTS.lnk"
  Delete "$SMPROGRAMS\DARTS\Удалить.lnk"
  RMDir "$SMPROGRAMS\DARTS"
  RMDir "$INSTDIR"
SectionEnd
