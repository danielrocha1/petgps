param([string]$Json, [string]$OutDir)
Add-Type -AssemblyName System.Speech
$lines = Get-Content -Raw -Encoding UTF8 $Json | ConvertFrom-Json
New-Item -ItemType Directory -Force $OutDir | Out-Null
$synth = New-Object System.Speech.Synthesis.SpeechSynthesizer
$synth.SelectVoice("Microsoft Maria Desktop")
$synth.Rate = 1
$fmt = New-Object System.Speech.AudioFormat.SpeechAudioFormatInfo(24000, [System.Speech.AudioFormat.AudioBitsPerSample]::Sixteen, [System.Speech.AudioFormat.AudioChannel]::Mono)
foreach ($p in $lines.PSObject.Properties) {
  $file = Join-Path $OutDir ($p.Name + ".wav")
  $synth.SetOutputToWaveFile($file, $fmt)
  $synth.Speak($p.Value)
}
$synth.SetOutputToNull()
$synth.Dispose()
Write-Output "ok"
