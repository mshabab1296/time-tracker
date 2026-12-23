param(
    [switch]$MigrateOnly
)

$ErrorActionPreference = 'Stop'
$repository = Split-Path -Parent $PSScriptRoot
$previousDatabaseURL = $env:DATABASE_URL

try {
    if (-not $env:DATABASE_URL) {
        $envFile = Join-Path $repository '.env'
        if (-not (Test-Path -LiteralPath $envFile -PathType Leaf)) {
            throw 'DATABASE_URL is not set and the repository .env file is missing.'
        }

        $databaseLine = Get-Content -LiteralPath $envFile |
            Where-Object { $_ -match '^\s*DATABASE_URL\s*=' } |
            Select-Object -First 1
        if (-not $databaseLine) {
            throw 'DATABASE_URL is missing from the repository .env file.'
        }
        $env:DATABASE_URL = ($databaseLine -split '=', 2)[1].Trim().Trim('"', "'")
    }

    $databaseUri = $null
    if (-not [Uri]::TryCreate($env:DATABASE_URL, [UriKind]::Absolute, [ref]$databaseUri) -or
        $databaseUri.Scheme -notin @('postgres', 'postgresql') -or
        $databaseUri.Host -notin @('localhost', '127.0.0.1', '::1', '[::1]')) {
        throw 'This local development launcher requires a PostgreSQL DATABASE_URL on localhost.'
    }

    Push-Location (Join-Path $repository 'apps/api')
    try {
        Write-Host 'Applying pending local migrations...'
        go run -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@v4.17.1 `
            -path ../../db/migrations -database $env:DATABASE_URL up
        if ($LASTEXITCODE -ne 0) {
            throw "Migration failed (exit $LASTEXITCODE). The API was not started."
        }

        if (-not $MigrateOnly) {
            Write-Host 'Starting the API...'
            go run ./cmd/api
            if ($LASTEXITCODE -ne 0) {
                throw "API exited with code $LASTEXITCODE."
            }
        }
    } finally {
        Pop-Location
    }
} finally {
    if (-not $previousDatabaseURL) {
        Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue
    }
}
