"""Builds a repeatable file-backed SQLite benchmark database via migrations + seeded fixtures."""

from __future__ import annotations

import sqlite3
import sys
from pathlib import Path

from dgs.db.loader import SqliteMatrixRepository
from dgs.db.migrator import apply_migrations
from dgs.fixtures.generators import (
    generate_dense_spd_dataset,
    generate_markov_chain_dataset,
    generate_sparse_fill_in_dataset,
)


def seed_benchmark_database(db_path: Path, seed: int = 42) -> list[str]:
    """Apply migrations and materialize deterministic benchmark datasets into db_path."""
    db_path.parent.mkdir(parents=True, exist_ok=True)
    conn = sqlite3.connect(db_path)
    try:
        conn.execute("PRAGMA journal_mode = WAL;")
        apply_migrations(conn)
        repo = SqliteMatrixRepository(conn)

        seeded_ids: list[str] = []
        for num_nodes in (10, 20, 40, 60, 100):
            cap_count = min(12, max(2, num_nodes // 5))
            cap = tuple(range(1, cap_count + 1))

            dense_spec = generate_dense_spd_dataset(
                f"dense_spd_n{num_nodes}_m{cap_count}",
                num_nodes=num_nodes,
                capturing_states=cap,
                seed=seed + num_nodes,
            )
            repo.save_dataset(dense_spec)
            seeded_ids.append(dense_spec.dataset_id)

            sparse_spec = generate_sparse_fill_in_dataset(
                f"sparse_spd_n{num_nodes}_m{cap_count}",
                num_nodes=num_nodes,
                capturing_states=cap,
                density=min(0.25, 4.0 / num_nodes),
                seed=seed + 1000 + num_nodes,
            )
            repo.save_dataset(sparse_spec)
            seeded_ids.append(sparse_spec.dataset_id)

        for num_nodes in (20, 60):
            cap_count = min(12, max(2, num_nodes // 5))
            cap = tuple(range(1, cap_count + 1))
            markov_spec = generate_markov_chain_dataset(
                f"markov_n{num_nodes}_m{cap_count}",
                num_nodes=num_nodes,
                capturing_states=cap,
                seed=seed + 2000 + num_nodes,
            )
            repo.save_dataset(markov_spec)
            seeded_ids.append(markov_spec.dataset_id)

        conn.execute("ANALYZE;")
        conn.execute("PRAGMA wal_checkpoint(TRUNCATE);")
        return seeded_ids
    finally:
        conn.close()


if __name__ == "__main__":
    target = Path(sys.argv[1]) if len(sys.argv) > 1 else Path("data/dgs.db")
    ids = seed_benchmark_database(target)
    print(f"Seeded {len(ids)} datasets into {target}: {', '.join(ids)}")
