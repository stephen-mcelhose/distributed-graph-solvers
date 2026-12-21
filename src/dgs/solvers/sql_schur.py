"""Type-only stubs for relational SQL Schur state-reduction solver."""

from __future__ import annotations

import sqlite3
from typing import Protocol

from dgs.types import (
    DatasetID,
    NodeID,
    OperatorKind,
    ReductionResult,
)


class StateReducer(Protocol):
    def reduce_to_capturing_states(
        self,
        dataset_id: DatasetID,
        capturing_states: tuple[NodeID, ...],
        operator_kind: OperatorKind = OperatorKind.LINEAR_SCHUR,
    ) -> ReductionResult: ...


class SqliteSchurReducer:
    """Stub SQLite state-reduction solver — to be built from the ground up via TDD."""

    def __init__(
        self,
        connection: sqlite3.Connection,
        max_condition_number: float = 1e12,
    ) -> None:
        self._connection = connection
        self._max_condition_number = max_condition_number

    def reduce_to_capturing_states(
        self,
        dataset_id: DatasetID,
        capturing_states: tuple[NodeID, ...],
        operator_kind: OperatorKind = OperatorKind.LINEAR_SCHUR,
    ) -> ReductionResult:
        raise NotImplementedError
