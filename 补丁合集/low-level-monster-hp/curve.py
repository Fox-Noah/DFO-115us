"""Low-level HP curve, relative to the 2026-10-20 pre-adjustment values."""
from fractions import Fraction


def factor(level):
    if 1 <= level <= 8:
        return Fraction(9, 10) - Fraction(level-1, 140)
    if 8 < level <= 13:
        return Fraction(85-(level-8), 100)
    if 13 < level <= 30:
        return Fraction(4, 5)
    if 30 < level < 50:
        return Fraction(80+(level-30), 100)
    return Fraction(1)


def scale(value, level):
    ratio = factor(level)
    return max(1, (value*ratio.numerator*2+ratio.denominator)//(ratio.denominator*2))
