"""Retime private companion attack recovery without changing animation content.

The body's final ATTACK BOX frame and everything before it retain their exact
native timing.  A TimingPlan maps the following interval onto a shorter one;
additional animations can use the same absolute-time mapping.
"""

from dataclasses import dataclass
import re

_FRAME = re.compile(r"(?im)^\[frame(\d+)\][ \t]*(?:\r?\n|$)")
_DELAY_TAG = re.compile(r"(?im)^\[delay\][ \t]*(?:\r?\n|$)")
_DELAY_VALUE = re.compile(r"[ \t]*(\d+)[ \t]*(?=\r?$)", re.M)
_ATTACK_BOX = re.compile(r"(?im)^\[attack box\][ \t]*(?:\r?\n|$)")


@dataclass(frozen=True)
class TimingPlan:
    """Original recovery [start_ms, end_ms] mapped to new_end_ms."""
    start_ms: int
    end_ms: int
    new_end_ms: int

    def __post_init__(self):
        if any(type(value) is not int for value in
               (self.start_ms, self.end_ms, self.new_end_ms)):
            raise ValueError("TimingPlan values must be integers")
        if not 0 <= self.start_ms < self.new_end_ms < self.end_ms:
            raise ValueError("Invalid recovery time mapping")

    def map_time(self, value):
        if value <= self.start_ms:
            return value
        if value >= self.end_ms:
            return value - (self.end_ms - self.new_end_ms)
        numerator = (value - self.start_ms) * (self.new_end_ms - self.start_ms)
        denominator = self.end_ms - self.start_ms
        return self.start_ms + (2 * numerator + denominator) // (2 * denominator)


def _frames(animation):
    if not isinstance(animation, str):
        raise TypeError("animation must be text")
    matches = list(_FRAME.finditer(animation))
    if not matches:
        raise ValueError("Animation has no frames")
    if [int(m.group(1)) for m in matches] != list(range(len(matches))):
        raise ValueError("Animation frame indices must be contiguous from zero")
    return [(m.end(), matches[i + 1].start() if i + 1 < len(matches) else len(animation))
            for i, m in enumerate(matches)]


def _delays(animation, frames):
    values, spans = [], []
    for index, (start, end) in enumerate(frames):
        tags = list(_DELAY_TAG.finditer(animation, start, end))
        if not tags:
            # Native frame construction initializes the delay to zero.
            values.append(0)
            spans.append(None)
            continue
        if len(tags) != 1:
            raise ValueError(f"Frame {index} has {len(tags)} DELAY tags")
        match = _DELAY_VALUE.match(animation, tags[0].end(), end)
        if not match:
            raise ValueError(f"Frame {index} has an invalid DELAY value")
        values.append(int(match.group(1)))
        spans.append(match.span(1))
    return values, spans


def _replace(animation, spans, before, after):
    for span, old, new in reversed(list(zip(spans, before, after))):
        if old != new:
            if span is None:
                raise ValueError("Cannot change the delay of a frame without a DELAY tag")
            start, end = span
            animation = animation[:start] + str(new) + animation[end:]
    return animation


def _mapped_durations(delays, plan):
    """Round mapped boundaries, preserving exact outside anchors and positive frames."""
    times = [0]
    for delay in delays:
        times.append(times[-1] + delay)
    unique = list(dict.fromkeys(times))
    targets = [plan.map_time(t) for t in unique]
    fixed = [t <= plan.start_ms or t >= plan.end_ms for t in unique]
    fixed[-1] = True
    # An upper bound reserves one millisecond per later positive frame, up to
    # the next exact anchor; duplicate zero-duration boundaries were grouped.
    upper = [0] * len(unique)
    upper[-1] = targets[-1]
    for i in range(len(unique) - 2, -1, -1):
        upper[i] = min(targets[i] if fixed[i] else upper[i + 1] - 1,
                       upper[i + 1] - 1)
        if fixed[i] and upper[i] != targets[i]:
            raise ValueError("Too many positive frames for the compressed time interval")
    mapped = [targets[0]]
    if mapped[0] > upper[0]:
        raise ValueError("Too many positive frames for the compressed time interval")
    for i in range(1, len(unique)):
        lower = mapped[-1] + 1
        if fixed[i]:
            value = targets[i]
            if not lower <= value <= upper[i]:
                raise ValueError("Too many positive frames for the compressed time interval")
        else:
            value = max(lower, min(targets[i], upper[i]))
            if value > upper[i]:
                raise ValueError("Too many positive frames for the compressed time interval")
        mapped.append(value)
    lookup = dict(zip(unique, mapped))
    return [lookup[b] - lookup[a] for a, b in zip(times, times[1:])]


def retime_recovery(animation: str, max_recovery_ms: int):
    """Return adjusted body text and a timing plan, or the unchanged text and None."""
    if type(max_recovery_ms) is not int or max_recovery_ms <= 0:
        raise ValueError("max_recovery_ms must be a positive integer")
    frames = _frames(animation)
    # Even a no-op must reject malformed explicit values.
    delays, spans = _delays(animation, frames)
    contacts = [i for i, (start, end) in enumerate(frames)
                if _ATTACK_BOX.search(animation, start, end)]
    if not contacts or contacts[-1] == len(frames) - 1:
        return animation, None
    start = sum(delays[:contacts[-1] + 1])
    end = sum(delays)
    if end - start <= max_recovery_ms:
        return animation, None
    plan = TimingPlan(start, end, start + max_recovery_ms)
    result = _mapped_durations(delays, plan)
    return _replace(animation, spans, delays, result), plan


def retime_layer(animation: str, timing_plan: TimingPlan):
    """Apply a body's absolute time mapping to a layer, preserving its frames."""
    if not isinstance(timing_plan, TimingPlan):
        raise TypeError("timing_plan must be a TimingPlan")
    frames = _frames(animation)
    delays, spans = _delays(animation, frames)
    result = _mapped_durations(delays, timing_plan)
    return _replace(animation, spans, delays, result)
