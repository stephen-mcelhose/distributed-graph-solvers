"""Deterministic graph and telemetry fixture generators for tests and benchmarks."""

from __future__ import annotations

from datetime import UTC, datetime, timedelta

import numpy as np

from dgs.types import (
    DatasetID,
    EdgeEntry,
    FloatMatrix,
    NodeID,
    OperatorKind,
    StorageMode,
    SystemMatrixSpec,
    TelemetryEvent,
)


def _matrix_to_entries(
    matrix: FloatMatrix,
    all_nodes: tuple[NodeID, ...],
    sparse: bool,
) -> tuple[EdgeEntry, ...]:
    n = len(all_nodes)
    entries: list[EdgeEntry] = []
    for i in range(n):
        row_node = all_nodes[i]
        for j in range(n):
            val = float(matrix[i, j])
            if sparse and val == 0.0:
                continue
            entries.append(EdgeEntry(row_node, all_nodes[j], val))
    return tuple(entries)


def generate_dense_spd_dataset(
    dataset_id: DatasetID,
    num_nodes: int,
    capturing_states: tuple[NodeID, ...],
    seed: int = 42,
) -> SystemMatrixSpec:
    rng = np.random.default_rng(seed)
    all_nodes = tuple(range(1, num_nodes + 1))
    raw = rng.standard_normal((num_nodes, num_nodes))
    matrix: FloatMatrix = raw.T @ raw + np.eye(num_nodes, dtype=np.float64) * 2.5

    return SystemMatrixSpec(
        dataset_id=dataset_id,
        all_nodes=all_nodes,
        capturing_states=capturing_states,
        entries=_matrix_to_entries(matrix, all_nodes, sparse=False),
        storage_mode=StorageMode.DENSE,
        operator_kind=OperatorKind.LINEAR_SCHUR,
        seed=seed,
    )


def generate_sparse_fill_in_dataset(
    dataset_id: DatasetID,
    num_nodes: int,
    capturing_states: tuple[NodeID, ...],
    density: float = 0.15,
    seed: int = 42,
) -> SystemMatrixSpec:
    rng = np.random.default_rng(seed)
    all_nodes = tuple(range(1, num_nodes + 1))
    cap_set = set(capturing_states)
    internal_indices = [i for i, n in enumerate(all_nodes) if n not in cap_set]
    boundary_indices = [i for i, n in enumerate(all_nodes) if n in cap_set]

    matrix: FloatMatrix = np.zeros((num_nodes, num_nodes), dtype=np.float64)

    # Guarantee indirect boundary <-> internal paths so elimination creates fill-in
    if internal_indices:
        for b_pos, b_idx in enumerate(boundary_indices):
            target_internal = internal_indices[b_pos % len(internal_indices)]
            weight = float(rng.uniform(0.2, 0.8))
            matrix[b_idx, target_internal] = weight
            matrix[target_internal, b_idx] = weight
        # Chain internal nodes so boundary nodes connect through Y
        for k in range(len(internal_indices) - 1):
            u, v = internal_indices[k], internal_indices[k + 1]
            weight = float(rng.uniform(0.2, 0.8))
            matrix[u, v] = weight
            matrix[v, u] = weight

    # Add sparse symmetric internal edges (never direct boundary-boundary edges)
    for i in internal_indices:
        for j in internal_indices:
            if j <= i or matrix[i, j] != 0.0:
                continue
            if rng.random() < density:
                weight = float(rng.uniform(0.1, 0.6))
                matrix[i, j] = weight
                matrix[j, i] = weight

    # Strictly diagonally dominant => SPD without adding off-diagonal fill
    row_sums = np.sum(np.abs(matrix), axis=1)
    for i in range(num_nodes):
        matrix[i, i] = float(row_sums[i]) + 2.0

    return SystemMatrixSpec(
        dataset_id=dataset_id,
        all_nodes=all_nodes,
        capturing_states=capturing_states,
        entries=_matrix_to_entries(matrix, all_nodes, sparse=True),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.LINEAR_SCHUR,
        seed=seed,
    )


def generate_dag_dataset(
    dataset_id: DatasetID,
    num_nodes: int,
    capturing_states: tuple[NodeID, ...],
    seed: int = 42,
) -> SystemMatrixSpec:
    rng = np.random.default_rng(seed)
    all_nodes = tuple(range(1, num_nodes + 1))
    matrix: FloatMatrix = np.zeros((num_nodes, num_nodes), dtype=np.float64)

    # Backbone forward path guarantees reachability; extra forward edges add branches
    for i in range(num_nodes - 1):
        matrix[i, i + 1] = float(rng.uniform(0.1, 0.5))
        for j in range(i + 2, num_nodes):
            if rng.random() < 0.35:
                matrix[i, j] = float(rng.uniform(0.05, 0.4))

    return SystemMatrixSpec(
        dataset_id=dataset_id,
        all_nodes=all_nodes,
        capturing_states=capturing_states,
        entries=_matrix_to_entries(matrix, all_nodes, sparse=True),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.DAG_PATH,
        seed=seed,
    )


def generate_markov_chain_dataset(
    dataset_id: DatasetID,
    num_nodes: int,
    capturing_states: tuple[NodeID, ...],
    seed: int = 42,
) -> SystemMatrixSpec:
    rng = np.random.default_rng(seed)
    all_nodes = tuple(range(1, num_nodes + 1))
    matrix: FloatMatrix = np.zeros((num_nodes, num_nodes), dtype=np.float64)

    for i in range(num_nodes):
        # Guarantee at least 2 outgoing edges per state so every row is normalizable
        matrix[i, (i + 1) % num_nodes] = float(rng.uniform(0.2, 1.0))
        matrix[i, (i + 2) % num_nodes] = float(rng.uniform(0.1, 0.8))
        for j in range(num_nodes):
            if matrix[i, j] == 0.0 and rng.random() < 0.25:
                matrix[i, j] = float(rng.uniform(0.05, 0.5))
        row_total = float(np.sum(matrix[i]))
        matrix[i] /= row_total

    return SystemMatrixSpec(
        dataset_id=dataset_id,
        all_nodes=all_nodes,
        capturing_states=capturing_states,
        entries=_matrix_to_entries(matrix, all_nodes, sparse=True),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.MARKOV_ABSORBING,
        seed=seed,
    )


def generate_tropical_dataset(
    dataset_id: DatasetID,
    num_nodes: int,
    capturing_states: tuple[NodeID, ...],
    seed: int = 42,
) -> SystemMatrixSpec:
    """Generate a non-negative sparse shortest-path graph (including a 0.0-cost edge)."""
    rng = np.random.default_rng(seed)
    all_nodes = tuple(range(1, num_nodes + 1))
    entries: list[EdgeEntry] = []

    for i in range(num_nodes):
        # Forward chain guarantees multi-hop reachability across internal nodes
        if i + 1 < num_nodes:
            weight = 0.0 if i == num_nodes // 2 else float(rng.uniform(0.5, 5.0))
            entries.append(EdgeEntry(all_nodes[i], all_nodes[i + 1], weight))
        for j in range(num_nodes):
            if i != j and j != i + 1 and rng.random() < 0.2:
                entries.append(EdgeEntry(all_nodes[i], all_nodes[j], float(rng.uniform(0.5, 10.0))))

    return SystemMatrixSpec(
        dataset_id=dataset_id,
        all_nodes=all_nodes,
        capturing_states=capturing_states,
        entries=tuple(entries),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.TROPICAL_MIN_PLUS,
        seed=seed,
    )


def generate_telemetry_events(
    stream_id: str,
    num_nodes: int,
    num_samples: int,
    seed: int = 42,
) -> list[TelemetryEvent]:
    rng = np.random.default_rng(seed)
    base_ts = datetime(2026, 1, 1, 0, 0, 0, tzinfo=UTC)
    events: list[TelemetryEvent] = []

    for sample_idx in range(num_samples):
        ts = (base_ts + timedelta(milliseconds=10 * sample_idx)).isoformat()
        for node_id in range(1, num_nodes + 1):
            val = float(rng.normal(loc=10.0 + node_id, scale=1.5))
            events.append(
                TelemetryEvent(
                    stream_id=stream_id,
                    event_ts=ts,
                    node_id=node_id,
                    metric_name="latency_ms",
                    metric_val=val,
                )
            )
    return events
