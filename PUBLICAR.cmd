@echo off
setlocal
set "REPO=javibravo-vfx/PhotoLiteFast"
where gh >nul 2>&1
if errorlevel 1 (
    echo Install GitHub CLI: winget install --id GitHub.cli -e
    exit /b 1
)
gh auth status --hostname github.com >nul 2>&1
if errorlevel 1 (
    gh auth login --hostname github.com --web
    if errorlevel 1 exit /b 1
)
gh workflow run build.yml --repo "%REPO%" --ref main
if errorlevel 1 exit /b 1
echo Build and release requested. Check the result at:
echo https://github.com/%REPO%/actions
echo https://github.com/%REPO%/releases/latest
exit /b 0
