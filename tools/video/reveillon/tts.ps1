# Gera as falas do filme com as vozes neurais do Windows (Maria e Daniel, pt-BR) via SSML.
# Uso: powershell -File reveillon/tts.ps1 -Json reveillon/narracao.json -OutDir reveillon/audio
# narracao.json: { "arquivo": { "text": "...", "voice": "Maria"|"Daniel", "rate": "-10%", "pitch": "+0%" } }
param([string]$Json, [string]$OutDir)
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$null = [Windows.Media.SpeechSynthesis.SpeechSynthesizer, Windows.Media.SpeechSynthesis, ContentType = WindowsRuntime]
$null = [Windows.Storage.Streams.DataReader, Windows.Storage.Streams, ContentType = WindowsRuntime]
$asTask = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1' })[0]
function Await($op, [Type]$t) { $task = $asTask.MakeGenericMethod($t).Invoke($null, @($op)); $task.Wait(-1) | Out-Null; $task.Result }

$lines = Get-Content -Raw -Encoding UTF8 $Json | ConvertFrom-Json
New-Item -ItemType Directory -Force $OutDir | Out-Null
$synth = New-Object Windows.Media.SpeechSynthesis.SpeechSynthesizer
$voices = [Windows.Media.SpeechSynthesis.SpeechSynthesizer]::AllVoices
foreach ($p in $lines.PSObject.Properties) {
  $v = $p.Value
  $name = if ($v.voice) { $v.voice } else { "Maria" }
  $synth.Voice = $voices | Where-Object { $_.Language -eq "pt-BR" -and $_.DisplayName -like "*$name*" } | Select-Object -First 1
  $rate = if ($v.rate) { $v.rate } else { "0%" }
  $pitch = if ($v.pitch) { $v.pitch } else { "+0%" }
  $text = [System.Security.SecurityElement]::Escape($v.text)
  $ssml = "<speak version='1.0' xmlns='http://www.w3.org/2001/10/synthesis' xml:lang='pt-BR'><voice name='$($synth.Voice.DisplayName)'><prosody rate='$rate' pitch='$pitch'>$text</prosody></voice></speak>"
  $stream = Await ($synth.SynthesizeSsmlToStreamAsync($ssml)) ([Windows.Media.SpeechSynthesis.SpeechSynthesisStream])
  $reader = New-Object Windows.Storage.Streams.DataReader($stream.GetInputStreamAt(0))
  $size = [uint32]$stream.Size
  $null = Await ($reader.LoadAsync($size)) ([uint32])
  $bytes = New-Object byte[] $size
  $reader.ReadBytes($bytes)
  [System.IO.File]::WriteAllBytes((Join-Path (Resolve-Path $OutDir) ($p.Name + ".wav")), $bytes)
  Write-Output "$($p.Name) <- $($synth.Voice.DisplayName)"
}
