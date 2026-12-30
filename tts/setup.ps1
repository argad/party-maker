# Windows, NVIDIA, PowerShell. All runtime files stay inside the project.
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath (Split-Path -Parent $PSScriptRoot)
$uv = '.\.tts\tools\bin\uv.exe'
$env:UV_PYTHON_INSTALL_DIR = "$PWD\.tts\python"
$env:UV_HTTP_TIMEOUT = '180'
if (!(Test-Path -LiteralPath $uv)) {
    python -m pip install --target .tts/tools uv==0.13.15 --disable-pip-version-check
    if ($LASTEXITCODE -ne 0) { throw 'uv installation failed' }
}
if (!(Test-Path -LiteralPath '.tts/venv/Scripts/python.exe')) {
    & $uv venv --python 3.12 .tts/venv
    if ($LASTEXITCODE -ne 0) { throw 'Python installation failed' }
}
& $uv pip install --python .tts/venv/Scripts/python.exe --torch-backend cu128 `
    'torch==2.9.1+cu128' 'torchaudio==2.9.1+cu128' 'qwen-tts==0.1.1' 'huggingface-hub<1'
if ($LASTEXITCODE -ne 0) { throw 'Qwen installation failed' }
& .\.tts\venv\Scripts\python.exe -c "import torch; print(torch.cuda.get_device_name(0))"
if ($LASTEXITCODE -ne 0) { throw 'CUDA is unavailable' }

$revision = '0c0e3051f131929182e2c023b9537f8b1c68adfe'
$repo = 'Qwen/Qwen3-TTS-12Hz-1.7B-CustomVoice'
$model = ".tts/model/$revision"
New-Item -ItemType Directory -Force "$model/speech_tokenizer" | Out-Null
$info = Invoke-RestMethod "https://huggingface.co/api/models/$repo/revision/${revision}?blobs=true"
foreach ($entry in $info.siblings) {
    $file = $entry.rfilename
    if ($file -notmatch '^(speech_tokenizer/)?[a-z_]+\.(json|txt|safetensors)$') { continue }
    $path = "$model/$file"
    if (Test-Path -LiteralPath $path) { continue }
    Write-Output "Downloading $file ($($entry.size) bytes)"
    curl.exe --fail --location --silent --show-error --retry 4 --connect-timeout 20 --output "$path.part" "https://huggingface.co/$repo/resolve/$revision/$file"
    if ($LASTEXITCODE -ne 0 -or (Get-Item -LiteralPath "$path.part").Length -ne $entry.size) { throw "Incomplete download: $file" }
    if ($entry.lfs -and (Get-FileHash -LiteralPath "$path.part" -Algorithm SHA256).Hash -ne $entry.lfs.sha256) { throw "Checksum mismatch: $file" }
    Move-Item -LiteralPath "$path.part" -Destination $path
}
Write-Output 'Ready. Run .\partymaker.exe -tts-dir .'
