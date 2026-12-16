param(
    [switch]$ExpectBackendUnavailable
)

$ErrorActionPreference = 'Stop'

function Test-HealthyResponse([string]$uri) {
    try {
        $response = Invoke-WebRequest -Uri $uri -TimeoutSec 3 -UseBasicParsing
        if ($response.StatusCode -ne 200) {
            return $false
        }
        $body = $response.Content | ConvertFrom-Json -ErrorAction Stop
        return $body.status -eq 'ok'
    } catch {
        return $false
    }
}

function Test-MetricsResponse([string]$uri) {
    try {
        $response = Invoke-WebRequest -Uri $uri -TimeoutSec 3 -UseBasicParsing
        if ($response.StatusCode -ne 200) {
            return $false
        }
        $body = $response.Content | ConvertFrom-Json -ErrorAction Stop
        if (-not $body.timestamp) {
            return $false
        }
        $metricNames = @('cpu', 'memory', 'disk', 'network', 'system')
        $presentMetrics = @($metricNames | Where-Object { $body.PSObject.Properties.Name -contains $_ })
        return $presentMetrics.Count -gt 0
    } catch {
        return $false
    }
}

function Wait-MetricsResponse([string]$uri) {
    $deadline = (Get-Date).AddSeconds(10)
    do {
        if (Test-MetricsResponse $uri) {
            return $true
        }
        Start-Sleep -Milliseconds 250
    } while ((Get-Date) -lt $deadline)
    return $false
}

$frontend = Invoke-WebRequest -Uri 'http://127.0.0.1:5173/' -TimeoutSec 3 -UseBasicParsing
if ($frontend.StatusCode -ne 200 -or $frontend.Content -notmatch 'id="root"') {
    throw 'Frontend did not serve its application shell at http://127.0.0.1:5173/.'
}

$directHealthy = Test-HealthyResponse 'http://127.0.0.1:8080/api/v1/health'
$proxiedHealthy = Test-HealthyResponse 'http://127.0.0.1:5173/api/v1/health'

if ($ExpectBackendUnavailable) {
    $directMetrics = Test-MetricsResponse 'http://127.0.0.1:8080/api/v1/metrics'
    $proxiedMetrics = Test-MetricsResponse 'http://127.0.0.1:5173/api/v1/metrics'
    if ($directHealthy -or $proxiedHealthy -or $directMetrics -or $proxiedMetrics) {
        throw 'Expected the backend and Vite proxy health and metrics checks to be unavailable.'
    }
    Write-Output 'PASS: frontend shell stayed available while backend and Vite proxy health and metrics checks were unavailable.'
    exit 0
}

$directMetrics = Wait-MetricsResponse 'http://127.0.0.1:8080/api/v1/metrics'
$proxiedMetrics = Wait-MetricsResponse 'http://127.0.0.1:5173/api/v1/metrics'

if (-not $directHealthy) {
    throw 'Direct backend health request did not return HTTP 200 JSON status=ok.'
}
if (-not $proxiedHealthy) {
    throw 'Vite proxy health request did not return HTTP 200 JSON status=ok.'
}
if (-not $directMetrics) {
    throw 'Direct metrics endpoint did not return a current JSON snapshot.'
}
if (-not $proxiedMetrics) {
    throw 'Vite proxy metrics endpoint did not return a current JSON snapshot.'
}

Write-Output 'PASS: frontend shell returned HTTP 200.'
Write-Output 'PASS: direct backend health returned HTTP 200 JSON status=ok.'
Write-Output 'PASS: Vite proxy health returned HTTP 200 JSON status=ok.'
Write-Output 'PASS: direct and proxied metrics endpoints returned a JSON snapshot.'
