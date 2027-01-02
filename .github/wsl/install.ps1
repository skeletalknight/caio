# Installs the distribution without the questions of its first start.
wsl --version
wsl --install -d $env:DISTRO --no-launch
for ($i = 0; $i -lt 12; $i++) {
    wsl -d $env:DISTRO -u root --exec true
    if ($LASTEXITCODE -eq 0) { break }
    Start-Sleep 5
}
wsl --list --verbose
wsl -d $env:DISTRO -u root --exec uname -a
exit $LASTEXITCODE
