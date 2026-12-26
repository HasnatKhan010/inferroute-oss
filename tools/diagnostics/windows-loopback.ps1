param(
    [string]$Gateway = (Join-Path (Split-Path (Split-Path $PSScriptRoot -Parent) -Parent) 'bin\gateway.exe'),
    [int]$Requests = 100,
    [int]$PublicPort = 18080,
    [int]$InternalPort = 19464
)

$ErrorActionPreference = 'Stop'
if (-not (Test-Path -LiteralPath $Gateway -PathType Leaf)) {
    throw "gateway binary not found: $Gateway"
}
if ($Requests -lt 1) {
    throw 'Requests must be positive'
}

$logRoot = if ($env:RUNNER_TEMP) { $env:RUNNER_TEMP } else { [IO.Path]::GetTempPath() }
$logID = "inferroute-loopback-$PID"
$stdout = Join-Path $logRoot "$logID.out"
$stderr = Join-Path $logRoot "$logID.err"
$publicURL = "http://127.0.0.1:$PublicPort/health"
$curl = Join-Path $env:SystemRoot 'System32\curl.exe'
if (-not (Test-Path -LiteralPath $curl -PathType Leaf)) {
    throw "Windows curl not found: $curl"
}
$process = Start-Process -FilePath $Gateway -ArgumentList @(
    '-http-addr', "127.0.0.1:$PublicPort",
    '-metrics-addr', "127.0.0.1:$InternalPort"
) -RedirectStandardOutput $stdout -RedirectStandardError $stderr -WindowStyle Hidden -PassThru

try {
    $ready = $false
    for ($attempt = 0; $attempt -lt 40; $attempt++) {
        try {
            $null = Invoke-WebRequest -UseBasicParsing -Uri $publicURL -TimeoutSec 1
            $ready = $true
            break
        } catch {
            if ($process.HasExited) {
                throw "gateway exited before readiness with code $($process.ExitCode)"
            }
            Start-Sleep -Milliseconds 100
        }
    }
    if (-not $ready) {
        throw 'gateway did not become ready within four seconds'
    }

    $rawOK = 0
    foreach ($iteration in 1..$Requests) {
        $client = [Net.Sockets.TcpClient]::new()
        try {
            $client.ReceiveTimeout = 2000
            $client.SendTimeout = 2000
            $client.Connect('127.0.0.1', $PublicPort)
            $stream = $client.GetStream()
            $request = [Text.Encoding]::ASCII.GetBytes(
                "GET /health HTTP/1.1`r`nHost: localhost`r`nConnection: close`r`n`r`n"
            )
            $stream.Write($request, 0, $request.Length)
            $reader = [IO.StreamReader]::new($stream)
            try {
                if ($reader.ReadLine() -ne 'HTTP/1.1 200 OK') {
                    throw "raw TCP request $iteration returned an unexpected status line"
                }
                $rawOK++
            } finally {
                $reader.Dispose()
            }
        } finally {
            $client.Dispose()
        }
    }

    $curlOK = 0
    foreach ($iteration in 1..$Requests) {
        $status = & $curl --silent --show-error --max-time 2 --output NUL --write-out '%{http_code}' $publicURL
        if ($LASTEXITCODE -ne 0 -or $status -ne '200') {
            throw "curl request $iteration failed with exit $LASTEXITCODE and status $status"
        }
        $curlOK++
    }
    Write-Output "raw_tcp_ok=$rawOK curl_http_ok=$curlOK"
} catch {
    if (Test-Path -LiteralPath $stderr -PathType Leaf) {
        Get-Content -LiteralPath $stderr | ForEach-Object { Write-Host $_ }
    }
    throw
} finally {
    Stop-Process -Id $process.Id -ErrorAction SilentlyContinue
    Wait-Process -Id $process.Id -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $stdout, $stderr -ErrorAction SilentlyContinue
}
