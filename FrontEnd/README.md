# Barcode Scanner — New Orders Only

A responsive React + TypeScript order entry interface that only creates new orders. It captures still camera frames on demand and does not provide workflows for loading or updating existing orders.

## Features

- Rear-camera preview using `navigator.mediaDevices.getUserMedia`
- Capture-on-click barcode decoding with ZXing, so it works outside browsers that provide `BarcodeDetector`
- Camera switch and torch controls when supported
- Manual barcode fallback with duplicate and empty-value validation
- Pending item removal before submission
- UUID `clientOrderRef` for every session and UUID `Idempotency-Key` for submission
- Bearer authorization, server-generated `orderId`, and a post-creation editing lock
- Complete camera track cleanup on reset and unmount

## Requirements

- Node.js 20 or newer
- A secure context (`https://`) or `localhost` for camera access
- A modern browser with camera access support

## Setup

```powershell
npm install
Copy-Item .env.example .env
npm run dev
```

Open the Vite URL, then allow camera permission. For manual entry only, camera permission is optional.

## Configuration

Create `.env` from `.env.example`:

- `VITE_API_BASE_URL`: optional API origin. Leave empty to use the Vite `/api` proxy for `http://127.0.0.1:8000`.
- `VITE_API_TOKEN`: bearer token. The supplied local configuration uses `test-token`.

As an alternative, store a token in browser storage:

```javascript
localStorage.setItem('barcode_api_token', 'your-token')
```

The environment variable takes precedence.

## API contract

The app sends:

```http
POST /api/orders
Authorization: Bearer <token>
Idempotency-Key: <uuid>
Content-Type: application/json
```

```json
{
  "clientOrderRef": "<uuid>",
  "source": "camera_snapshot",
  "barcodes": [
    {
      "value": "string",
      "format": "EAN13",
      "entryMethod": "camera",
      "scannedAt": "2026-12-06T12:00:00.000Z"
    }
  ]
}
```

A successful response must include the generated order ID as either `orderId` or `id`:

```json
{ "orderId": "server-generated-id" }
```

Once submitted successfully, editing and resubmission are locked for the session. Use **Start New Order** to generate a fresh `clientOrderRef` and clear all collected items.

## Scripts

- `npm run dev` — start Vite
- `npm run build` — type-check and build for production
- `npm run lint` — run ESLint
- `npm run preview` — preview the production build
