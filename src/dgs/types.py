"""Core domain types for Schur-complement state reduction and telemetry measurements."""

from __future__ import annotations

from dataclasses import dataclass
from enum import StrEnum

import numpy as np
from numpy.typing import NDArray

type NodeID = int
type DatasetID = str
type FloatMatrix = NDArray[np.float64]


class StorageMode(StrEnum):
    SPARSE = "sparse"
    DENSE = "dense"


class OperatorKind(StrEnum):
    LINEAR_SCHUR = "equilibrium_linear_schur"
    MARKOV_ABSORBING = "markov_absorbing"
    DAG_PATH = "dag_path"
    TROPICAL_MIN_PLUS = "tropical_min_plus"
    TROPICAL_MAX_PLUS = "tropical_max_plus"
    BOTTLENECK = "bottleneck"
    SUM_PRODUCT = "sum_product"
    MAX_PRODUCT = "max_product"
    BOOLEAN = "boolean"


@dataclass(frozen=True, slots=True)
class EdgeEntry:
    row_idx: NodeID
    col_idx: NodeID
    cell_value: float


@dataclass(frozen=True, slots=True)
class SystemMatrixSpec:
    dataset_id: DatasetID
    all_nodes: tuple[NodeID, ...]
    capturing_states: tuple[NodeID, ...]
    entries: tuple[EdgeEntry, ...]
    storage_mode: StorageMode
    operator_kind: OperatorKind
    seed: int | None = None


@dataclass(frozen=True, slots=True)
class ConditioningReport:
    pivot_nodes: tuple[NodeID, ...]
    determinant: float
    condition_number: float
    is_well_conditioned: bool


@dataclass(frozen=True, slots=True)
class ReductionResult:
    dataset_id: DatasetID
    capturing_states: tuple[NodeID, ...]
    reduced_matrix: FloatMatrix
    elimination_passes: int
    elapsed_ms: float
    post_processed: bool = False


@dataclass(frozen=True, slots=True)
class TelemetryEvent:
    stream_id: str
    event_ts: str
    node_id: NodeID
    metric_name: str
    metric_val: float


@dataclass(frozen=True, slots=True)
class TransitionEvent:
    stream_id: str
    event_ts: str
    from_node: NodeID
    to_node: NodeID
    weight: float = 1.0


@dataclass(frozen=True, slots=True)
class MeasurementWindowSpec:
    window_id: str
    stream_id: str
    window_start: str
    window_end: str
    constructor_kind: str
    capturing_states: tuple[NodeID, ...]
