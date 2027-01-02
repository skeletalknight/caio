# Without a window and without anything in the background WSL stops after a few seconds. A session of tmux that was started in a
# window has to keep it running: starts one, closes everything that Windows has open in WSL, and looks for it again.
wsl --shutdown
Start-Sleep 3
wsl -d $env:DISTRO -u tester --exec tmux -L kept new-session -d sleep 3600
Start-Sleep 90
wsl --list --running
wsl -d $env:DISTRO -u tester --exec tmux -L kept list-sessions
exit $LASTEXITCODE
