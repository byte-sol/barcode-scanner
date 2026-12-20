from fastapi.testclient import TestClient

from app.main import app

client = TestClient(app)
HEADERS = {"Authorization": "Bearer test-token", "Idempotency-Key": "test-key-1"}
PAYLOAD = {
    "clientOrderRef": "123e4567-e89b-12d3-a456-426614174000",
    "source": "camera_snapshot",
    "barcodes": [
        {
            "value": "0123456789012",
            "format": "EAN13",
            "entryMethod": "camera",
            "scannedAt": "2026-12-06T10:15:30Z",
        }
    ],
}


def test_create_order_and_retry():
    first = client.post("/api/orders", headers=HEADERS, json=PAYLOAD)
    assert first.status_code == 201
    body = first.json()
    assert body["orderId"].startswith("ORD-")
    assert body["acceptedCount"] == 1

    retry = client.post("/api/orders", headers=HEADERS, json=PAYLOAD)
    assert retry.status_code == 201
    assert retry.json() == body


def test_validation_and_update_conflict():
    missing = client.post("/api/orders", headers=HEADERS, json={"source": "camera_snapshot", "barcodes": []})
    assert missing.status_code == 400

    update = client.post("/api/orders/ORD-TEST", headers=HEADERS, json=PAYLOAD)
    assert update.status_code == 409
    assert update.json()["detail"]["code"] == "EXISTING_ORDER_UPDATES_NOT_SUPPORTED"


def test_duplicate_barcodes_in_batch():
    payload = dict(PAYLOAD)
    payload["clientOrderRef"] = "123e4567-e89b-12d3-a456-426614174001"
    payload["barcodes"] = [PAYLOAD["barcodes"][0], PAYLOAD["barcodes"][0]]
    result = client.post("/api/orders", headers={**HEADERS, "Idempotency-Key": "test-key-2"}, json=payload)
    assert result.status_code == 201
    assert result.json()["acceptedCount"] == 1
    assert result.json()["duplicateCount"] == 1


def test_admin_read_only_endpoints():
    created = client.post("/api/orders", headers={**HEADERS, "Idempotency-Key": "admin-test-key"}, json=PAYLOAD)
    assert created.status_code == 201

    order_id = created.json()["orderId"]
    listed = client.get("/admin/orders", headers={"Authorization": "Bearer test-token"})
    assert listed.status_code == 200
    assert listed.json()["count"] >= 1

    detail = client.get(f"/admin/orders/{order_id}", headers={"Authorization": "Bearer test-token"})
    assert detail.status_code == 200
    assert detail.json()["id"] == order_id
    assert len(detail.json()["barcodes"]) == 1

    missing = client.get("/admin/orders/ORD-NOT-FOUND", headers={"Authorization": "Bearer test-token"})
    assert missing.status_code == 404
