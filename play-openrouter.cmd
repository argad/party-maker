@echo off
setlocal DisableDelayedExpansion
cd /d "%~dp0"
if not exist partymaker.exe (
    echo Missing partymaker.exe. Build the game first ^(see README.md^).
    pause
    exit /b 1
)

rem Avoid loading PowerShell 7 modules in Windows PowerShell.
set "PSModulePath="
rem Windows PowerShell encrypts SecureString with the current user's DPAPI key.
powershell.exe -NoProfile -Command ^
    "$ErrorActionPreference = 'Stop';" ^
    "$file = Join-Path $env:LOCALAPPDATA 'PartyMaker\openrouter.key';" ^
    "if ([string]::IsNullOrWhiteSpace($env:OPENROUTER_API_KEY)) {" ^
    "    if (Test-Path -LiteralPath $file) {" ^
    "        $key = ConvertTo-SecureString (Get-Content -Raw -LiteralPath $file).Trim();" ^
    "    } else {" ^
    "        $key = Read-Host 'OpenRouter API key (saved for this Windows user)' -AsSecureString;" ^
    "        if ([Net.NetworkCredential]::new('', $key).Password -notmatch '^[a-zA-Z0-9._-]+$') { throw 'Paste only the OpenRouter API key' };" ^
    "        [void][IO.Directory]::CreateDirectory((Split-Path $file));" ^
    "        [IO.File]::WriteAllText($file, (ConvertFrom-SecureString $key));" ^
    "    };" ^
    "    $env:OPENROUTER_API_KEY = [Net.NetworkCredential]::new('', $key).Password;" ^
    "};" ^
    "Write-Host 'Party Maker - http://localhost:8080 - Ctrl+C to stop';" ^
    "& .\partymaker.exe -addr ':8080' -ai-provider openrouter -ai-model openai/gpt-4o-mini -tts-dir=;" ^
    "exit $LASTEXITCODE"
if errorlevel 1 (
    pause
    exit /b 1
)
