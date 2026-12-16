from __future__ import annotations

from typing import Any, Dict, List, Optional
from fastapi.testclient import TestClient

import main
from main import app

client = TestClient(app)


class FakeGarth:
    def __init__(self) -> None:
        self.dumped_to: Optional[str] = None

    def dump(self, path: str) -> None:
        self.dumped_to = path


class FakeGarminSuccess:
    def __init__(self, email: Optional[str] = None, password: Optional[str] = None, return_on_mfa: bool = False) -> None:
        self.email = email
        self.password = password
        self.return_on_mfa = return_on_mfa
        self.garth = FakeGarth()

    def login(self, tokenstore: Optional[str] = None) -> str:
        return "ok"

    def get_stats(self, day_str: str) -> Dict[str, Any]:
        return {"totalSteps": 8420, "activeKilocalories": 410, "restingHeartRate": 54}

    def get_sleep_data(self, day_str: str) -> Dict[str, Any]:
        return {"dailySleepDTO": {"sleepTimeSeconds": 27000}}

    def get_activities_by_date(self, start_date: str, end_date: str) -> List[Dict[str, Any]]:
        return [
            {
                "activityId": 987654321,
                "activityName": "Entrenament de força",
                "activityType": {"typeKey": "strength_training"},
                "startTimeGMT": "2026-12-16 11:30:00",
                "duration": 2700.0,
                "averageHR": 124.0,
                "calories": 320.0,
            }
        ]


class FakeGarminMFA(FakeGarminSuccess):
    def login(self, tokenstore: Optional[str] = None) -> Any:
        return ("needs_mfa", {"ticket": "abc"})

    def resume_login(self, client_state: Any, mfa_code: str) -> None:
        assert client_state == {"ticket": "abc"}
        assert mfa_code == "123456"


def test_health() -> None:
    resp = client.get("/health")
    assert resp.status_code == 200
    body = resp.json()
    assert body["status"] == "ok"
    assert body["service"] == "recomp-garmin-worker"


def test_sync_requires_worker_secret(monkeypatch, tmp_path) -> None:
    monkeypatch.setenv("GARMIN_WORKER_SECRET", "super-secret")
    monkeypatch.setenv("GARMIN_TOKENS_DIR", str(tmp_path))
    monkeypatch.setattr(main, "Garmin", FakeGarminSuccess)

    payload = {
        "user_id": "00000000-0000-0000-0000-000000000001",
        "email": "user@example.com",
        "password": "secret-password",
        "days": 2,
    }

    resp_missing = client.post("/sync", json=payload)
    assert resp_missing.status_code == 401

    resp_wrong = client.post("/sync", json=payload, headers={"X-Worker-Secret": "wrong"})
    assert resp_wrong.status_code == 401

    resp_ok = client.post("/sync", json=payload, headers={"X-Worker-Secret": "super-secret"})
    assert resp_ok.status_code == 200
    body = resp_ok.json()
    assert body["status"] == "ok"
    assert len(body["daily_activity"]) == 2
    assert body["daily_activity"][0]["steps"] == 8420
    assert body["daily_activity"][0]["sleep_minutes"] == 450
    assert len(body["activities"]) == 1
    assert body["activities"][0]["external_id"] == "987654321"
    assert body["activities"][0]["duration_minutes"] == 45


def test_mfa_flow(monkeypatch, tmp_path) -> None:
    monkeypatch.setenv("GARMIN_WORKER_SECRET", "super-secret")
    monkeypatch.setenv("GARMIN_TOKENS_DIR", str(tmp_path))
    monkeypatch.setattr(main, "Garmin", FakeGarminMFA)

    headers = {"X-Worker-Secret": "super-secret"}
    uid = "00000000-0000-0000-0000-000000000002"
    sync_resp = client.post(
        "/sync",
        json={"user_id": uid, "email": "mfa@example.com", "password": "pw", "days": 1},
        headers=headers,
    )
    assert sync_resp.status_code == 200
    assert sync_resp.json()["status"] == "mfa_required"

    mfa_resp = client.post(
        "/mfa/submit",
        json={"user_id": uid, "mfa_code": "123456"},
        headers=headers,
    )
    assert mfa_resp.status_code == 200
    mfa_body = mfa_resp.json()
    assert mfa_body["status"] == "ok"
    assert len(mfa_body["daily_activity"]) == 1
    assert len(mfa_body["activities"]) == 1
