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


class AntigravityCredentialTests(unittest.TestCase):
    def test_expired_file_does_not_hide_live_hud_token(self):
        with tempfile.TemporaryDirectory() as directory:
            home = pathlib.Path(directory)
            folder = home / ".gemini" / "antigravity-cli"
            folder.mkdir(parents=True)
            (folder / "antigravity-oauth-token").write_text(json.dumps({
                "token": {"access_token": "old", "expiry": "2026-08-31T09:00:00Z"}
            }))
            (folder / "agy-hud-token.json").write_text(json.dumps({"tokens": [
                {"accessToken": "expired", "expiry": "2026-08-31T09:00:00Z"},
                {"accessToken": "live", "expiry": "2026-08-31T11:00:00Z"},
            ]}))
            with mock.patch.object(probe.pathlib.Path, "home", return_value=home), mock.patch.object(
                probe.sys, "platform", "linux"
            ), mock.patch.object(probe, "utc_now", return_value=OBSERVED_AT):
                self.assertEqual(probe.antigravity_token(), "live")

    def test_expired_keychain_falls_back_to_live_agy_file(self):
        import base64
        value = {"token": {"access_token": "old", "expiry": "2026-08-31T09:00:00Z"}}
        raw = "go-keyring-base64:" + base64.b64encode(json.dumps(value).encode()).decode()
        with mock.patch.object(probe.sys, "platform", "darwin"), mock.patch.object(
            probe.subprocess, "run", return_value=mock.Mock(stdout=raw)
        ), mock.patch.object(probe, "token_from_antigravity_file", return_value="live"), mock.patch.object(
            probe, "utc_now", return_value=OBSERVED_AT
        ):
            self.assertEqual(probe.antigravity_token(), "live")

    def test_expiry_and_legacy_formats(self):
        with mock.patch.object(probe, "utc_now", return_value=OBSERVED_AT):
            for expiry in ["2026-08-31T10:00:00Z", "invalid", "2026-08-31T17:59:59+08:00"]:
                with self.subTest(expiry=expiry):
                    self.assertEqual(probe.usable_antigravity_token(
                        {"access_token": "old", "expiry": expiry}), "")
            self.assertEqual(probe.usable_antigravity_token(
                {"token": {"access_token": "live", "expiry": "2026-08-31T18:00:01+08:00"}}), "live")
            self.assertEqual(probe.usable_antigravity_token({"access_token": "legacy"}), "legacy")

    def test_go_fractional_expiry_on_python310(self):
        with mock.patch.object(probe, "utc_now", return_value=OBSERVED_AT):
            for fraction in ["1", "12345", "123456789"]:
                with self.subTest(fraction=fraction):
                    self.assertEqual(probe.usable_antigravity_token({
                        "accessToken": "live", "expiry": "2026-08-31T18:00:00." + fraction + "+08:00"
                    }), "live")

    def test_does_not_use_unrelated_gemini_login(self):
        with tempfile.TemporaryDirectory() as directory:
            home = pathlib.Path(directory)
            (home / ".gemini").mkdir()
            (home / ".gemini" / "oauth_creds.json").write_text('{"access_token":"other-account"}')
            with mock.patch.object(probe.pathlib.Path, "home", return_value=home), mock.patch.object(
                probe.sys, "platform", "linux"
            ), self.assertRaises(probe.ProbeFailure):
                probe.antigravity_token()

    def test_keychain_refresh_hint_and_live_hud_override(self):
        import base64
        value = {"token": {"access_token": "fixture", "refresh_token": "fixture-refresh",
                           "expiry": "2026-08-31T09:00:00Z"}}
        raw = "go-keyring-base64:" + base64.b64encode(json.dumps(value).encode()).decode()
        with tempfile.TemporaryDirectory() as directory, mock.patch.object(
            probe.pathlib.Path, "home", return_value=pathlib.Path(directory)
        ), mock.patch.object(probe.sys, "platform", "darwin"), mock.patch.object(
            probe.subprocess, "run", return_value=mock.Mock(stdout=raw)
        ), mock.patch.object(probe, "utc_now", return_value=OBSERVED_AT):
            result = probe.fetch_provider("antigravity")
            self.assertTrue(result["credential_refresh_needed"])
            folder = pathlib.Path(directory) / ".gemini" / "antigravity-cli"
            folder.mkdir(parents=True)
            (folder / "agy-hud-token.json").write_text(json.dumps({"tokens": [{
                "accessToken": "live-fixture", "expiry": "2026-08-31T11:00:00Z"
            }]}))
            self.assertEqual(probe.antigravity_token(), "live-fixture")

    def test_expired_native_refresh_flag_and_recovery(self):
        with tempfile.TemporaryDirectory() as directory:
            home = pathlib.Path(directory)
            folder = home / ".gemini" / "antigravity-cli"
            folder.mkdir(parents=True)
            path = folder / "antigravity-oauth-token"
            expired = {"access_token": "expired-fixture", "refresh_token": "refresh-fixture",
                       "expiry": "2026-08-31T09:00:00Z"}
            path.write_text(json.dumps(expired))
            with mock.patch.object(probe.pathlib.Path, "home", return_value=home), mock.patch.object(
                probe.sys, "platform", "linux"
            ), mock.patch.object(probe, "utc_now", return_value=OBSERVED_AT), mock.patch.object(
                probe, "http_json"
            ) as http:
                result = probe.fetch_provider("antigravity")
                self.assertTrue(result["credential_refresh_needed"])
                self.assertEqual(result["status"], "auth_required")
                self.assertNotIn("refresh-fixture", json.dumps(result))
                http.assert_not_called()
                self.assertEqual(json.loads(path.read_text()), expired)
                # Simulate the native client's update; the probe itself never writes credentials.
                expired.update(access_token="renewed-fixture", expiry="2026-08-31T11:00:00Z")
                path.write_text(json.dumps(expired))
                self.assertEqual(probe.antigravity_token(), "renewed-fixture")

    def test_hud_mirror_and_missing_refresh_never_authorize_native_login(self):
        for native in [
            {"access_token": "expired", "expiry": "2026-08-31T09:00:00Z"},
            {"access_token": "expired", "refresh_token": "fixture", "expiry": "bad-date"},
        ]:
            with self.subTest(native=native), tempfile.TemporaryDirectory() as directory:
                home = pathlib.Path(directory)
                folder = home / ".gemini" / "antigravity-cli"
                folder.mkdir(parents=True)
                (folder / "antigravity-oauth-token").write_text(json.dumps(native))
                (folder / "agy-hud-token.json").write_text(json.dumps({"tokens": [{
                    "accessToken": "expired", "expiry": "2026-08-31T09:00:00Z", "refresh_token": "fixture"
                }]}))
                with mock.patch.object(probe.pathlib.Path, "home", return_value=home), mock.patch.object(
                    probe.sys, "platform", "linux"
                ), mock.patch.object(probe, "utc_now", return_value=OBSERVED_AT):
                    result = probe.fetch_provider("antigravity")
                    self.assertEqual(result["status"], "auth_required")
                    self.assertNotIn("credential_refresh_needed", result)

    def test_unreadable_hud_does_not_hide_native_credential(self):
        with tempfile.TemporaryDirectory() as directory:
            home = pathlib.Path(directory)
            folder = home / ".gemini" / "antigravity-cli"
            folder.mkdir(parents=True)
            (folder / "agy-hud-token.json").write_bytes(bytes([255]))
            (folder / "antigravity-oauth-token").write_text(json.dumps({"access_token": "fixture"}))
            with mock.patch.object(probe.pathlib.Path, "home", return_value=home), mock.patch.object(
                probe.sys, "platform", "linux"
            ):
                self.assertEqual(probe.antigravity_token(), "fixture")


class AntigravityUnifiedCredentialTests(unittest.TestCase):
    """agy 1.5.30 renamed its credential file and Keychain account to "-unified"."""

    LIVE = "2026-08-31T11:00:00Z"
    EXPIRED = "2026-08-31T09:00:00Z"

    def run_with_files(self, files: Dict[str, Any]):
        with tempfile.TemporaryDirectory() as directory:
            home = pathlib.Path(directory)
            folder = home / ".gemini" / "antigravity-cli"
            folder.mkdir(parents=True)
            for name, value in files.items():
                (folder / name).write_text(value if isinstance(value, str) else json.dumps(value))
            with mock.patch.object(probe.pathlib.Path, "home", return_value=home), mock.patch.object(
                probe.sys, "platform", "linux"
            ), mock.patch.object(probe, "utc_now", return_value=OBSERVED_AT), mock.patch.object(
                probe, "http_json"
            ) as http:
                try:
                    return probe.antigravity_token(), None
                except probe.ProbeFailure as failure:
                    http.assert_not_called()
                    return None, failure

    def native(self, access: str, expiry: str, refresh: str = "") -> Dict[str, Any]:
        token: Dict[str, Any] = {"access_token": access, "token_type": "Bearer", "expiry": expiry}
        if refresh:
            token["refresh_token"] = refresh
        return {"token": token, "auth_method": "consumer", "unified": True}

    def test_only_legacy_file(self):
        token, failure = self.run_with_files({"antigravity-oauth-token": self.native("legacy-fixture", self.LIVE)})
        self.assertIsNone(failure)
        self.assertEqual(token, "legacy-fixture")

    def test_only_unified_file_ignores_session_file(self):
        token, failure = self.run_with_files({
            "antigravity-oauth-token-unified": self.native("unified-fixture", self.LIVE),
            "antigravity-oauth-token-unified-session": "",
        })
        self.assertIsNone(failure)
        self.assertEqual(token, "unified-fixture")

    def test_unified_file_wins_when_both_exist(self):
        token, failure = self.run_with_files({
            "antigravity-oauth-token": self.native("legacy-fixture", self.LIVE),
            "antigravity-oauth-token-unified": self.native("unified-fixture", self.LIVE),
            "antigravity-oauth-token-unified-session": "",
        })
        self.assertIsNone(failure)
        self.assertEqual(token, "unified-fixture")

    def test_renewal_check_reads_the_selected_unified_file(self):
        _, failure = self.run_with_files({
            "antigravity-oauth-token": self.native("legacy-fixture", self.EXPIRED),
            "antigravity-oauth-token-unified": self.native("unified-fixture", self.EXPIRED, "refresh-fixture"),
        })
        self.assertEqual(failure.status, "auth_required")
        self.assertTrue(failure.credential_refresh_needed)
        _, failure = self.run_with_files({
            "antigravity-oauth-token": self.native("legacy-fixture", self.EXPIRED, "refresh-fixture"),
            "antigravity-oauth-token-unified": self.native("unified-fixture", self.EXPIRED),
        })
        self.assertFalse(failure.credential_refresh_needed)

    def test_auth_required_only_without_any_credential(self):
        for files in [
            {},
            {"antigravity-oauth-token-unified-session": ""},
            {"antigravity-oauth-token-unified": "{}", "antigravity-oauth-token-backup": '{"token":{}}'},
        ]:
            with self.subTest(files=sorted(files)):
                token, failure = self.run_with_files(files)
                self.assertIsNone(token)
                self.assertEqual(failure.status, "auth_required")
                self.assertFalse(failure.credential_refresh_needed)

    def test_keychain_prefers_unified_account_then_falls_back(self):
        import base64

        def encoded(access: str) -> str:
            value = {"token": {"access_token": access, "expiry": self.LIVE}}
            return "go-keyring-base64:" + base64.b64encode(json.dumps(value).encode()).decode()

        for stored, expected in [
            ({"antigravity-unified": encoded("unified-fixture"), "antigravity": encoded("legacy-fixture")}, "unified-fixture"),
            ({"antigravity": encoded("legacy-fixture")}, "legacy-fixture"),
            ({"antigravity-unified": json.dumps({"token": {"access_token": "plain-fixture", "expiry": self.LIVE}})},
             "plain-fixture"),
        ]:
            def run(args, **_kwargs):
                account = args[args.index("-a") + 1]
                value = stored.get(account)
                return mock.Mock(returncode=0 if value else 44, stdout=value or "")

            with self.subTest(accounts=sorted(stored)), tempfile.TemporaryDirectory() as directory, mock.patch.object(
                probe.pathlib.Path, "home", return_value=pathlib.Path(directory)
            ), mock.patch.object(probe.sys, "platform", "darwin"), mock.patch.object(
                probe.subprocess, "run", side_effect=run
            ) as security, mock.patch.object(probe, "utc_now", return_value=OBSERVED_AT):
                self.assertEqual(probe.antigravity_token(), expected)
                accounts = [call.args[0][call.args[0].index("-a") + 1] for call in security.call_args_list]
                self.assertEqual(accounts[0], "antigravity-unified")


class AntigravityCliVersionTests(unittest.TestCase):
    def test_reads_installed_version_from_registered_executable(self):
        completed = mock.Mock(returncode=0, stdout="1.6.1\n")
        with mock.patch.dict(os.environ, {"MULTICA_ANTIGRAVITY_CLI_PATH": "/test/agy"}), mock.patch.object(
            probe.subprocess, "run", return_value=completed
        ) as run:
            self.assertEqual(probe.antigravity_cli_version(), "1.6.1")
        self.assertEqual(run.call_args.args[0], ["/test/agy", "--version"])
        self.assertEqual(run.call_args.kwargs["timeout"], 5)
        self.assertIn("antigravity/cli/1.6.1 ", probe.antigravity_user_agent("1.6.1"))

    def test_falls_back_to_default_version(self):
        with mock.patch.dict(os.environ, {"MULTICA_ANTIGRAVITY_CLI_PATH": ""}), mock.patch.object(
            probe.shutil, "which", return_value=None
        ), mock.patch.object(probe.subprocess, "run") as run:
            self.assertEqual(probe.antigravity_cli_version(), probe.ANTIGRAVITY_CLI_VERSION)
            run.assert_not_called()
        for outcome in [
            mock.Mock(returncode=1, stdout="1.6.1"),
            mock.Mock(returncode=0, stdout="unknown"),
            OSError("missing"),
        ]:
            with self.subTest(outcome=outcome), mock.patch.dict(
                os.environ, {"MULTICA_ANTIGRAVITY_CLI_PATH": "/test/agy"}
            ), mock.patch.object(
                probe.subprocess, "run", **({"side_effect": outcome} if isinstance(outcome, Exception) else {"return_value": outcome})
            ):
                self.assertEqual(probe.antigravity_cli_version(), probe.ANTIGRAVITY_CLI_VERSION)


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

    def test_antigravity_maps_explicit_shared_pools_and_windows(self) -> None:
        result = probe.normalize_antigravity({"groups": [
            {"displayName": "Gemini Models", "buckets": [
                {"bucketId": "gemini-5h", "window": "5h", "remainingFraction": 0.75},
                {"bucketId": "gemini-weekly", "window": "weekly", "remainingFraction": 0.4,
                 "resetTime": "2026-08-31T11:00:00Z"},
            ]},
            {"displayName": "Claude and GPT models", "buckets": [
                {"bucketId": "3p-5h", "window": "5h", "remainingFraction": 1},
                {"bucketId": "3p-weekly", "window": "weekly", "remainingFraction": 0},
            ]},
        ]}, OBSERVED_AT)
        self.assertEqual(result["status"], "available")
        rows = result["windows"]
        self.assertEqual([r["used_percent"] for r in rows], [25, 60, 0, 100])
        self.assertEqual([r["window_duration_mins"] for r in rows], [300, 10080, 300, 10080])
        self.assertEqual(rows[2]["group"], "Claude and GPT models")
        # A weekly reset one hour away is still weekly, not a five-hour guess.
        self.assertEqual(rows[1]["resets_at"], "2026-08-31T11:00:00Z")

    def test_antigravity_lists_group_models_and_keeps_weekly_only_groups(self) -> None:
        result = probe.normalize_antigravity({"groups": [
            {"displayName": "Gemini Models",
             "description": "Models within this group: Gemini 4 Neon, Gemini 3.8 Flash",
             "buckets": [
                 {"bucketId": "gemini-weekly", "window": "weekly", "remainingFraction": 0.9},
                 {"bucketId": "gemini-5h", "window": "5h", "remainingFraction": 1},
             ]},
            {"displayName": "Claude and GPT models",
             "description": "Models within this group: Claude Opus 5.5, GPT-OSS 120B",
             "buckets": [
                 {"bucketId": "3p-weekly", "window": "weekly", "remainingFraction": 1},
                 {"bucketId": "3p-5h", "window": "5h", "remainingFraction": 1},
             ]},
            {"displayName": "Gemini 4 Argon",
             "description": "For paid Pro plans, Argon quota is separate.",
             "buckets": [
                 {"bucketId": "gemini-argon-wtu-weekly", "window": "weekly", "remainingFraction": 0.5},
             ]},
        ]}, OBSERVED_AT)
        self.assertEqual(result["status"], "available")
        rows = {row["id"]: row for row in result["windows"]}
        self.assertEqual(rows["gemini-5h"]["models"], ["Gemini 4 Neon", "Gemini 3.8 Flash"])
        self.assertEqual(rows["3p-weekly"]["models"], ["Claude Opus 5.5", "GPT-OSS 120B"])
        # A plan note is not a model list.
        self.assertNotIn("models", rows["gemini-argon-wtu-weekly"])
        self.assertEqual(rows["gemini-argon-wtu-weekly"]["group"], "Gemini 4 Argon")
        self.assertEqual(rows["gemini-argon-wtu-weekly"]["window_duration_mins"], 10080)
        self.assertEqual(rows["gemini-argon-wtu-weekly"]["used_percent"], 50)

    def test_antigravity_missing_invalid_disabled_or_amount_never_becomes_percentage(self) -> None:
        invalid = [{"remainingFraction": v} for v in
                   (None, "0.5", True, -0.1, 1.1, float("nan"), float("inf"))]
        invalid += [{}, {"remainingFraction": 0.5, "disabled": True},
                    {"remainingAmount": 12}, {"remainingAmount": 12, "remainingFraction": 0.5}]
        for fields in invalid:
            with self.subTest(fields=fields):
                result = probe.normalize_antigravity({"buckets": [{
                    "bucketId": "gemini-5h", "window": "5h", **fields,
                }]}, OBSERVED_AT)
                row = result["windows"][0]
                self.assertEqual(result["status"], "partial")
                self.assertNotIn("used_percent", row)
                self.assertNotIn("remaining_percent", row)
                self.assertEqual(row["window_duration_mins"], 300)
                self.assertEqual(len(result["windows"]), 1)

    def test_antigravity_keeps_independent_and_unknown_buckets_without_inventing_windows(self) -> None:
        result = probe.normalize_antigravity({"groups": [{"displayName": "New provider", "buckets": [
            {"bucketId": "independent-a", "window": "daily", "remainingFraction": 0.8},
            {"bucketId": "independent-b", "remainingFraction": 0.8, "resetTime": "bad-date"},
        ]}]}, OBSERVED_AT)
        self.assertEqual(result["status"], "partial")
        self.assertEqual(len(result["windows"]), 2)
        for row in result["windows"]:
            self.assertNotIn("window_duration_mins", row)
            self.assertNotIn("resets_at", row)
            self.assertEqual(row["remaining_percent"], 80)

    def test_antigravity_rejects_unusable_or_ambiguous_summary(self) -> None:
        for payload in ({}, {"models": {}}, {"groups": {}}, {"groups": [None]},
                        {"buckets": [None]}, {"buckets": [{}]}, {"buckets": [
                            {"bucketId": "same"}, {"bucketId": "same"}]}):
            with self.subTest(payload=payload), self.assertRaises(probe.ProbeFailure):
                probe.normalize_antigravity(payload, OBSERVED_AT)

    def per_model_summary(self, overrides: Any = None) -> Dict[str, Any]:
        overrides = overrides or {}
        buckets = []
        for bucket_id, name in [
            ("gemini-4-neon-high", "Gemini 4 Neon (High)"),
            ("gemini-4-hydrogen-low", "Gemini 4 Hydrogen (Low)"),
            ("gemini-3.1-pro-high", "Gemini 3.1 Pro (High)"),
            ("gemini-3.8-flash-medium", "Gemini 3.8 Flash (Medium)"),
            ("gemini-3.7-flash-low", "Gemini 3.7 Flash (Low)"),
            ("claude-opus-5-5-max", "Claude Opus 5.5 (Max)"),
            ("gpt-oss-120b-medium", "GPT-OSS 120B (Medium)"),
        ]:
            bucket = {"bucketId": bucket_id, "displayName": name, "remainingFraction": 1}
            bucket.update(overrides.get(bucket_id, {}))
            buckets.append(bucket)
        return {"groups": [{
            "displayName": "All Models",
            "description": "Gemini Pro, Gemini Flash, and Claude/GPT models have separate quota pools.",
            "buckets": buckets,
        }]}

    def test_antigravity_per_model_summary_groups_three_pools(self) -> None:
        result = probe.normalize_antigravity(self.per_model_summary({
            "gemini-4-hydrogen-low": {"remainingFraction": 0.4},
            "gemini-3.1-pro-high": {"remainingFraction": 0.7},
            "gemini-3.7-flash-low": {"remainingFraction": 0.95},
            "gpt-oss-120b-medium": {"remainingFraction": 0.25},
        }), OBSERVED_AT)
        self.assertEqual(result["status"], "available")
        pools = {item["id"]: item for item in result["windows"]}
        self.assertEqual(list(pools), ["pool-gemini-pro", "pool-gemini-flash", "pool-3p"])
        self.assertEqual(pools["pool-gemini-pro"]["group"], "Gemini Pro")
        self.assertEqual(pools["pool-gemini-pro"]["remaining_percent"], 40)
        self.assertEqual(pools["pool-gemini-pro"]["used_percent"], 60)
        self.assertEqual(pools["pool-gemini-pro"]["models"], [
            "Gemini 4 Neon (High)", "Gemini 4 Hydrogen (Low)", "Gemini 3.1 Pro (High)"])
        self.assertAlmostEqual(pools["pool-gemini-flash"]["remaining_percent"], 95)
        self.assertEqual(pools["pool-3p"]["remaining_percent"], 25)
        for item in result["windows"]:
            self.assertEqual(item["label"], "Closest limit")
            self.assertNotIn("window_duration_mins", item)
            self.assertNotIn("resets_at", item)

    def test_antigravity_per_model_reset_time_infers_the_closest_cap(self) -> None:
        result = probe.normalize_antigravity(self.per_model_summary({
            "gemini-4-neon-high": {"remainingFraction": 0.3, "resetTime": "2026-08-31T12:00:00Z"},
            "gemini-3.8-flash-medium": {"remainingFraction": 0.5, "resetTime": "2026-09-03T10:00:00Z"},
            "claude-opus-5-5-max": {"remainingFraction": 0.9, "resetTime": "2026-09-30T10:00:00Z"},
        }), OBSERVED_AT)
        pools = {item["id"]: item for item in result["windows"]}
        self.assertEqual(pools["pool-gemini-pro"]["window_duration_mins"], 300)
        self.assertEqual(pools["pool-gemini-pro"]["resets_at"], "2026-08-31T12:00:00Z")
        self.assertEqual(pools["pool-gemini-flash"]["window_duration_mins"], 10080)
        # Beyond a week cannot be either cap; keep the reset but no duration.
        self.assertNotIn("window_duration_mins", pools["pool-3p"])
        self.assertEqual(pools["pool-3p"]["resets_at"], "2026-09-30T10:00:00Z")

    def test_antigravity_per_model_unknown_or_unusable_values_stay_partial(self) -> None:
        summary = self.per_model_summary({
            "gemini-3.8-flash-medium": {"remainingFraction": 1.5},
            "gemini-3.7-flash-low": {"disabled": True, "remainingFraction": 0.1},
        })
        summary["groups"][0]["buckets"].append(
            {"bucketId": "grok-5", "displayName": "Grok 5", "remainingFraction": 0.5})
        result = probe.normalize_antigravity(summary, OBSERVED_AT)
        self.assertEqual(result["status"], "partial")
        windows = {item["id"]: item for item in result["windows"]}
        self.assertNotIn("remaining_percent", windows["pool-gemini-flash"])
        self.assertEqual(windows["grok-5"]["remaining_percent"], 50)
        self.assertNotIn("models", windows["grok-5"])

    def test_antigravity_per_model_rejects_duplicate_buckets(self) -> None:
        summary = self.per_model_summary()
        summary["groups"][0]["buckets"].append(dict(summary["groups"][0]["buckets"][0]))
        with self.assertRaises(probe.ProbeFailure):
            probe.normalize_antigravity(summary, OBSERVED_AT)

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

    def test_antigravity_uses_direct_quota_summary_endpoint(self) -> None:
        # agy only talks to the daily backend; the production host never sees
        # agy's consumption.
        self.assertEqual(probe.ANTIGRAVITY_USAGE_URL,
                         "https://daily-cloudcode-pa.googleapis.com/v1internal:retrieveUserQuotaSummary")
        limiter = mock.Mock()
        with (
            mock.patch.object(probe, "antigravity_token", return_value="test-token"),
            mock.patch.object(probe, "antigravity_cli_version", return_value="1.6.1"),
            mock.patch.object(
                probe,
                "http_json",
                return_value={"buckets": [{"bucketId": "gemini-5h", "window": "5h", "remainingFraction": 0.8}]},
            ) as request,
        ):
            result = probe.fetch_antigravity(limiter, OBSERVED_AT)

        limiter.admit.assert_called_once_with("antigravity")
        args, kwargs = request.call_args
        self.assertEqual(args, (probe.ANTIGRAVITY_USAGE_URL,))
        self.assertEqual(kwargs["method"], "POST")
        self.assertEqual(kwargs["headers"]["Authorization"], "Bearer test-token")
        # Google omits the Gemini groups for a generic IDE identity.
        self.assertRegex(kwargs["headers"]["User-Agent"],
                         r"^antigravity/cli/1\.6\.1 \(aidev_client; os_type=(darwin|linux|windows); arch=[a-z0-9_]+; auth_method=consumer\)$")
        self.assertEqual(kwargs["body"], {})
        self.assertEqual(result["windows"][0]["remaining_percent"], 80)
        self.assertEqual(result["status"], "partial")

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
