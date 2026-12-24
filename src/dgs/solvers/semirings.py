"""Generic Python star-semiring catalog and 2x2 Kleene-star reducer (Phase 8B).

Mirrors go/semiring/ and go/reducer/ so Python reference reductions can
cross-validate both relational SQLite (SqliteSemiringReducer) and Go
(ReduceSemiringToCapturingStates) across all scalar star-semirings.
"""

from __future__ import annotations

import math
from dataclasses import dataclass
from typing import Protocol

import numpy as np

from dgs.types import FloatMatrix


class StarSemiring(Protocol):
    """Scalar star-semiring contract (S, +, *, 0, 1, *) with pivot guards."""

    @property
    def zero(self) -> float: ...

    @property
    def one(self) -> float: ...

    def plus(self, a: float, b: float) -> float: ...

    def times(self, a: float, b: float) -> float: ...

    def star(self, a: float) -> float: ...

    def check_scalar(self, node_idx: int, p00: float) -> None: ...

    def check_pair(
        self,
        p0_idx: int,
        p1_idx: int,
        p00: float,
        p01: float,
        p10: float,
        p11: float,
    ) -> None: ...


@dataclass(frozen=True, slots=True)
class TropicalMinPlus:
    zero: float = math.inf
    one: float = 0.0

    def plus(self, a: float, b: float) -> float:
        return a if a <= b else b

    def times(self, a: float, b: float) -> float:
        if math.isinf(a) and a > 0 or math.isinf(b) and b > 0:
            return math.inf
        return a + b

    def star(self, _a: float) -> float:
        return 0.0

    def check_scalar(self, node_idx: int, p00: float) -> None:
        if not (p00 >= 0.0):
            raise ValueError(f"tropical_min_plus negative self-loop at {node_idx}: {p00}")

    def check_pair(
        self, p0_idx: int, p1_idx: int, p00: float, p01: float, p10: float, p11: float
    ) -> None:
        if not (p00 >= 0.0):
            raise ValueError(f"tropical_min_plus negative self-loop at {p0_idx}: {p00}")
        if not (p11 >= 0.0):
            raise ValueError(f"tropical_min_plus negative self-loop at {p1_idx}: {p11}")
        if not (p01 + p10 >= 0.0):
            raise ValueError(
                f"tropical_min_plus negative 2-cycle at ({p0_idx}, {p1_idx}): {p01 + p10}"
            )


@dataclass(frozen=True, slots=True)
class TropicalMaxPlus:
    zero: float = -math.inf
    one: float = 0.0

    def plus(self, a: float, b: float) -> float:
        return a if a >= b else b

    def times(self, a: float, b: float) -> float:
        if math.isinf(a) and a < 0 or math.isinf(b) and b < 0:
            return -math.inf
        return a + b

    def star(self, _a: float) -> float:
        return 0.0

    def check_scalar(self, node_idx: int, p00: float) -> None:
        if not (p00 <= 0.0):
            raise ValueError(f"tropical_max_plus positive self-loop at {node_idx}: {p00}")

    def check_pair(
        self, p0_idx: int, p1_idx: int, p00: float, p01: float, p10: float, p11: float
    ) -> None:
        if not (p00 <= 0.0):
            raise ValueError(f"tropical_max_plus positive self-loop at {p0_idx}: {p00}")
        if not (p11 <= 0.0):
            raise ValueError(f"tropical_max_plus positive self-loop at {p1_idx}: {p11}")
        if not (p01 + p10 <= 0.0):
            raise ValueError(
                f"tropical_max_plus positive 2-cycle at ({p0_idx}, {p1_idx}): {p01 + p10}"
            )


@dataclass(frozen=True, slots=True)
class Bottleneck:
    zero: float = -math.inf
    one: float = math.inf

    def plus(self, a: float, b: float) -> float:
        return a if a >= b else b

    def times(self, a: float, b: float) -> float:
        return a if a <= b else b

    def star(self, _a: float) -> float:
        return math.inf

    def check_scalar(self, _node_idx: int, _p00: float) -> None:
        return None

    def check_pair(
        self, _p0: int, _p1: int, _p00: float, _p01: float, _p10: float, _p11: float
    ) -> None:
        return None


@dataclass(frozen=True, slots=True)
class SumProduct:
    zero: float = 0.0
    one: float = 1.0

    def plus(self, a: float, b: float) -> float:
        return a + b

    def times(self, a: float, b: float) -> float:
        return a * b

    def star(self, a: float) -> float:
        return 1.0 / (1.0 - a)

    def check_scalar(self, node_idx: int, p00: float) -> None:
        if not (0.0 <= p00 < 1.0):
            raise ValueError(f"sum_product divergence hazard at {node_idx}: {p00}")

    def check_pair(
        self, p0_idx: int, p1_idx: int, p00: float, p01: float, p10: float, p11: float
    ) -> None:
        if not (0.0 <= p00 < 1.0):
            raise ValueError(f"sum_product divergence hazard at {p0_idx}: {p00}")
        if not (0.0 <= p11 < 1.0):
            raise ValueError(f"sum_product divergence hazard at {p1_idx}: {p11}")
        loop00 = p00 + p01 * (1.0 / (1.0 - p11)) * p10
        if not (0.0 <= p01 and 0.0 <= p10 and loop00 < 1.0):
            raise ValueError(
                f"sum_product divergence hazard at ({p0_idx}, {p1_idx}): loop={loop00}"
            )


@dataclass(frozen=True, slots=True)
class MaxProduct:
    zero: float = 0.0
    one: float = 1.0

    def plus(self, a: float, b: float) -> float:
        return a if a >= b else b

    def times(self, a: float, b: float) -> float:
        return a * b

    def star(self, _a: float) -> float:
        return 1.0

    def check_scalar(self, node_idx: int, p00: float) -> None:
        if not (0.0 <= p00 <= 1.0):
            raise ValueError(f"max_product weight out of [0, 1] at {node_idx}: {p00}")

    def check_pair(
        self, p0_idx: int, p1_idx: int, p00: float, p01: float, p10: float, p11: float
    ) -> None:
        if not (0.0 <= p00 <= 1.0):
            raise ValueError(f"max_product weight out of [0, 1] at {p0_idx}: {p00}")
        if not (0.0 <= p11 <= 1.0):
            raise ValueError(f"max_product weight out of [0, 1] at {p1_idx}: {p11}")
        if not (0.0 <= p01 and 0.0 <= p10 and p01 * p10 <= 1.0):
            raise ValueError(
                f"max_product amplifying 2-cycle at ({p0_idx}, {p1_idx}): {p01 * p10}"
            )


@dataclass(frozen=True, slots=True)
class LogSemiring:
    """Log-domain sum-product semiring (logaddexp, +, -inf, 0.0) using log1p/expm1 (Trick T-09)."""

    zero: float = -math.inf
    one: float = 0.0

    def plus(self, a: float, b: float) -> float:
        if math.isinf(a) and a < 0:
            return b
        if math.isinf(b) and b < 0:
            return a
        hi, lo = (a, b) if a >= b else (b, a)
        return hi + math.log1p(math.exp(lo - hi))

    def times(self, a: float, b: float) -> float:
        if (math.isinf(a) and a < 0) or (math.isinf(b) and b < 0):
            return -math.inf
        return a + b

    def star(self, a: float) -> float:
        if math.isinf(a) and a < 0:
            return 0.0
        # -log(1 - exp(a)) = -log(-expm1(a)) for a < 0 (Trick T-09).
        return -math.log(-math.expm1(a))

    def check_scalar(self, node_idx: int, p00: float) -> None:
        if not (p00 < 0.0):
            raise ValueError(f"log semiring non-negative loop at {node_idx}: {p00}")

    def check_pair(
        self, p0_idx: int, p1_idx: int, p00: float, p01: float, p10: float, p11: float
    ) -> None:
        if not (p00 < 0.0):
            raise ValueError(f"log semiring non-negative loop at {p0_idx}: {p00}")
        if not (p11 < 0.0):
            raise ValueError(f"log semiring non-negative loop at {p1_idx}: {p11}")
        loop00 = self.plus(p00, self.times(p01, self.times(self.star(p11), p10)))
        if not (loop00 < 0.0):
            raise ValueError(f"log semiring divergence at ({p0_idx}, {p1_idx}): loop={loop00}")


@dataclass(frozen=True, slots=True)
class BooleanSemiring:
    zero: float = 0.0
    one: float = 1.0

    def plus(self, a: float, b: float) -> float:
        return 1.0 if (a != 0.0 or b != 0.0) else 0.0

    def times(self, a: float, b: float) -> float:
        return 1.0 if (a != 0.0 and b != 0.0) else 0.0

    def star(self, _a: float) -> float:
        return 1.0

    def check_scalar(self, _node_idx: int, _p00: float) -> None:
        return None

    def check_pair(
        self, _p0: int, _p1: int, _p00: float, _p01: float, _p10: float, _p11: float
    ) -> None:
        return None


def star_2x2(
    semiring: StarSemiring,
    d00: float,
    d01: float,
    d10: float,
    d11: float,
) -> tuple[float, float, float, float]:
    """Exact non-idempotent-safe 2x2 Kleene star matching go/semiring/schur.go."""
    star11 = semiring.star(d11)
    d01_star11 = semiring.times(d01, star11)
    schur00 = semiring.plus(d00, semiring.times(d01_star11, d10))

    s00 = semiring.star(schur00)
    s01 = semiring.times(s00, d01_star11)
    s10 = semiring.times(star11, semiring.times(d10, s00))
    s11 = semiring.plus(star11, semiring.times(s10, d01_star11))
    return s00, s01, s10, s11


def reduce_semiring_matrix(
    full_matrix: FloatMatrix,
    boundary_indices: tuple[int, ...],
    internal_indices: tuple[int, ...],
    semiring: StarSemiring,
) -> FloatMatrix:
    """Eliminate internal_indices in-place via localized 2x2 and 1x1 Kleene-star pivots."""
    if not boundary_indices:
        raise ValueError("boundary_indices cannot be empty")
    order = list(boundary_indices) + list(internal_indices)
    work = np.asarray(full_matrix[np.ix_(order, order)], dtype=np.float64).copy()
    m = len(boundary_indices)
    active = len(order)

    while active > m:
        if active - m >= 2:
            p0, p1 = active - 2, active - 1
            p00, p01 = float(work[p0, p0]), float(work[p0, p1])
            p10, p11 = float(work[p1, p0]), float(work[p1, p1])
            semiring.check_pair(order[p0], order[p1], p00, p01, p10, p11)
            s00, s01, s10, s11 = star_2x2(semiring, p00, p01, p10, p11)
            for i in range(p0):
                b0, b1 = float(work[i, p0]), float(work[i, p1])
                if b0 == semiring.zero and b1 == semiring.zero:
                    continue
                t0 = semiring.plus(semiring.times(b0, s00), semiring.times(b1, s10))
                t1 = semiring.plus(semiring.times(b0, s01), semiring.times(b1, s11))
                for j in range(p0):
                    c0, c1 = float(work[p0, j]), float(work[p1, j])
                    upd = semiring.plus(semiring.times(t0, c0), semiring.times(t1, c1))
                    work[i, j] = semiring.plus(float(work[i, j]), upd)
            active -= 2
        else:
            p0 = active - 1
            p00 = float(work[p0, p0])
            semiring.check_scalar(order[p0], p00)
            s00 = semiring.star(p00)
            for i in range(p0):
                b0 = float(work[i, p0])
                if b0 == semiring.zero:
                    continue
                t0 = semiring.times(b0, s00)
                for j in range(p0):
                    c0 = float(work[p0, j])
                    work[i, j] = semiring.plus(float(work[i, j]), semiring.times(t0, c0))
            active -= 1

    return np.asarray(work[:m, :m], dtype=np.float64)
