#!/usr/bin/env python3
"""The warning digest reaches the inbox at most once a Pacific day, at 08:00 (w10/m1181).

Alertmanager v0.27 (the prometheus chart's alertmanager appVersion) flushes an
aggregation group group_wait after the group is created and every
group_interval after that. A flush outside the route's active_time_intervals
stops before the dedup stage and writes nothing to the notification log; a
flush inside it emails when DedupStage.needsUpdate says so: a firing alert the
last email did not carry, or the last email older than repeat_interval. Every
flush that does not fail drops the resolved alerts, and an empty group is
deleted, so the next warning starts a group with a new phase.

This replays that model with the warning route and the time interval committed
in deploy/gitops/base/prometheus.yaml over a year of Pacific time, both clock
changes included. gitops.yml runs it, with the yq it pins.
"""

from collections import Counter
import datetime as dt
import json
from pathlib import Path
import random
import re
import subprocess
import unittest
from zoneinfo import ZoneInfo

ROOT = Path(__file__).resolve().parent.parent
PACIFIC = ZoneInfo("America/Los_Angeles")
UTC = dt.timezone.utc
YEAR_START = dt.datetime(2027, 1, 1, tzinfo=UTC)
YEAR_END = dt.datetime(2028, 1, 1, tzinfo=UTC)
# The notification log stamps an email after it is sent, so its entry is a
# little younger than the flush that sent it.
SEND_LATENCY = dt.timedelta(seconds=2)
UNITS = {"ms": 0.001, "s": 1, "m": 60, "h": 3600, "d": 86400, "w": 604800, "y": 31536000}


def load_config():
    source = ROOT / "deploy/gitops/base/prometheus.yaml"
    out = subprocess.check_output(
        ["yq", "-o=json", "-I=0", ".spec.source.helm.values | from_yaml | .alertmanager.config", str(source)],
        text=True,
    )
    return json.loads(out)


def duration(text):
    parts = re.findall(r"(\d+)(ms|s|m|h|d|w|y)", text)
    assert parts and "".join(n + u for n, u in parts) == text, f"not a duration: {text}"
    return dt.timedelta(seconds=sum(int(n) * UNITS[u] for n, u in parts))


def minute_of_day(text):
    hours, minutes = text.split(":")
    return int(hours) * 60 + int(minutes)


class Window:
    """The route's active_time_intervals: times and a location, as Alertmanager reads them."""

    def __init__(self, config, names):
        defined = {d["name"]: d["time_intervals"] for d in config.get("time_intervals", [])}
        self.ranges = []
        for name in names:
            for interval in defined[name]:
                # The replay models these two fields only; weekdays or dates
                # need the model extended before they can be trusted.
                assert set(interval) <= {"times", "location"}, f"{name}: {sorted(interval)}"
                zone = ZoneInfo(interval.get("location", "UTC"))
                for times in interval["times"]:
                    self.ranges.append((zone, minute_of_day(times["start_time"]), minute_of_day(times["end_time"])))
        self.always = not names

    def contains(self, moment):
        if self.always:
            return True
        for zone, start, end in self.ranges:
            local = moment.astimezone(zone)
            # Alertmanager compares whole minutes: the end minute is outside.
            if start <= local.hour * 60 + local.minute < end:
                return True
        return False


class Route:
    def __init__(self, config, route):
        root = config["route"]
        self.group_wait = duration(route.get("group_wait", root["group_wait"]))
        self.group_interval = duration(route.get("group_interval", root["group_interval"]))
        self.repeat = duration(route.get("repeat_interval", root["repeat_interval"]))
        self.window = Window(config, route.get("active_time_intervals", []))


def warning_route(config):
    routes = [r for r in config["route"]["routes"] if r.get("matchers") == ['severity="warning"']]
    assert len(routes) == 1, "one route takes every warning"
    assert routes[0]["receiver"] == "platform-digest"
    assert routes[0].get("group_by") == ["severity"], "one digest holds every open warning"
    return Route(config, routes[0])


def needs_update(entry, firing, now, repeat):
    """DedupStage.needsUpdate for a receiver without send_resolved."""
    if entry is None:
        return bool(firing)
    logged_firing, logged_at = entry
    if not firing <= logged_firing:
        return True
    if not firing:
        return bool(logged_firing)
    return logged_at < now - repeat


def replay(route, warnings, end):
    """The digest emails for warnings [(fires, resolves)], as (sent at, warnings in it)."""
    emails, entry = [], None
    pending = sorted(range(len(warnings)), key=lambda i: warnings[i][0])
    held, next_flush = set(), None
    while True:
        next_fire = warnings[pending[0]][0] if pending else None
        if next_flush is not None and (next_fire is None or next_flush <= next_fire):
            now = next_flush
            if now >= end:
                break
            firing = frozenset(i for i in held if warnings[i][1] > now)
            if route.window.contains(now) and needs_update(entry, firing, now, route.repeat):
                if firing:
                    emails.append((now, firing))
                entry = (firing, now + SEND_LATENCY)
            held = set(firing)
            next_flush = now + route.group_interval if held else None
        elif next_fire is not None and next_fire < end:
            if not held:
                next_flush = next_fire + route.group_wait
            held.add(pending.pop(0))
        else:
            break
    return emails


def pacific_days(start, end):
    day, last = start.astimezone(PACIFIC).date(), (end - dt.timedelta(seconds=1)).astimezone(PACIFIC).date()
    while day <= last:
        yield day
        day += dt.timedelta(days=1)


def at_pacific(day, hour, minute):
    return dt.datetime(day.year, day.month, day.day, hour, minute, tzinfo=PACIFIC).astimezone(UTC)


class DigestScheduleTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.config = load_config()
        cls.route = warning_route(cls.config)

    def assert_in_window(self, emails):
        for sent, _ in emails:
            local = sent.astimezone(PACIFIC)
            self.assertTrue(dt.time(8, 0) <= local.time() < dt.time(8, 30), f"digest sent at {local}")

    def test_an_open_warning_is_in_one_digest_every_morning(self):
        # The group's phase is wherever its first warning fell; a year spans
        # the spring-forward day (23 hours between two mornings) and the
        # fall-back day (25 hours).
        for offset in (dt.timedelta(0), dt.timedelta(minutes=7, seconds=13), dt.timedelta(minutes=29, seconds=59)):
            with self.subTest(phase=offset):
                emails = replay(self.route, [(YEAR_START + offset, YEAR_END + dt.timedelta(days=30))], YEAR_END)
                self.assert_in_window(emails)
                days = [sent.astimezone(PACIFIC).date() for sent, _ in emails]
                expected = list(pacific_days(YEAR_START + dt.timedelta(days=1), YEAR_END))
                missing = sorted(set(expected) - set(days))
                self.assertEqual(missing, [], "days without the digest of a warning open all year")
                self.assertEqual(len(days), len(set(days)), "a day with two digests")

    def test_churning_warnings_never_reach_the_inbox_twice_a_day(self):
        # Five or six warnings a day, from a minute to three days long, fire
        # and clear at any hour: the shape that sent up to twenty digests a day.
        rng = random.Random(1181)
        span = (YEAR_END - YEAR_START).total_seconds()
        warnings = []
        for _ in range(2000):
            fires = YEAR_START + dt.timedelta(seconds=rng.uniform(0, span))
            lasts = dt.timedelta(seconds=60 * 4320 ** rng.random())
            warnings.append((fires, fires + lasts))
        emails = replay(self.route, warnings, YEAR_END)
        self.assert_in_window(emails)
        days = [sent.astimezone(PACIFIC).date() for sent, _ in emails]
        twice = sorted(d for d, n in Counter(days).items() if n > 1)
        self.assertEqual(twice, [], "days with more than one digest")
        # A warning open across the whole window is in that morning's digest.
        for day in pacific_days(YEAR_START + dt.timedelta(days=1), YEAR_END):
            opens, closes = at_pacific(day, 7, 30), at_pacific(day, 9, 0)
            if any(f <= opens and r >= closes for f, r in warnings):
                self.assertIn(day, days, f"a warning open from 07:30 to 09:00 on {day} reached no digest")

    def test_a_warning_that_fires_and_clears_between_two_mornings_is_never_emailed(self):
        day = dt.date(2027, 6, 1)
        fires, resolves = at_pacific(day, 9, 0), at_pacific(day + dt.timedelta(days=1), 7, 0)
        self.assertEqual(replay(self.route, [(fires, resolves)], YEAR_END), [])

    def test_pages_are_never_held_for_the_window(self):
        root = self.config["route"]
        self.assertNotIn("active_time_intervals", root)
        self.assertNotIn("mute_time_intervals", root)
        for route in root["routes"]:
            if route.get("matchers") != ['severity="warning"']:
                self.assertNotIn("active_time_intervals", route, route["matchers"])
                self.assertNotIn("mute_time_intervals", route, route["matchers"])


if __name__ == "__main__":
    unittest.main()
