# Create-Only Orders API

FastAPI service with an in-memory SQLite relational database. It has no update or barcode-append endpoints.

## Run

```powershell
python -m pip install -r requirements.txt
$env:API_TOKEN = "dev-token"
python -m uvicorn app.main:app --reload
```

Swagger UI is available at `http://127.0.0.1:8000/docs`.

## Example

```powershell
Invoke-RestMethod -Method POST -Uri "http://127.0.0.1:8000/api/orders" -Headers @{ Authorization="Bearer dev-token"; "Idempotency-Key"="retry-001" } -ContentType "application/json" -Body '{"clientOrderRef":"123e4567-e89b-12d3-a456-426614174000","source":"camera_snapshot","barcodes":[{"value":"0123456789012","format":"EAN13","entryMethod":"camera","scannedAt":"2026-12-06T10:15:30Z"}]}'
```

The default API token is `dev-token`. Set `API_TOKEN` to override it.
