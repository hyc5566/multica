#!/usr/bin/env python3
"""Fetch normalized provider quota snapshots without invoking an agent CLI."""

from __future__ import annotations

import base64
import contextlib
import datetime as dt
import json
import math
import os
import pathlib
import platform
import re
import shutil
import ssl
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from typing import Any, Dict, Iterator, List, Mapping, Optional


CLAUDE_USAGE_URL = "https://api.anthropic.com/api/oauth/usage"
# agy sends every request to the daily backend, so only its summary reflects
# agy's own consumption. The service omits Gemini groups unless the caller
# identifies as the agy CLI; a generic IDE identity yields only the 3p group.
ANTIGRAVITY_USAGE_URL = (
    "https://daily-cloudcode-pa.googleapis.com/"
    "v1internal:retrieveUserQuotaSummary"
)
# Fallback identity when the installed agy version cannot be read.
ANTIGRAVITY_CLI_VERSION = "1.6.1"
ANTIGRAVITY_GROUP_MODELS_PREFIX = "Models within this group:"
# Legacy summaries publish these shared-pool buckets with an explicit window.
ANTIGRAVITY_LEGACY_BUCKETS = {"gemini-5h", "gemini-weekly", "3p-5h", "3p-weekly"}
# Newer summaries only publish per-model buckets. Google documents three quota
# pools (Gemini Pro, Gemini Flash, Claude/GPT), each with a 5-hour and a weekly
# cap, and reports for every model the cap that is closest to being reached.
ANTIGRAVITY_POOLS = (
    ("pool-gemini-pro", "Gemini Pro"),
    ("pool-gemini-flash", "Gemini Flash"),
    ("pool-3p", "Claude / GPT"),
)
ANTIGRAVITY_POOL_LABEL = "Closest limit"
# The native agy credential. agy 1.5.30 renamed the file and Keychain account
# to "-unified"; older installs keep the original names.
ANTIGRAVITY_TOKEN_PREFIX = "antigravity-oauth-token"
ANTIGRAVITY_KEYCHAIN_ACCOUNTS = ("antigravity-unified", "antigravity")
CODEX_USAGE_URL = "https://chatgpt.com/backend-api/wham/usage"

MAX_RESPONSE_BYTES = 2 * 1024 * 1024
DEFAULT_MIN_INTERVAL_SECONDS = 30
DEFAULT_MAX_REQUESTS_PER_HOUR = 60


class ProbeFailure(Exception):
    def __init__(
        self,
        status: str,
        message: str,
        retry_after_seconds: Optional[int] = None,
        *,
        credential_refresh_needed: bool = False,
    ) -> None:
        super().__init__(message)
        self.status = status
        self.message = message
        self.retry_after_seconds = retry_after_seconds
        self.credential_refresh_needed = credential_refresh_needed


def utc_now() -> dt.datetime:
    return dt.datetime.now(dt.timezone.utc)


def iso_utc(value: dt.datetime) -> str:
    return value.astimezone(dt.timezone.utc).isoformat().replace("+00:00", "Z")


def clamp_percent(value: float) -> float:
    return max(0.0, min(100.0, float(value)))


def number(value: Any) -> Optional[float]:
    if isinstance(value, bool):
        return None
    if isinstance(value, (int, float)):
        return float(value)
    return None


def parse_reset(value: Any) -> Optional[str]:
    numeric = number(value)
    if numeric is not None:
        if numeric > 10_000_000_000:
            numeric /= 1000
        try:
            return iso_utc(dt.datetime.fromtimestamp(numeric, tz=dt.timezone.utc))
        except (OverflowError, OSError, ValueError):
            return None
    if not isinstance(value, str) or not value.strip():
        return None
    raw = value.strip()
    try:
        parsed = dt.datetime.fromisoformat(raw.replace("Z", "+00:00"))
    except ValueError:
        return None
    if parsed.tzinfo is None:
        parsed = parsed.replace(tzinfo=dt.timezone.utc)
    return iso_utc(parsed)


def window(
    window_id: str,
    group: str,
    label: str,
    *,
    used_percent: Optional[float] = None,
    remaining_percent: Optional[float] = None,
    duration_minutes: Optional[int] = None,
    resets_at: Any = None,
    models: Optional[List[str]] = None,
) -> Dict[str, Any]:
    result: Dict[str, Any] = {
        "id": window_id,
        "group": group,
        "label": label,
        "unit": "percent",
    }
    if models:
        result["models"] = models
    if used_percent is not None:
        result["used_percent"] = clamp_percent(used_percent)
    if remaining_percent is not None:
        result["remaining_percent"] = clamp_percent(remaining_percent)
    if duration_minutes is not None:
        result["window_duration_mins"] = int(duration_minutes)
    reset = parse_reset(resets_at)
    if reset is not None:
        result["resets_at"] = reset
    return result


def snapshot(
    provider: str,
    windows: List[Dict[str, Any]],
    observed_at: dt.datetime,
    *,
    account_scope: str = "",
    status: str = "available",
    source: str = "official",
    message: str = "",
    retry_after_seconds: Optional[int] = None,
) -> Dict[str, Any]:
    result: Dict[str, Any] = {
        "provider": provider,
        "status": status,
        "source": source,
        "observed_at": iso_utc(observed_at),
    }
    if account_scope:
        result["account_scope"] = account_scope
    if windows:
        result["windows"] = windows
    if message:
        result["message"] = message
    if retry_after_seconds is not None:
        result["retry_after_seconds"] = max(1, int(retry_after_seconds))
    return result


def normalize_claude(payload: Mapping[str, Any], observed_at: dt.datetime) -> Dict[str, Any]:
    windows: List[Dict[str, Any]] = []
    definitions = (
        ("five_hour", "five-hour", "5 hour limit", 300),
        ("seven_day", "seven-day", "Weekly limit", 10080),
    )
    for key, window_id, label, duration in definitions:
        value = payload.get(key)
        if not isinstance(value, Mapping):
            continue
        used = number(value.get("utilization"))
        reset = value.get("resets_at")
        if used is None and reset is None:
            continue
        used = clamp_percent(used) if used is not None else None
        remaining = clamp_percent(100 - used) if used is not None else None
        windows.append(
            window(
                window_id,
                "Claude Code",
                label,
                used_percent=used,
                remaining_percent=remaining,
                duration_minutes=duration,
                resets_at=reset,
            )
        )
    status = "available" if windows else "partial"
    message = "" if windows else "Anthropic returned no subscriber quota windows."
    return snapshot("claude", windows, observed_at, status=status, message=message)


def normalize_antigravity(
    payload: Mapping[str, Any], observed_at: dt.datetime
) -> Dict[str, Any]:
    groups = payload.get("groups", [])
    buckets = payload.get("buckets", [])
    if not isinstance(groups, list) or not isinstance(buckets, list):
        raise ProbeFailure("error", "Google returned an invalid quota summary.")
    for group in groups:
        if not isinstance(group, Mapping) or not isinstance(group.get("buckets"), list):
            raise ProbeFailure("error", "Google returned an invalid quota group.")
    every_bucket = [*buckets, *(item for group in groups for item in group["buckets"])]
    # Keep the explicit-window format working if Google publishes it again.
    if any(
        isinstance(item, Mapping)
        and (item.get("bucketId") in ANTIGRAVITY_LEGACY_BUCKETS or "window" in item)
        for item in every_bucket
    ):
        return normalize_antigravity_legacy(groups, buckets, observed_at)
    return normalize_antigravity_pools(groups, buckets, observed_at)


def antigravity_remaining_percent(bucket: Mapping[str, Any]) -> Optional[float]:
    # remainingAmount is a different unit; disabled/missing/malformed values
    # must not become 0% used or a full remaining allowance.
    fraction = number(bucket.get("remainingFraction"))
    if (
        bucket.get("disabled", False) is False
        and "remainingAmount" not in bucket
        and fraction is not None and math.isfinite(fraction) and 0 <= fraction <= 1
    ):
        return fraction * 100
    return None


def antigravity_model_pool(model_id: str) -> Optional[str]:
    """Map a model or bucket ID to its documented quota pool.

    Only Gemini names that carry "flash" are Flash models; other Gemini models
    (including the Gemini 4 family) count against the Pro pool. Unknown model
    families stay independent instead of being merged into a pool.
    """
    key = model_id.strip().lower()
    if key.startswith(("claude-", "gpt-")):
        return "pool-3p"
    if key.startswith("gemini-"):
        return "pool-gemini-flash" if "flash" in key else "pool-gemini-pro"
    return None


def antigravity_infer_duration(reset: Optional[str], observed_at: dt.datetime) -> Optional[int]:
    # A per-model bucket reports whichever cap is closer to being reached. A
    # reset within five hours can only belong to the 5-hour cap or to a weekly
    # cap that is about to reset; prefer the 5-hour reading, which is the one
    # the remaining fraction refers to in the common case.
    if reset is None:
        return None
    parsed = dt.datetime.fromisoformat(reset.replace("Z", "+00:00"))
    minutes = (parsed - observed_at).total_seconds() / 60
    if minutes <= 0:
        return None
    if minutes <= 300:
        return 300
    if minutes <= 10080:
        return 10080
    return None


def normalize_antigravity_pools(
    groups: List[Any], buckets: List[Any], observed_at: dt.datetime
) -> Dict[str, Any]:
    pools: Dict[str, List[Dict[str, Any]]] = {pool_id: [] for pool_id, _ in ANTIGRAVITY_POOLS}
    independent: List[Dict[str, Any]] = []
    seen = set()
    for group in [{"buckets": buckets}, *groups]:
        group_name = group.get("displayName")
        group_name = group_name.strip() if isinstance(group_name, str) else ""
        for bucket in group["buckets"]:
            if not isinstance(bucket, Mapping):
                raise ProbeFailure("error", "Google returned an invalid quota bucket.")
            bucket_id = bucket.get("bucketId")
            if not isinstance(bucket_id, str) or not bucket_id.strip() or bucket_id in seen:
                raise ProbeFailure("error", "Google returned an ambiguous quota bucket.")
            seen.add(bucket_id)
            label = bucket.get("displayName")
            member = {
                "id": bucket_id,
                "group": group_name,
                "label": label.strip() if isinstance(label, str) and label.strip() else bucket_id,
                "remaining": antigravity_remaining_percent(bucket),
                "reset": parse_reset(bucket.get("resetTime")),
            }
            pool = antigravity_model_pool(bucket_id)
            (pools[pool] if pool else independent).append(member)
    if not seen:
        raise ProbeFailure("error", "Google returned no quota summary buckets.")
    windows: List[Dict[str, Any]] = []
    for pool_id, pool_name in ANTIGRAVITY_POOLS:
        members = pools[pool_id]
        if not members:
            continue
        known = [item for item in members if item["remaining"] is not None]
        # Each pool shows the cap closest to being reached: the lowest
        # remaining value among its models. Ties keep the earliest reset.
        closest = min(
            known,
            key=lambda item: (item["remaining"], item["reset"] or "~"),
            default=None,
        )
        remaining = closest["remaining"] if closest else None
        reset = closest["reset"] if closest else None
        windows.append(window(
            pool_id,
            pool_name,
            ANTIGRAVITY_POOL_LABEL,
            used_percent=100 - remaining if remaining is not None else None,
            remaining_percent=remaining,
            duration_minutes=antigravity_infer_duration(reset, observed_at),
            resets_at=reset,
            models=[item["label"] for item in members][:32],
        ))
    for item in independent:
        windows.append(window(
            item["id"],
            item["group"],
            item["label"],
            used_percent=100 - item["remaining"] if item["remaining"] is not None else None,
            remaining_percent=item["remaining"],
            resets_at=item["reset"],
        ))
    complete = all("used_percent" in item for item in windows) and not independent
    return snapshot("antigravity", windows, observed_at, status="available" if complete else "partial")


def normalize_antigravity_legacy(
    groups: List[Any], buckets: List[Any], observed_at: dt.datetime
) -> Dict[str, Any]:
    # Legacy summaries publish explicit windows and shared buckets.
    windows: List[Dict[str, Any]] = []
    seen = set()
    for group in [{"buckets": buckets}, *groups]:
        if not isinstance(group, Mapping) or not isinstance(group.get("buckets"), list):
            raise ProbeFailure("error", "Google returned an invalid quota group.")
        group_name = group.get("displayName")
        group_name = group_name.strip() if isinstance(group_name, str) else ""
        group_models = antigravity_group_models(group.get("description"))
        for bucket in group["buckets"]:
            if not isinstance(bucket, Mapping):
                raise ProbeFailure("error", "Google returned an invalid quota bucket.")
            bucket_id = bucket.get("bucketId")
            if not isinstance(bucket_id, str) or not bucket_id.strip() or bucket_id in seen:
                raise ProbeFailure("error", "Google returned an ambiguous quota bucket.")
            seen.add(bucket_id)
            period = bucket.get("window")
            duration = {"5h": 300, "weekly": 10080}.get(period) if isinstance(period, str) else None
            remaining = antigravity_remaining_percent(bucket)
            label = bucket.get("displayName")
            windows.append(window(
                bucket_id,
                group_name,
                label.strip() if isinstance(label, str) and label.strip() else bucket_id,
                used_percent=100 - remaining if remaining is not None else None,
                remaining_percent=remaining,
                duration_minutes=duration,
                resets_at=bucket.get("resetTime"),
                models=group_models,
            ))
    if not windows:
        raise ProbeFailure("error", "Google returned no quota summary buckets.")
    complete = ANTIGRAVITY_LEGACY_BUCKETS.issubset(seen) and all(
        "used_percent" in item and "window_duration_mins" in item for item in windows
    )
    return snapshot("antigravity", windows, observed_at, status="available" if complete else "partial")


def antigravity_group_models(description: Any) -> List[str]:
    # Only the explicit member list is a model list; other group descriptions
    # are plan notes and must not be presented as model names.
    if not isinstance(description, str):
        return []
    text = description.strip()
    if not text.startswith(ANTIGRAVITY_GROUP_MODELS_PREFIX):
        return []
    names = [name.strip() for name in text[len(ANTIGRAVITY_GROUP_MODELS_PREFIX):].split(",")]
    return [name for name in names if name][:32]


def antigravity_cli_version() -> str:
    """Return the installed agy version, or the bundled default.

    The daemon passes its registered agy executable through
    MULTICA_ANTIGRAVITY_CLI_PATH. `--version` only prints the version; it does
    not sign in, contact Google or start a model turn.
    """
    configured = os.environ.get("MULTICA_ANTIGRAVITY_CLI_PATH", "").strip()
    executable = configured or shutil.which("agy") or ""
    if not executable:
        return ANTIGRAVITY_CLI_VERSION
    try:
        result = subprocess.run(
            [executable, "--version"],
            check=False,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,
            text=True,
            timeout=5,
        )
    except (OSError, subprocess.SubprocessError, ValueError):
        return ANTIGRAVITY_CLI_VERSION
    match = re.search(r"\b(\d+\.\d+\.\d+)\b", result.stdout or "")
    if result.returncode != 0 or match is None:
        return ANTIGRAVITY_CLI_VERSION
    return match.group(1)


def antigravity_user_agent(version: Optional[str] = None) -> str:
    os_type = {"darwin": "darwin", "win32": "windows"}.get(sys.platform, "linux")
    machine = platform.machine().lower()
    arch = {"x86_64": "amd64", "aarch64": "arm64"}.get(machine, machine or "amd64")
    return (
        f"antigravity/cli/{version or antigravity_cli_version()} "
        f"(aidev_client; os_type={os_type}; arch={arch}; auth_method=consumer)"
    )


def append_codex_windows(
    target: List[Dict[str, Any]],
    rate_limit: Any,
    *,
    limit_id: str,
    group: str,
) -> None:
    if not isinstance(rate_limit, Mapping):
        return
    for suffix, label, value in (
        ("primary", "Primary limit", rate_limit.get("primary_window")),
        ("secondary", "Secondary limit", rate_limit.get("secondary_window")),
    ):
        if not isinstance(value, Mapping):
            continue
        used = number(value.get("used_percent"))
        if used is None:
            continue
        duration_seconds = number(value.get("limit_window_seconds"))
        duration_minutes = (
            round(duration_seconds / 60) if duration_seconds is not None else None
        )
        if duration_minutes == 300:
            label = "5 hour limit"
        elif duration_minutes == 10080:
            label = "Weekly limit"
        used = clamp_percent(used) if used is not None else None
        remaining = clamp_percent(100 - used) if used is not None else None
        target.append(
            window(
                f"{limit_id}-{suffix}",
                group,
                label,
                used_percent=used,
                remaining_percent=remaining,
                duration_minutes=duration_minutes,
                resets_at=value.get("reset_at"),
            )
        )


def normalize_codex(payload: Mapping[str, Any], observed_at: dt.datetime) -> Dict[str, Any]:
    windows: List[Dict[str, Any]] = []
    append_codex_windows(
        windows,
        payload.get("rate_limit"),
        limit_id="codex",
        group="Codex",
    )
    additional = payload.get("additional_rate_limits")
    if isinstance(additional, list):
        for index, value in enumerate(additional):
            if not isinstance(value, Mapping):
                continue
            name = value.get("limit_name")
            group = name.strip() if isinstance(name, str) and name.strip() else "Codex model"
            limit_id = "model-" + str(index)
            append_codex_windows(
                windows,
                value.get("rate_limit"),
                limit_id=limit_id,
                group=group,
            )
    append_codex_windows(
        windows,
        payload.get("code_review_rate_limit"),
        limit_id="code-review",
        group="Code Review",
    )
    plan = payload.get("plan_type")
    account_scope = plan.strip() if isinstance(plan, str) else ""
    if not windows:
        raise ProbeFailure("error", "OpenAI returned no usable account quota windows.")
    return snapshot(
        "codex",
        windows,
        observed_at,
        account_scope=account_scope,
    )


def positive_int_env(name: str, default: int) -> int:
    raw = os.environ.get(name, "").strip()
    if not raw:
        return default
    try:
        value = int(raw)
    except ValueError:
        return default
    return value if value > 0 else default


@contextlib.contextmanager
def locked_file(path: pathlib.Path) -> Iterator[None]:
    path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    os.chmod(path.parent, 0o700)
    handle = path.open("a+b")
    os.chmod(path, 0o600)
    try:
        if os.name == "nt":
            import msvcrt

            if path.stat().st_size == 0:
                handle.write(b"0")
                handle.flush()
            handle.seek(0)
            msvcrt.locking(handle.fileno(), msvcrt.LK_LOCK, 1)
        else:
            import fcntl

            fcntl.flock(handle.fileno(), fcntl.LOCK_EX)
        yield
    finally:
        if os.name == "nt":
            import msvcrt

            handle.seek(0)
            msvcrt.locking(handle.fileno(), msvcrt.LK_UNLCK, 1)
        else:
            import fcntl

            fcntl.flock(handle.fileno(), fcntl.LOCK_UN)
        handle.close()


class LocalRateLimiter:
    def __init__(self) -> None:
        state_root = os.environ.get("MULTICA_PROVIDER_USAGE_STATE_DIR", "").strip()
        if state_root:
            self.root = pathlib.Path(state_root).expanduser()
        else:
            self.root = pathlib.Path.home() / ".multica" / "provider-usage"
        self.state_path = self.root / "request-history.json"
        self.lock_path = self.root / "request-history.lock"
        self.min_interval = positive_int_env(
            "MULTICA_PROVIDER_USAGE_MIN_INTERVAL_SECONDS",
            DEFAULT_MIN_INTERVAL_SECONDS,
        )
        self.max_per_hour = positive_int_env(
            "MULTICA_PROVIDER_USAGE_MAX_REQUESTS_PER_HOUR",
            DEFAULT_MAX_REQUESTS_PER_HOUR,
        )

    def admit(
        self,
        provider: str,
        now: Optional[float] = None,
        request_count: int = 1,
    ) -> None:
        current = time.time() if now is None else float(now)
        request_count = max(1, int(request_count))
        with locked_file(self.lock_path):
            state: Dict[str, Any] = {"version": 1, "requests": {}}
            try:
                loaded = json.loads(self.state_path.read_text(encoding="utf-8"))
                if isinstance(loaded, dict) and isinstance(loaded.get("requests"), dict):
                    state = loaded
            except (FileNotFoundError, json.JSONDecodeError, OSError):
                pass
            requests = state.setdefault("requests", {})
            raw_history = requests.get(provider, [])
            if not isinstance(raw_history, list):
                raw_history = []
            history = [
                float(value)
                for value in raw_history
                if number(value) is not None and current - float(value) < 3600
            ]
            if history:
                retry = int(max(1, self.min_interval - (current - history[-1]) + 0.999))
                if current - history[-1] < self.min_interval:
                    raise ProbeFailure(
                        "rate_limited",
                        "The local provider usage refresh is cooling down.",
                        retry,
                    )
            if len(history) + request_count > self.max_per_hour:
                retry = (
                    int(max(1, 3600 - (current - history[0]) + 0.999))
                    if history
                    else 3600
                )
                raise ProbeFailure(
                    "rate_limited",
                    "The local hourly provider usage request limit was reached.",
                    retry,
                )
            history.extend([current] * request_count)
            requests[provider] = history
            self.root.mkdir(mode=0o700, parents=True, exist_ok=True)
            os.chmod(self.root, 0o700)
            with tempfile.NamedTemporaryFile(
                mode="w",
                encoding="utf-8",
                dir=self.root,
                prefix="request-history.",
                delete=False,
            ) as temporary:
                json.dump(state, temporary, separators=(",", ":"), sort_keys=True)
                temporary.flush()
                os.fsync(temporary.fileno())
                temporary_path = pathlib.Path(temporary.name)
            os.chmod(temporary_path, 0o600)
            os.replace(temporary_path, self.state_path)
            os.chmod(self.state_path, 0o600)


def read_json(path: pathlib.Path, missing_message: str) -> Mapping[str, Any]:
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except FileNotFoundError as exc:
        raise ProbeFailure("auth_required", missing_message) from exc
    except (json.JSONDecodeError, UnicodeError, OSError) as exc:
        raise ProbeFailure("auth_required", "The local provider credential is unreadable.") from exc
    if not isinstance(value, Mapping):
        raise ProbeFailure("auth_required", "The local provider credential is invalid.")
    return value


def http_json(
    url: str,
    *,
    method: str,
    headers: Mapping[str, str],
    body: Optional[Mapping[str, Any]] = None,
) -> Mapping[str, Any]:
    encoded = None
    if body is not None:
        encoded = json.dumps(body, separators=(",", ":")).encode("utf-8")
    request = urllib.request.Request(url, data=encoded, method=method)
    for name, value in headers.items():
        request.add_header(name, value)
    try:
        tls_context = ssl.create_default_context()
        if os.environ.get("SSL_CERT_FILE"):
            # Keep the daemon's private CA and add public roots for provider HTTPS.
            paths = ssl.get_default_verify_paths()
            cafile = paths.openssl_cafile
            capath = paths.openssl_capath
            cafile = cafile if cafile and os.path.isfile(cafile) else None
            capath = capath if capath and os.path.isdir(capath) else None
            if cafile or capath:
                tls_context.load_verify_locations(cafile=cafile, capath=capath)
        with urllib.request.urlopen(request, timeout=10, context=tls_context) as response:
            raw = response.read(MAX_RESPONSE_BYTES + 1)
    except urllib.error.HTTPError as exc:
        if exc.code in (401, 403):
            raise ProbeFailure(
                "auth_required", "The provider rejected the local OAuth credential."
            ) from exc
        if exc.code == 429:
            retry_raw = exc.headers.get("Retry-After", "")
            try:
                retry = max(1, int(retry_raw))
            except ValueError:
                retry = 60
            raise ProbeFailure(
                "rate_limited", "The provider rate-limited the usage request.", retry
            ) from exc
        raise ProbeFailure("error", "The provider usage endpoint returned an error.") from exc
    except (urllib.error.URLError, TimeoutError, OSError) as exc:
        raise ProbeFailure("error", "The provider usage endpoint is unavailable.") from exc
    if len(raw) > MAX_RESPONSE_BYTES:
        raise ProbeFailure("error", "The provider usage response was too large.")
    try:
        value = json.loads(raw)
    except json.JSONDecodeError as exc:
        raise ProbeFailure("error", "The provider usage response was invalid JSON.") from exc
    if not isinstance(value, Mapping):
        raise ProbeFailure("error", "The provider usage response had an invalid shape.")
    if isinstance(value.get("error"), Mapping):
        raise ProbeFailure("error", "The provider usage endpoint returned an error.")
    return value


CLAUDE_KEYCHAIN_SERVICE = "Claude Code-credentials"


def claude_credential_path() -> pathlib.Path:
    config_dir = os.environ.get("CLAUDE_CONFIG_DIR", "").strip()
    if config_dir:
        return pathlib.Path(config_dir).expanduser() / ".credentials.json"
    return pathlib.Path.home() / ".claude" / ".credentials.json"


def claude_access_token(credential: Mapping[str, Any], observed_at: dt.datetime) -> str:
    """Return an unexpired access token from a Claude Code credential document.

    The file and the macOS Keychain item share the same JSON shape. Expired or
    unknown expiry is reported as auth_required without contacting Anthropic.
    """
    oauth = credential.get("claudeAiOauth")
    if not isinstance(oauth, Mapping):
        raise ProbeFailure("auth_required", "Claude Code OAuth credentials are missing.")
    access_token = oauth.get("accessToken")
    expires_at = number(oauth.get("expiresAt")) or 0
    if not isinstance(access_token, str) or not access_token:
        raise ProbeFailure("auth_required", "Claude Code OAuth credentials are missing.")
    if expires_at <= observed_at.timestamp() * 1000:
        # The native CLI owns refresh-token rotation and credential persistence.
        # A quota observation must not invalidate the CLI's saved refresh token.
        raise ProbeFailure(
            "auth_required",
            "Claude Code OAuth credentials have expired. Renew the session in Claude Code.",
        )
    return access_token


def claude_keychain_credential() -> Optional[Mapping[str, Any]]:
    """Read Claude Code's macOS Keychain item, or None when it is unavailable.

    On macOS, Claude Code stores OAuth credentials in the login Keychain instead
    of ~/.claude/.credentials.json. Claude Code writes the item through
    /usr/bin/security, so reading it with the same tool does not normally show
    an access prompt. A locked Keychain or a prompt must never stall the daemon:
    the read is bounded, stderr is discarded, and any failure returns None.
    Only the default config dir is supported; CLAUDE_CONFIG_DIR uses a
    different, suffixed Keychain service name. This is read-only.
    """
    if sys.platform != "darwin" or os.environ.get("CLAUDE_CONFIG_DIR", "").strip():
        return None
    try:
        result = subprocess.run(
            ["security", "find-generic-password", "-s", CLAUDE_KEYCHAIN_SERVICE, "-w"],
            check=False,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,
            text=True,
            timeout=5,
        )
    except (OSError, subprocess.SubprocessError):
        return None
    raw = result.stdout.strip()
    if result.returncode != 0 or not raw:
        return None
    if not raw.startswith("{"):
        # `security -w` prints hex when the stored bytes are not plain text.
        try:
            raw = bytes.fromhex(raw).decode("utf-8")
        except (ValueError, UnicodeError):
            return None
    try:
        value = json.loads(raw)
    except json.JSONDecodeError:
        return None
    return value if isinstance(value, Mapping) else None


def claude_usage_token(observed_at: dt.datetime) -> str:
    """Pick the Claude Code access token without modifying any credential.

    Order:
    1. ~/.claude/.credentials.json (or CLAUDE_CONFIG_DIR) when it holds an
       unexpired token. This is the only source on Linux.
    2. On macOS, the Keychain item when the file is missing, unreadable or
       expired. A stale file left from an older login must not hide a live
       Keychain session.
    3. Otherwise report the file's failure (not signed in / expired).

    Expired credentials are never deleted or rewritten: the access token can
    expire while the refresh token is still valid, and the Claude CLI renews it
    on its next run. Deleting the file would sign the CLI out.
    """
    try:
        return claude_access_token(
            read_json(claude_credential_path(), "Claude Code is not signed in on this machine."),
            observed_at,
        )
    except ProbeFailure as file_failure:
        keychain = claude_keychain_credential()
        if keychain is None:
            raise file_failure
        return claude_access_token(keychain, observed_at)


def fetch_claude(limiter: LocalRateLimiter, observed_at: dt.datetime) -> Dict[str, Any]:
    access_token = claude_usage_token(observed_at)
    limiter.admit("claude", request_count=1)
    payload = http_json(
        CLAUDE_USAGE_URL,
        method="GET",
        headers={
            "Authorization": "Bearer " + access_token,
            "Accept": "application/json",
            "Content-Type": "application/json",
            "User-Agent": "claude-code/2.1.251",
        },
    )
    return normalize_claude(payload, observed_at)


def usable_antigravity_token(value: Mapping[str, Any]) -> str:
    nested = value.get("token")
    if isinstance(nested, Mapping):
        value = nested
    tokens = value.get("tokens")
    if isinstance(tokens, list):
        for item in tokens:
            if isinstance(item, Mapping):
                token = usable_antigravity_token(item)
                if token:
                    return token
        return ""
    token = value.get("access_token", value.get("accessToken"))
    if not isinstance(token, str) or not token:
        return ""
    expiry = value.get("expiry", value.get("expiry_date"))
    if expiry is not None:
        if isinstance(expiry, str):
            # Python 3.10 accepts only 3 or 6 fractional digits, unlike Go RFC3339Nano.
            expiry = re.sub(r"\.(\d+)", lambda m: "." + m[1][:6].ljust(6, "0"), expiry)
        parsed = parse_reset(expiry)
        if parsed is None or dt.datetime.fromisoformat(parsed.replace("Z", "+00:00")) <= utc_now():
            return ""
    return token


def token_from_antigravity_file(path: pathlib.Path) -> str:
    if not path.is_file():
        return ""
    return usable_antigravity_token(
        read_json(path, "Antigravity is not signed in on this machine.")
    )


def antigravity_refresh_available(value: Mapping[str, Any]) -> bool:
    # Only the native account credential can authorize native renewal. HUD
    # mirrors are access-token caches and must never cause an interactive login.
    value = value.get("token", value)
    if not isinstance(value, Mapping):
        return False
    refresh = value.get("refresh_token")
    if not isinstance(refresh, str) or not refresh:
        return False
    expiry = value.get("expiry", value.get("expiry_date"))
    if expiry is None:
        return False
    if isinstance(expiry, str):
        expiry = re.sub(r"\.(\d+)", lambda m: "." + m[1][:6].ljust(6, "0"), expiry)
    parsed = parse_reset(expiry)
    return parsed is not None and dt.datetime.fromisoformat(parsed.replace("Z", "+00:00")) <= utc_now()


def is_antigravity_native_credential(value: Any) -> bool:
    # Only an OAuth document with an access token counts. Neighbouring files
    # such as "antigravity-oauth-token-unified-session" are not credentials.
    if not isinstance(value, Mapping):
        return False
    nested = value.get("token")
    if isinstance(nested, Mapping):
        value = nested
    token = value.get("access_token")
    return isinstance(token, str) and bool(token)


def antigravity_native_credential_rank(name: str) -> int:
    # Prefer the agy 1.5.30+ "-unified" credential over the legacy file when
    # both exist; any other matching file comes last.
    if name == ANTIGRAVITY_TOKEN_PREFIX + "-unified":
        return 0
    if name == ANTIGRAVITY_TOKEN_PREFIX:
        return 1
    return 2


def antigravity_native_credential_file() -> Optional[Mapping[str, Any]]:
    """Return the selected native agy credential file, or None.

    Every "antigravity-oauth-token*" file is considered, but only one that
    holds an OAuth access token is selected. Token selection and the renewal
    check both read this same file.
    """
    folder = pathlib.Path.home() / ".gemini" / "antigravity-cli"
    try:
        paths = [path for path in folder.glob(ANTIGRAVITY_TOKEN_PREFIX + "*") if path.is_file()]
    except OSError:
        return None
    for path in sorted(paths, key=lambda item: (antigravity_native_credential_rank(item.name), item.name)):
        try:
            value = read_json(path, "Antigravity is not signed in on this machine.")
        except ProbeFailure:
            continue
        if is_antigravity_native_credential(value):
            return value
    return None


def antigravity_keychain_credential() -> Optional[Mapping[str, Any]]:
    """Read agy's macOS Keychain credential, newest account name first."""
    if sys.platform != "darwin":
        return None
    for account in ANTIGRAVITY_KEYCHAIN_ACCOUNTS:
        try:
            result = subprocess.run(
                ["security", "find-generic-password", "-s", "gemini", "-a", account, "-w"],
                check=False,
                stdin=subprocess.DEVNULL,
                stdout=subprocess.PIPE,
                stderr=subprocess.DEVNULL,
                text=True,
                timeout=5,
            )
            raw = (result.stdout or "").strip()
            if raw.startswith("go-keyring-base64:"):
                raw = base64.b64decode(raw.removeprefix("go-keyring-base64:")).decode("utf-8")
            value = json.loads(raw) if raw.startswith("{") else None
        except (OSError, subprocess.SubprocessError, ValueError, UnicodeError):
            continue
        if is_antigravity_native_credential(value):
            return value
    return None


def antigravity_token() -> str:
    refreshable = False
    keychain = antigravity_keychain_credential()
    if keychain is not None:
        refreshable = antigravity_refresh_available(keychain)
        token = usable_antigravity_token(keychain)
        if token:
            return token
    try:
        token = token_from_antigravity_file(
            pathlib.Path.home() / ".gemini" / "antigravity-cli" / "agy-hud-token.json"
        )
    except ProbeFailure:
        token = ""
    if token:
        return token
    native = antigravity_native_credential_file()
    if native is not None:
        token = usable_antigravity_token(native)
        if token:
            return token
        refreshable = refreshable or antigravity_refresh_available(native)
    if refreshable:
        raise ProbeFailure(
            "auth_required", "The Antigravity access token expired; native credential renewal is needed.",
            credential_refresh_needed=True,
        )
    raise ProbeFailure("auth_required", "No usable Antigravity quota credential is available on this machine.")


def fetch_antigravity(
    limiter: LocalRateLimiter, observed_at: dt.datetime
) -> Dict[str, Any]:
    token = antigravity_token()
    limiter.admit("antigravity")
    payload = http_json(
        ANTIGRAVITY_USAGE_URL,
        method="POST",
        headers={
            "Authorization": "Bearer " + token,
            "Content-Type": "application/json",
            "User-Agent": antigravity_user_agent(),
            "Client-Metadata": json.dumps(
                {
                    "ideType": "IDE_UNSPECIFIED",
                    "platform": "PLATFORM_UNSPECIFIED",
                    "pluginType": "GEMINI",
                },
                separators=(",", ":"),
            ),
        },
        body={},
    )
    return normalize_antigravity(payload, observed_at)


def codex_credential_path() -> pathlib.Path:
    codex_home = os.environ.get("CODEX_HOME", "").strip()
    if codex_home:
        return pathlib.Path(codex_home).expanduser() / "auth.json"
    return pathlib.Path.home() / ".codex" / "auth.json"


def fetch_codex(limiter: LocalRateLimiter, observed_at: dt.datetime) -> Dict[str, Any]:
    credential = read_json(
        codex_credential_path(), "Codex is not signed in on this machine."
    )
    tokens = credential.get("tokens")
    if not isinstance(tokens, Mapping):
        raise ProbeFailure("auth_required", "Codex OAuth credentials are missing.")
    access_token = tokens.get("access_token")
    account_id = tokens.get("account_id")
    if not isinstance(access_token, str) or not access_token:
        raise ProbeFailure("auth_required", "Codex OAuth credentials are missing.")
    if not isinstance(account_id, str) or not account_id:
        raise ProbeFailure("auth_required", "Codex account scope is missing.")
    limiter.admit("codex")
    payload = http_json(
        CODEX_USAGE_URL,
        method="GET",
        headers={
            "Authorization": "Bearer " + access_token,
            "ChatGPT-Account-ID": account_id,
            "Accept": "application/json",
            "User-Agent": "Codex/1.0",
        },
    )
    return normalize_codex(payload, observed_at)


def fetch_provider(provider: str) -> Dict[str, Any]:
    observed_at = utc_now()
    limiter = LocalRateLimiter()
    try:
        if provider == "claude":
            return fetch_claude(limiter, observed_at)
        if provider == "antigravity":
            return fetch_antigravity(limiter, observed_at)
        if provider == "codex":
            return fetch_codex(limiter, observed_at)
        raise ProbeFailure("unavailable", "This provider has no direct usage probe.")
    except ProbeFailure as exc:
        result = snapshot(
            provider,
            [],
            observed_at,
            status=exc.status,
            source="unavailable",
            message=exc.message,
            retry_after_seconds=exc.retry_after_seconds,
        )
        if exc.credential_refresh_needed:
            result["credential_refresh_needed"] = True
        return result
    except Exception:
        return snapshot(
            provider,
            [],
            observed_at,
            status="error",
            source="unavailable",
            message="The direct provider usage probe failed.",
        )


def normalize_stdin(provider: str) -> Dict[str, Any]:
    try:
        value = json.load(sys.stdin)
    except json.JSONDecodeError as exc:
        raise ProbeFailure("error", "Fixture input was invalid JSON.") from exc
    if not isinstance(value, Mapping):
        raise ProbeFailure("error", "Fixture input had an invalid shape.")
    observed_at = dt.datetime(2026, 1, 1, tzinfo=dt.timezone.utc)
    if provider == "claude":
        return normalize_claude(value, observed_at)
    if provider == "antigravity":
        return normalize_antigravity(value, observed_at)
    if provider == "codex":
        return normalize_codex(value, observed_at)
    raise ProbeFailure("unavailable", "This provider has no direct usage probe.")


def main(argv: List[str]) -> int:
    if len(argv) == 3 and argv[1] == "--normalize":
        result = normalize_stdin(argv[2].strip().lower())
    elif len(argv) == 2:
        provider = argv[1].strip().lower()
        if provider == "all":
            result = {
                "observed_at": iso_utc(utc_now()),
                "providers": [fetch_provider(name) for name in ("claude", "antigravity", "codex")],
            }
        else:
            result = fetch_provider(provider)
    else:
        print(
            "usage: provider_usage_probe.py [claude|antigravity|codex|all]",
            file=sys.stderr,
        )
        return 2
    json.dump(result, sys.stdout, separators=(",", ":"), sort_keys=True)
    sys.stdout.write("\n")
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main(sys.argv))
    except ProbeFailure as failure:
        json.dump(
            snapshot(
                "unknown",
                [],
                utc_now(),
                status=failure.status,
                source="unavailable",
                message=failure.message,
                retry_after_seconds=failure.retry_after_seconds,
            ),
            sys.stdout,
            separators=(",", ":"),
            sort_keys=True,
        )
        sys.stdout.write("\n")
        raise SystemExit(1)
