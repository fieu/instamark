; Instamark's additions to the installer that MyGo makes.

!define INSTALLER_DIR "${__FILEDIR__}"

; The picture beside the last page, in place of NSIS's own. A silent install
; shows no pages.
!macro customInstall
  ${IfNot} ${Silent}
    InitPluginsDir
    File "/oname=$PLUGINSDIR\modern-wizard.bmp" "${INSTALLER_DIR}/sidebar.bmp"
  ${EndIf}
!macroend

; The ffmpeg that the app may have downloaded. The folder goes only if nothing
; else is in it.
!macro customUnInstall
  Delete "$LOCALAPPDATA\Instamark\ffmpeg-*"
  Delete "$LOCALAPPDATA\Instamark\download-*"
  RMDir "$LOCALAPPDATA\Instamark"
!macroend
