Unicode true

!include "MUI2.nsh"

Name "Поток"
OutFile "Potok-Setup.exe"
InstallDir "$LOCALAPPDATA\Potok"
RequestExecutionLevel user
ShowInstDetails show

!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "Установка Потока"
!define MUI_WELCOMEPAGE_TEXT "Окно мастера сервисного центра.$\r$\n$\r$\nУстановщик положит программу в вашу папку и создаст ярлык на рабочем столе. Права администратора не нужны.$\r$\n$\r$\nДля заказов нужен PostgreSQL: пользователь darts, пароль darts, база darts, порт 5432."
!define MUI_FINISHPAGE_TITLE "Поток установлен"
!define MUI_FINISHPAGE_TEXT "Ярлык «Поток» лежит на рабочем столе.$\r$\n$\r$\nСайт клиента это же окно открывает на http://127.0.0.1:8741"
!define MUI_FINISHPAGE_RUN "$INSTDIR\potok.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Открыть Поток"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Russian"

Section "Поток"
  SetOutPath "$INSTDIR"
  File "potok.exe"
  CreateShortcut "$DESKTOP\Поток.lnk" "$INSTDIR\potok.exe"
  CreateDirectory "$SMPROGRAMS\Поток"
  CreateShortcut "$SMPROGRAMS\Поток\Поток.lnk" "$INSTDIR\potok.exe"
  CreateShortcut "$SMPROGRAMS\Поток\Удалить.lnk" "$INSTDIR\Uninstall.exe"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
SectionEnd

Section "Uninstall"
  Delete "$INSTDIR\potok.exe"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$DESKTOP\Поток.lnk"
  Delete "$SMPROGRAMS\Поток\Поток.lnk"
  Delete "$SMPROGRAMS\Поток\Удалить.lnk"
  RMDir "$SMPROGRAMS\Поток"
  RMDir "$INSTDIR"
SectionEnd
