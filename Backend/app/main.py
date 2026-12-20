import json
import os
import secrets
import sqlite3
import threading
import uuid
from datetime import datetime, timezone
from typing import Any, Dict, Iterable, List

from fastapi import Body, FastAPI, Header, HTTPException, Request, status
from fastapi.responses import JSONResponse

from .database import InMemoryDatabase

app = FastAPI(title="Create-Only Order API", version="1.0.0")
db = InMemoryDatabase()
write_lock = threading.RLock()
MAX_BATCH_SIZE = int(os.getenv("MAX_ORDER_BARCODE_COUNT", "1000"))
API_TOKEN = os.getenv("API_TOKEN", "test-token")


def utc_now() -> str:
    return datetime.now(timezone.utc).isoformat()


def generate_order_id() -> str:
    day = datetime.now(timezone.utc).strftime("%Y%m%d")
    random_part = secrets.token_urlsafe(8).replace("-", "").replace("_", "")[:10].upper()
    return f"ORD-{day}-{random_part}"


def authenticate(authorization: str | None) -> None:
    if not authorization or not authorization.startswith("Bearer "):
        raise HTTPException(status_code=401, detail="Missing or invalid bearer token")
    token = authorization[7:].strip()
    if not token or token != API_TOKEN:
        raise HTTPException(status_code=401, detail="Missing or invalid bearer token")


def bad_request(message: str) -> HTTPException:
    return HTTPException(status_code=400, detail={"code": "INVALID_REQUEST", "message": message})


def validate_timestamp(value: Any) -> bool:
    if not isinstance(value, str):
        return False
    try:
        datetime.fromisoformat(value.replace("Z", "+00:00"))
        return True
    except (TypeError, ValueError):
        return False


def validate_payload(payload: Any) -> tuple[str, str, List[Dict[str, Any]], List[Any]]:
    if not isinstance(payload, dict):
        raise bad_request("Request body must be a JSON object")

    if "orderId" in payload:
        raise HTTPException(status_code=409, detail={
            "code": "EXISTING_ORDER_UPDATES_NOT_SUPPORTED",
            "message": "Orders cannot be updated or have barcodes appended or overwritten",
        })

    client_ref = payload.get("clientOrderRef")
    if client_ref is None or not isinstance(client_ref, str) or not client_ref.strip():
        raise bad_request("clientOrderRef is required")
    try:
        uuid.UUID(client_ref)
    except (ValueError, AttributeError, TypeError):
        raise bad_request("clientOrderRef must be a UUID")

    source = payload.get("source")
    if source != "camera_snapshot":
        raise bad_request("source must be camera_snapshot")

    barcodes = payload.get("barcodes")
    if barcodes is None:
        raise bad_request("barcodes is required")
    if not isinstance(barcodes, list):
        raise bad_request("barcodes must be an array")
    if not barcodes:
        raise bad_request("barcodes must not be empty")
    if len(barcodes) > MAX_BATCH_SIZE:
        raise bad_request(f"barcodes exceeds maximum batch size of {MAX_BATCH_SIZE}")

    valid: List[Dict[str, Any]] = []
    invalid: List[Any] = []
    seen_in_request: set[str] = set()

    for item in barcodes:
        malformed_value: Any = ""
        if isinstance(item, dict):
            malformed_value = item.get("value", "")

        if not isinstance(item, dict):
            invalid.append(malformed_value)
            continue

        value = item.get("value")
        barcode_format = item.get("format")
        entry_method = item.get("entryMethod")
        scanned_at = item.get("scannedAt")

        if not isinstance(value, str) or not value.strip():
            invalid.append(value if value is not None else malformed_value)
            continue
        value = value.strip()
        if len(value) > 4096:
            invalid.append(value)
            continue
        if barcode_format is not None and not isinstance(barcode_format, str):
            invalid.append(value)
            continue
        if barcode_format is not None:
            barcode_format = barcode_format.strip() or None
        if entry_method not in ("camera", "manual"):
            invalid.append(value)
            continue
        if not validate_timestamp(scanned_at):
            invalid.append(value)
            continue

        valid.append({
            "value": value,
            "format": barcode_format,
            "entryMethod": entry_method,
            "scannedAt": scanned_at,
        })

    return client_ref.strip(), source, valid, invalid


@app.exception_handler(sqlite3.Error)
async def sqlite_error_handler(request: Request, exc: sqlite3.Error):
    return JSONResponse(status_code=500, content={"code": "DATABASE_ERROR", "message": "Database operation failed"})


@app.post("/api/orders", status_code=status.HTTP_201_CREATED)
def create_order(
    payload: Any = Body(...),
    authorization: str | None = Header(default=None, alias="Authorization"),
    idempotency_key: str | None = Header(default=None, alias="Idempotency-Key"),
):
    authenticate(authorization)
    if not idempotency_key or not idempotency_key.strip():
        raise HTTPException(status_code=400, detail={"code": "INVALID_REQUEST", "message": "Idempotency-Key header is required"})
    idempotency_key = idempotency_key.strip()

    client_ref, _source, valid_barcodes, invalid_codes = validate_payload(payload)

    with write_lock:
        with db.transaction():
            existing_key = db.connection.execute(
                "SELECT order_id, client_order_ref, response_json FROM idempotency_keys WHERE idempotency_key = ?",
                (idempotency_key,),
            ).fetchone()
            if existing_key:
                if existing_key["client_order_ref"] != client_ref:
                    raise HTTPException(status_code=409, detail={
                        "code": "IDEMPOTENCY_KEY_CONFLICT",
                        "message": "Idempotency-Key was already used with a different clientOrderRef",
                    })
                return JSONResponse(status_code=201, content=json.loads(existing_key["response_json"]))

            existing_order = db.connection.execute(
                "SELECT id FROM orders WHERE client_order_ref = ?", (client_ref,)
            ).fetchone()
            if existing_order:
                order_id = existing_order["id"]
                accepted_count = 0
                duplicate_count = 0
                seen: set[str] = set()
                now = utc_now()
                for barcode in valid_barcodes:
                    value = barcode["value"]
                    if value in seen:
                        duplicate_count += 1
                        continue
                    seen.add(value)
                    already_exists = db.connection.execute(
                        "SELECT 1 FROM order_barcodes WHERE order_id = ? AND barcode_value = ?",
                        (order_id, value),
                    ).fetchone()
                    if already_exists:
                        duplicate_count += 1

                response = {
                    "orderId": order_id,
                    "status": "CREATED",
                    "acceptedCount": accepted_count,
                    "duplicateCount": duplicate_count,
                    "invalidCodes": invalid_codes,
                }
                db.connection.execute(
                    "INSERT INTO idempotency_keys (idempotency_key, client_order_ref, order_id, response_json, created_at) VALUES (?, ?, ?, ?, ?)",
                    (idempotency_key, client_ref, order_id, json.dumps(response), now),
                )
                return JSONResponse(status_code=201, content=response)

            order_id = generate_order_id()
            while db.connection.execute("SELECT 1 FROM orders WHERE id = ?", (order_id,)).fetchone():
                order_id = generate_order_id()

            now = utc_now()
            db.connection.execute(
                "INSERT INTO orders (id, client_order_ref, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
                (order_id, client_ref, "CREATED", now, now),
            )

            accepted_count = 0
            duplicate_count = 0
            seen: set[str] = set()
            for barcode in valid_barcodes:
                if barcode["value"] in seen:
                    duplicate_count += 1
                    continue
                seen.add(barcode["value"])
                cursor = db.connection.execute(
                    """
                    INSERT INTO order_barcodes
                        (order_id, barcode_value, barcode_format, entry_method, scanned_at, created_at)
                    VALUES (?, ?, ?, ?, ?, ?)
                    ON CONFLICT(order_id, barcode_value) DO NOTHING
                    """,
                    (order_id, barcode["value"], barcode["format"], barcode["entryMethod"], barcode["scannedAt"], now),
                )
                if cursor.rowcount == 1:
                    accepted_count += 1
                else:
                    duplicate_count += 1

            response = {
                "orderId": order_id,
                "status": "CREATED",
                "acceptedCount": accepted_count,
                "duplicateCount": duplicate_count,
                "invalidCodes": invalid_codes,
            }
            db.connection.execute(
                "INSERT INTO idempotency_keys (idempotency_key, client_order_ref, order_id, response_json, created_at) VALUES (?, ?, ?, ?, ?)",
                (idempotency_key, client_ref, order_id, json.dumps(response), now),
            )

            return JSONResponse(status_code=201, content=response)


@app.api_route("/api/orders/{order_id}", methods=["POST", "PUT", "PATCH", "DELETE"])
def reject_order_updates(order_id: str):
    raise HTTPException(status_code=409, detail={
        "code": "EXISTING_ORDER_UPDATES_NOT_SUPPORTED",
        "message": "Orders cannot be updated or have barcodes appended or overwritten",
    })


@app.get("/health")
def health():
    return {"status": "ok"}


@app.get("/admin/orders")
def list_orders(authorization: str | None = Header(default=None, alias="Authorization")):
    authenticate(authorization)

    rows = db.connection.execute(
        """
        SELECT id, client_order_ref, status, created_at, updated_at
        FROM orders
        ORDER BY created_at DESC
        """
    ).fetchall()

    return {
        "count": len(rows),
        "orders": [dict(row) for row in rows],
    }


@app.get("/admin/orders/{order_id}")
def get_order(order_id: str, authorization: str | None = Header(default=None, alias="Authorization")):
    authenticate(authorization)

    order = db.connection.execute(
        """
        SELECT id, client_order_ref, status, created_at, updated_at
        FROM orders
        WHERE id = ?
        """,
        (order_id,),
    ).fetchone()
    if not order:
        raise HTTPException(status_code=404, detail={"code": "ORDER_NOT_FOUND", "message": "Order not found"})

    barcodes = db.connection.execute(
        """
        SELECT id, barcode_value, barcode_format, entry_method, scanned_at, created_at
        FROM order_barcodes
        WHERE order_id = ?
        ORDER BY id
        """,
        (order_id,),
    ).fetchall()

    return {
        **dict(order),
        "barcodes": [dict(row) for row in barcodes],
    }
