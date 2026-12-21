"""Type-only stubs converting raw telemetry streams into measurement system matrices."""

from __future__ import annotations

from typing import Protocol

from dgs.types import (
    MeasurementWindowSpec,
    SystemMatrixSpec,
    TelemetryEvent,
)


class MeasurementBuilder(Protocol):
    def build_matrix(
        self,
        window: MeasurementWindowSpec,
        events: list[TelemetryEvent],
    ) -> SystemMatrixSpec: ...
