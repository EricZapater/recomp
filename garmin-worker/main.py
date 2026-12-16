from __future__ import annotations

import hmac
import logging
import os
import re
import threading
import time
from datetime import datetime, timedelta, timezone
from typing import Any, Dict, List, Optional, Tuple

from fastapi import Depends, FastAPI, Header, HTTPException, status
from garminconnect import Garmin
from pydantic import BaseModel, Field

logging.basicConfig(level=logging.INFO)
logger = logging.getLogger("recomp-garmin-worker")

app = FastAPI(title="recomp-garmin-worker", version="0.2.0")

MFA_TTL_SECONDS = 600
_mfa_lock = threading.Lock()
_pending_mfa: Dict[str, Dict[str, Any]] = {}


def get_tokens_dir() -> str:
    return os.getenv("GARMIN_TOKENS_DIR", "/data/garmin_tokens")


def sanitize_user_id(user_id: str) -> str:
    safe = re.sub(r"[^a-zA-Z0-9_-]", "", user_id.strip())
    if not safe:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Identificador d'usuari no vàlid",
        )
    return safe


def user_token_dir(user_id: str) -> str:
    return os.path.join(get_tokens_dir(), sanitize_user_id(user_id))


def verify_secret(x_worker_secret: Optional[str] = Header(default=None)) -> None:
    expected = os.getenv("GARMIN_WORKER_SECRET", "").strip()
    if not expected:
        return
    if not x_worker_secret or not hmac.compare_digest(x_worker_secret, expected):
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Invalid worker secret",
        )


class SyncRequest(BaseModel):
    user_id: str = Field(..., min_length=1)
    email: str = Field(..., min_length=1)
    password: str = Field(..., min_length=1)
    days: int = Field(default=3, ge=1, le=30)


class MFASubmitRequest(BaseModel):
    user_id: str = Field(..., min_length=1)
    mfa_code: str = Field(..., min_length=4, max_length=16)


def _prune_expired_mfa() -> None:
    now = time.time()
    expired = [k for k, v in _pending_mfa.items() if now - v.get("created_at", 0) > MFA_TTL_SECONDS]
    for k in expired:
        _pending_mfa.pop(k, None)


def _connect_or_mfa(user_id: str, email: str, password: str, days: int) -> Optional[Garmin]:
    safe_id = sanitize_user_id(user_id)
    token_dir = user_token_dir(safe_id)
    oauth1_path = os.path.join(token_dir, "oauth1_token.json")

    if os.path.exists(oauth1_path):
        try:
            api = Garmin()
            api.login(tokenstore=token_dir)
            return api
        except Exception as exc:
            logger.info("Token existent invàlid o caducat per usuari %s (%s); reautenticant...", safe_id, exc)

    try:
        api = Garmin(email=email, password=password, return_on_mfa=True)
        res = api.login()
    except Exception as exc:
        raise HTTPException(
            status_code=status.HTTP_502_BAD_GATEWAY,
            detail=f"Error d'autenticació a Garmin Connect: {exc}",
        ) from exc

    if isinstance(res, tuple) and len(res) == 2 and res[0] == "needs_mfa":
        with _mfa_lock:
            _prune_expired_mfa()
            _pending_mfa[safe_id] = {
                "api": api,
                "client_state": res[1],
                "days": days,
                "created_at": time.time(),
            }
        return None

    os.makedirs(token_dir, exist_ok=True)
    if hasattr(api, "garth") and api.garth is not None:
        api.garth.dump(token_dir)
    return api


def _parse_started_at(act: Dict[str, Any]) -> str:
    gmt = act.get("startTimeGMT")
    if isinstance(gmt, str) and gmt.strip():
        clean = gmt.strip().replace(" ", "T")
        if not clean.endswith("Z") and "+" not in clean:
            clean += "Z"
        return clean

    local = act.get("startTimeLocal")
    if isinstance(local, str) and local.strip():
        clean = local.strip().replace(" ", "T")
        if not clean.endswith("Z") and "+" not in clean:
            clean += "Z"
        return clean

    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def _safe_int(val: Any) -> Optional[int]:
    if val is None:
        return None
    try:
        return int(round(float(val)))
    except (TypeError, ValueError):
        return None


def _normalize_activity(act: Dict[str, Any]) -> Dict[str, Any]:
    activity_type_obj = act.get("activityType")
    activity_type = "other"
    if isinstance(activity_type_obj, dict):
        activity_type = str(activity_type_obj.get("typeKey") or "other")
    elif isinstance(act.get("activityType"), str):
        activity_type = str(act.get("activityType"))

    duration_sec = act.get("duration") or act.get("elapsedDuration") or 0
    try:
        duration_min = max(1, int(round(float(duration_sec) / 60.0)))
    except (TypeError, ValueError):
        duration_min = 0

    return {
        "external_id": str(act.get("activityId") or ""),
        "activity_type": activity_type,
        "title": str(act.get("activityName") or activity_type),
        "started_at": _parse_started_at(act),
        "duration_minutes": duration_min,
        "avg_hr": _safe_int(act.get("averageHR")),
        "calories_burned": _safe_int(act.get("calories")),
        "raw_payload": act,
    }


def _fetch_garmin_data(api: Garmin, days: int) -> Tuple[List[Dict[str, Any]], List[Dict[str, Any]]]:
    today = datetime.now(timezone.utc).date()
    daily_list: List[Dict[str, Any]] = []

    for offset in range(days - 1, -1, -1):
        day_str = (today - timedelta(days=offset)).isoformat()
        steps = 0
        active_kcal = 0
        resting_hr: Optional[int] = None
        sleep_minutes: Optional[int] = None

        try:
            stats = api.get_stats(day_str) or {}
            steps = _safe_int(stats.get("totalSteps")) or 0
            active_kcal = _safe_int(stats.get("activeKilocalories")) or 0
            resting_hr = _safe_int(stats.get("restingHeartRate"))
        except Exception as exc:
            logger.warning("Error obtenint stats Garmin (%s): %s", day_str, exc)

        try:
            sleep = api.get_sleep_data(day_str) or {}
            dto = sleep.get("dailySleepDTO") or {}
            secs = dto.get("sleepTimeSeconds")
            if secs is not None:
                sleep_minutes = _safe_int(float(secs) / 60.0)
        except Exception as exc:
            logger.warning("Error obtenint son Garmin (%s): %s", day_str, exc)

        daily_list.append(
            {
                "activity_date": day_str,
                "steps": steps,
                "active_kcal": active_kcal,
                "sleep_minutes": sleep_minutes,
                "resting_hr": resting_hr,
            }
        )

    start_date = (today - timedelta(days=days - 1)).isoformat()
    end_date = today.isoformat()
    activities_norm: List[Dict[str, Any]] = []
    try:
        raw_activities = api.get_activities_by_date(start_date, end_date) or []
        for act in raw_activities:
            if isinstance(act, dict) and act.get("activityId"):
                activities_norm.append(_normalize_activity(act))
    except Exception as exc:
        logger.warning("Error obtenint activitats Garmin (%s..%s): %s", start_date, end_date, exc)

    return daily_list, activities_norm


@app.get("/health")
def health() -> dict[str, str]:
    return {
        "status": "ok",
        "service": "recomp-garmin-worker",
        "tokens_dir": get_tokens_dir(),
    }


@app.post("/sync", dependencies=[Depends(verify_secret)])
def sync_garmin(payload: SyncRequest) -> Dict[str, Any]:
    api = _connect_or_mfa(payload.user_id, payload.email, payload.password, payload.days)
    if api is None:
        return {
            "status": "mfa_required",
            "daily_activity": [],
            "activities": [],
        }

    daily_list, activities_norm = _fetch_garmin_data(api, payload.days)
    return {
        "status": "ok",
        "daily_activity": daily_list,
        "activities": activities_norm,
    }


@app.post("/mfa/submit", dependencies=[Depends(verify_secret)])
def submit_mfa(payload: MFASubmitRequest) -> Dict[str, Any]:
    safe_id = sanitize_user_id(payload.user_id)
    with _mfa_lock:
        _prune_expired_mfa()
        entry = _pending_mfa.pop(safe_id, None)

    if not entry:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="No hi ha cap sessió MFA pendent o ha caducat. Torna a iniciar la sincronització.",
        )

    api: Garmin = entry["api"]
    client_state = entry["client_state"]
    days = int(entry.get("days", 3))

    try:
        api.resume_login(client_state, payload.mfa_code.strip())
    except Exception as exc:
        raise HTTPException(
            status_code=status.HTTP_502_BAD_GATEWAY,
            detail=f"Codi MFA invàlid o rebutjat per Garmin: {exc}",
        ) from exc

    token_dir = user_token_dir(safe_id)
    os.makedirs(token_dir, exist_ok=True)
    if hasattr(api, "garth") and api.garth is not None:
        api.garth.dump(token_dir)

    daily_list, activities_norm = _fetch_garmin_data(api, days)
    return {
        "status": "ok",
        "daily_activity": daily_list,
        "activities": activities_norm,
    }
