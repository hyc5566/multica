#!/usr/bin/env python3

import datetime as dt
import importlib.util
import json
import os
import pathlib
import ssl
import tempfile
import unittest
from typing import Any, Dict
from unittest import mock


SCRIPT_PATH = pathlib.Path(__file__).with_name("provider_usage_probe.py")
SPEC = importlib.util.spec_from_file_location("provider_usage_probe", SCRIPT_PATH)
assert SPEC is not None and SPEC.loader is not None
probe = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(probe)


OBSERVED_AT = dt.datetime(2026, 8, 31, 10, 0, tzinfo=dt.timezone.utc)


class ProviderUsageNormalizerTests(unittest.TestCase):
    def test_codex_rejects_missing_or_unusable_windows(self) -> None:
        for payload in (
            {},
            {"rate_limit": {}},
            {"rate_limit": {"primary_window": {}}},
            {"rate_limit": {"primary_window": {"used_percent": "unknown"}}},
        ):
            with self.subTest(payload=payload):
                with self.assertRaises(probe.ProbeFailure) as failure:
                    probe.normalize_codex(payload, OBSERVED_AT)
                self.assertEqual(failure.exception.status, "error")

    def test_claude_normalizes_percent_windows(self) -> None:
        result = probe.normalize_claude(
            {
                "five_hour": {
                    "utilization": 23.5,
                    "resets_at": "2026-08-31T12:00:00Z",
                },
                "seven_day": {
                    "utilization": 41.2,
                    "resets_at": "2026-09-05T00:00:00Z",
                },
            },
            OBSERVED_AT,
        )
        self.assertEqual(result["provider"], "claude")
        self.assertEqual(result["status"], "available")
        self.assertEqual(len(result["windows"]), 2)
        self.assertEqual(result["windows"][0]["used_percent"], 23.5)
        self.assertEqual(result["windows"][0]["remaining_percent"], 76.5)
        self.assertEqual(result["windows"][1]["window_duration_mins"], 10080)

    def test_codex_keeps_primary_and_model_specific_limits(self) -> None:
        result = probe.normalize_codex(
            {
                "plan_type": "pro",
                "rate_limit": {
                    "primary_window": {
                        "used_percent": 19,
                        "reset_at": 1788272549,
                        "limit_window_seconds": 604800,
                    }
                },
                "additional_rate_limits": [
                    {
                        "limit_name": "Spark",
                        "rate_limit": {
                            "primary_window": {
                                "used_percent": 25.5,
                                "reset_at": 1787859306,
                                "limit_window_seconds": 18000,
                            },
                            "secondary_window": {
                                "used_percent": 40,
                                "reset_at": 1788446106,
                                "limit_window_seconds": 604800,
                            },
                        },
                    }
                ],
            },
            OBSERVED_AT,
        )
        self.assertEqual(result["provider"], "codex")
        self.assertEqual(result["account_scope"], "pro")
        self.assertEqual(len(result["windows"]), 3)
        spark = [item for item in result["windows"] if item["group"] == "Spark"]
        self.assertEqual(len(spark), 2)
        self.assertEqual(spark[0]["remaining_percent"], 74.5)


class ProviderFetchTests(unittest.TestCase):
    def test_provider_https_adds_public_roots_to_existing_private_ca_context(self) -> None:
        for defaults_exist in (True, False):
            with self.subTest(defaults_exist=defaults_exist):
                context = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
                context.load_verify_locations = mock.Mock()
                paths = mock.Mock(
                    openssl_cafile="/test/public-ca.pem", openssl_capath="/test/certs"
                )

                def default_context():
                    # The default loader must still see the daemon's private CA.
                    self.assertEqual(os.environ["SSL_CERT_FILE"], "/test/private-ca.pem")
                    return context

                with (
                    mock.patch.dict(os.environ, {"SSL_CERT_FILE": "/test/private-ca.pem"}),
                    mock.patch.object(probe.ssl, "create_default_context", side_effect=default_context),
                    mock.patch.object(probe.ssl, "get_default_verify_paths", return_value=paths),
                    mock.patch.object(probe.os.path, "isfile", return_value=defaults_exist),
                    mock.patch.object(probe.os.path, "isdir", return_value=defaults_exist),
                    mock.patch.object(probe.urllib.request, "urlopen") as request,
                ):
                    request.return_value.__enter__.return_value.read.return_value = b'{"ok":true}'
                    self.assertEqual(probe.http_json(probe.CODEX_USAGE_URL, method="GET", headers={}), {"ok": True})

                self.assertIs(request.call_args.kwargs["context"], context)
                self.assertTrue(context.check_hostname)
                self.assertEqual(context.verify_mode, ssl.CERT_REQUIRED)
                if defaults_exist:
                    context.load_verify_locations.assert_called_once_with(
                        cafile="/test/public-ca.pem", capath="/test/certs"
                    )
                else:
                    context.load_verify_locations.assert_not_called()

    def test_claude_uses_local_oauth_token_and_direct_usage_endpoint(self) -> None:
        limiter = mock.Mock()
        with (
            mock.patch.object(
                probe,
                "read_json",
                return_value={
                    "claudeAiOauth": {
                        "accessToken": "test-access-token",
                        "refreshToken": "test-refresh-token",
                        "expiresAt": 9_999_999_999_999,
                    }
                },
            ),
            mock.patch.object(
                probe,
                "http_json",
                return_value={"five_hour": {"utilization": 12}},
            ) as request,
        ):
            result = probe.fetch_claude(limiter, OBSERVED_AT)

        limiter.admit.assert_called_once_with("claude", request_count=1)
        request.assert_called_once_with(
            probe.CLAUDE_USAGE_URL,
            method="GET",
            headers={
                "Authorization": "Bearer test-access-token",
                "Accept": "application/json",
                "Content-Type": "application/json",
                "User-Agent": "claude-code/2.1.251",
            },
        )
        self.assertEqual(result["windows"][0]["used_percent"], 12)

    def test_claude_expiry_does_not_rotate_or_modify_credentials(self) -> None:
        for expiry in (1, OBSERVED_AT.timestamp() * 1000, None):
            with self.subTest(expiry=expiry), tempfile.TemporaryDirectory() as directory:
                path = pathlib.Path(directory) / ".credentials.json"
                original = json.dumps({"claudeAiOauth": {
                    "accessToken": "expired-access-token",
                    "refreshToken": "test-refresh-token",
                    "expiresAt": expiry,
                }})
                path.write_text(original)
                limiter = mock.Mock()
                with mock.patch.object(probe, "claude_credential_path", return_value=path), mock.patch.object(
                    probe, "claude_keychain_credential", return_value=None
                ), mock.patch.object(
                    probe, "http_json"
                ) as request, self.assertRaises(probe.ProbeFailure) as raised:
                    probe.fetch_claude(limiter, OBSERVED_AT)
                self.assertEqual(raised.exception.status, "auth_required")
                request.assert_not_called()
                limiter.admit.assert_not_called()
                self.assertEqual(path.read_text(), original)

    def claude_credential(self, token: str, expires_at: Any) -> Dict[str, Any]:
        return {"claudeAiOauth": {
            "accessToken": token,
            "refreshToken": "test-refresh-token",
            "expiresAt": expires_at,
        }}

    def fetch_claude_with(self, path: pathlib.Path, keychain: Any) -> Any:
        limiter = mock.Mock()
        with (
            mock.patch.object(probe, "claude_credential_path", return_value=path),
            mock.patch.object(probe, "claude_keychain_credential", return_value=keychain) as read_keychain,
            mock.patch.object(probe, "http_json", return_value={"five_hour": {"utilization": 7}}) as request,
        ):
            try:
                result = probe.fetch_claude(limiter, OBSERVED_AT)
            except probe.ProbeFailure as failure:
                result = failure
        return result, read_keychain, request

    def test_claude_prefers_unexpired_credentials_file_over_keychain(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            path = pathlib.Path(directory) / ".credentials.json"
            path.write_text(json.dumps(self.claude_credential("file-token", 9_999_999_999_999)))
            result, read_keychain, request = self.fetch_claude_with(
                path, self.claude_credential("keychain-token", 9_999_999_999_999)
            )
        read_keychain.assert_not_called()
        self.assertEqual(request.call_args.kwargs["headers"]["Authorization"], "Bearer file-token")
        self.assertEqual(result["windows"][0]["used_percent"], 7)

    def test_claude_falls_back_to_keychain_when_file_missing_or_expired(self) -> None:
        for file_content in (None, self.claude_credential("stale-file-token", 1)):
            with self.subTest(file=file_content is not None), tempfile.TemporaryDirectory() as directory:
                path = pathlib.Path(directory) / ".credentials.json"
                if file_content is not None:
                    path.write_text(json.dumps(file_content))
                original = path.read_text() if path.exists() else None
                result, read_keychain, request = self.fetch_claude_with(
                    path, self.claude_credential("keychain-token", 9_999_999_999_999)
                )
                read_keychain.assert_called_once_with()
                self.assertEqual(
                    request.call_args.kwargs["headers"]["Authorization"], "Bearer keychain-token"
                )
                self.assertEqual(result["status"], "available")
                # The stale file is neither deleted nor rewritten.
                self.assertEqual(path.read_text() if path.exists() else None, original)

    def test_claude_reports_file_failure_when_keychain_unavailable(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            path = pathlib.Path(directory) / ".credentials.json"
            result, _, request = self.fetch_claude_with(path, None)
        self.assertIsInstance(result, probe.ProbeFailure)
        self.assertEqual(result.status, "auth_required")
        self.assertEqual(result.message, "Claude Code is not signed in on this machine.")
        request.assert_not_called()

    def test_claude_expired_keychain_is_auth_required_without_request(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            path = pathlib.Path(directory) / ".credentials.json"
            result, _, request = self.fetch_claude_with(path, self.claude_credential("keychain-token", 1))
        self.assertIsInstance(result, probe.ProbeFailure)
        self.assertEqual(result.status, "auth_required")
        self.assertIn("expired", result.message)
        request.assert_not_called()

    def test_claude_keychain_read_is_bounded_and_read_only(self) -> None:
        payload = json.dumps(self.claude_credential("keychain-token", 9_999_999_999_999))
        completed = mock.Mock(returncode=0, stdout=payload + "\n")
        with (
            mock.patch.object(probe.sys, "platform", "darwin"),
            mock.patch.dict(os.environ, {"CLAUDE_CONFIG_DIR": ""}),
            mock.patch.object(probe.subprocess, "run", return_value=completed) as run,
        ):
            self.assertEqual(probe.claude_keychain_credential(), json.loads(payload))
        args, kwargs = run.call_args
        self.assertEqual(
            args[0],
            ["security", "find-generic-password", "-s", "Claude Code-credentials", "-w"],
        )
        self.assertEqual(kwargs["timeout"], 5)
        self.assertIs(kwargs["stdin"], probe.subprocess.DEVNULL)
        self.assertIs(kwargs["stderr"], probe.subprocess.DEVNULL)

    def test_claude_keychain_decodes_hex_output(self) -> None:
        payload = json.dumps(self.claude_credential("keychain-token", 9_999_999_999_999))
        completed = mock.Mock(returncode=0, stdout=payload.encode().hex())
        with (
            mock.patch.object(probe.sys, "platform", "darwin"),
            mock.patch.dict(os.environ, {"CLAUDE_CONFIG_DIR": ""}),
            mock.patch.object(probe.subprocess, "run", return_value=completed),
        ):
            self.assertEqual(probe.claude_keychain_credential(), json.loads(payload))

    def test_claude_keychain_unavailable_cases_return_none(self) -> None:
        cases = {
            "linux": ("linux", "", None),
            "custom_config_dir": ("darwin", "/custom/claude", None),
            "timeout": ("darwin", "", probe.subprocess.TimeoutExpired("security", 5)),
            "missing_item": ("darwin", "", mock.Mock(returncode=44, stdout="")),
            "garbage": ("darwin", "", mock.Mock(returncode=0, stdout="not-json")),
        }
        for name, (platform, config_dir, outcome) in cases.items():
            with (
                self.subTest(name),
                mock.patch.object(probe.sys, "platform", platform),
                mock.patch.dict(os.environ, {"CLAUDE_CONFIG_DIR": config_dir}),
                mock.patch.object(probe.subprocess, "run") as run,
            ):
                if isinstance(outcome, BaseException):
                    run.side_effect = outcome
                else:
                    run.return_value = outcome
                self.assertIsNone(probe.claude_keychain_credential())
                if outcome is None:
                    run.assert_not_called()

    def test_codex_uses_account_scoped_direct_usage_endpoint(self) -> None:
        limiter = mock.Mock()
        with (
            mock.patch.object(
                probe,
                "read_json",
                return_value={
                    "tokens": {
                        "access_token": "test-access-token",
                        "account_id": "test-account",
                    }
                },
            ),
            mock.patch.object(
                probe,
                "http_json",
                return_value={
                    "rate_limit": {
                        "primary_window": {"used_percent": 18},
                    }
                },
            ) as request,
        ):
            result = probe.fetch_codex(limiter, OBSERVED_AT)

        limiter.admit.assert_called_once_with("codex")
        request.assert_called_once_with(
            probe.CODEX_USAGE_URL,
            method="GET",
            headers={
                "Authorization": "Bearer test-access-token",
                "ChatGPT-Account-ID": "test-account",
                "Accept": "application/json",
                "User-Agent": "Codex/1.0",
            },
        )
        self.assertEqual(result["windows"][0]["used_percent"], 18)


class LocalRateLimiterTests(unittest.TestCase):
    def test_minimum_interval_and_hourly_limit_are_persisted(self) -> None:
        with tempfile.TemporaryDirectory() as state_dir:
            env = {
                "MULTICA_PROVIDER_USAGE_STATE_DIR": state_dir,
                "MULTICA_PROVIDER_USAGE_MIN_INTERVAL_SECONDS": "30",
                "MULTICA_PROVIDER_USAGE_MAX_REQUESTS_PER_HOUR": "2",
            }
            with mock.patch.dict(os.environ, env, clear=False):
                limiter = probe.LocalRateLimiter()
                limiter.admit("codex", now=100)
                with self.assertRaises(probe.ProbeFailure) as cooling_down:
                    limiter.admit("codex", now=105)
                self.assertEqual(cooling_down.exception.status, "rate_limited")
                self.assertEqual(cooling_down.exception.retry_after_seconds, 25)

                limiter.admit("codex", now=131)
                with self.assertRaises(probe.ProbeFailure) as hourly:
                    limiter.admit("codex", now=162)
                self.assertEqual(hourly.exception.status, "rate_limited")
                self.assertGreater(hourly.exception.retry_after_seconds, 3500)

                state_path = pathlib.Path(state_dir) / "request-history.json"
                state = json.loads(state_path.read_text(encoding="utf-8"))
                self.assertEqual(state["requests"]["codex"], [100.0, 131.0])
                if os.name != "nt":
                    self.assertEqual(state_path.stat().st_mode & 0o777, 0o600)

    def test_multiple_external_requests_reserve_multiple_hourly_slots(self) -> None:
        with tempfile.TemporaryDirectory() as state_dir:
            env = {
                "MULTICA_PROVIDER_USAGE_STATE_DIR": state_dir,
                "MULTICA_PROVIDER_USAGE_MIN_INTERVAL_SECONDS": "1",
                "MULTICA_PROVIDER_USAGE_MAX_REQUESTS_PER_HOUR": "2",
            }
            with mock.patch.dict(os.environ, env, clear=False):
                limiter = probe.LocalRateLimiter()
                limiter.admit("claude", now=100, request_count=2)
                with self.assertRaises(probe.ProbeFailure) as hourly:
                    limiter.admit("claude", now=102)
                self.assertEqual(hourly.exception.status, "rate_limited")

                state_path = pathlib.Path(state_dir) / "request-history.json"
                state = json.loads(state_path.read_text(encoding="utf-8"))
                self.assertEqual(state["requests"]["claude"], [100.0, 100.0])


if __name__ == "__main__":
    unittest.main()
