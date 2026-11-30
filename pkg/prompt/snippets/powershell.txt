# Add to your PowerShell profile ($PROFILE)
# Prefixes the prompt with the current unifi-cli context.

$unifiOriginalPrompt = $function:prompt

function prompt {
    $segment = (unifi prompt 2>$null)
    if ($segment) {
        Write-Host "(unifi:$segment) " -NoNewline -ForegroundColor Blue
    }
    & $unifiOriginalPrompt
}
