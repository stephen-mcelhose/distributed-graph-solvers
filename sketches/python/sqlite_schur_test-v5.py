"""
Generic SQLite & Python Schur Complement Solver (v5)
===================================================
Authoritative implementation requiring EXPLICIT capturing_states parameter.
The system architect MUST specify the exact list of boundary/capturing node IDs.
"""

import sqlite3
import numpy as np

class GenericSqliteSchurSolverV5:
    """
    Generic relational SQL Schur Complement solver requiring explicit capturing_states.
    """
    def __init__(self, db_conn=None, pivot_epsilon=1e-9):
        self.conn = db_conn if db_conn else sqlite3.connect(":memory:")
        self.cursor = self.conn.cursor()
        self.step_counter = 0
        self.pivot_epsilon = pivot_epsilon

    def load_matrix(self, table_name: str, system_matrix: np.ndarray) -> int:
        N, C = system_matrix.shape
        assert N == C, "System matrix must be square"
        self.cursor.execute(f"DROP TABLE IF EXISTS {table_name}")
        self.cursor.execute(f"CREATE TABLE {table_name} (row_idx INT, col_idx INT, cell_value REAL, PRIMARY KEY (row_idx, col_idx))")
        
        rows = [(r + 1, c + 1, float(system_matrix[r, c])) for r in range(N) for c in range(N)]
        self.cursor.executemany(f"INSERT INTO {table_name} VALUES (?, ?, ?)", rows)
        self.conn.commit()
        return N

    def check_pivot_conditioning(self, src_table: str, p1: int, p2: int) -> float:
        query = f"""
        SELECT 
            MAX(CASE WHEN row_idx = {p1} AND col_idx = {p1} THEN cell_value END) AS pivot_00,
            MAX(CASE WHEN row_idx = {p1} AND col_idx = {p2} THEN cell_value END) AS pivot_01,
            MAX(CASE WHEN row_idx = {p2} AND col_idx = {p1} THEN cell_value END) AS pivot_10,
            MAX(CASE WHEN row_idx = {p2} AND col_idx = {p2} THEN cell_value END) AS pivot_11
        FROM {src_table}
        """
        self.cursor.execute(query)
        p00, p01, p10, p11 = self.cursor.fetchone()
        det = abs(p00 * p11 - p01 * p10)
        return det

    def eliminate_pivot_pair(self, src_table: str, dest_table: str, current_nodes: list, p1: int, p2: int) -> list:
        det = self.check_pivot_conditioning(src_table, p1, p2)
        if det < self.pivot_epsilon:
            raise ValueError(f"Pivot block ({p1}, {p2}) is ill-conditioned (det = {det:.2e} < {self.pivot_epsilon:.2e})")

        remaining_nodes = [n for n in current_nodes if n != p1 and n != p2]
        rem_sql = ", ".join(map(str, remaining_nodes))
        
        self.cursor.execute(f"DROP TABLE IF EXISTS {dest_table}")
        sql = f"""
        CREATE TABLE {dest_table} (row_idx INT, col_idx INT, cell_value REAL, PRIMARY KEY (row_idx, col_idx));

        INSERT INTO {dest_table} (row_idx, col_idx, cell_value)
        WITH 
        pivot_block_elements AS (
            SELECT 
                MAX(CASE WHEN row_idx = {p1} AND col_idx = {p1} THEN cell_value END) AS pivot_00,
                MAX(CASE WHEN row_idx = {p1} AND col_idx = {p2} THEN cell_value END) AS pivot_01,
                MAX(CASE WHEN row_idx = {p2} AND col_idx = {p1} THEN cell_value END) AS pivot_10,
                MAX(CASE WHEN row_idx = {p2} AND col_idx = {p2} THEN cell_value END) AS pivot_11
            FROM {src_table}
        ),
        pivot_block_inverse AS (
            SELECT 
                (pivot_11 / (pivot_00 * pivot_11 - pivot_01 * pivot_10)) AS inv_pivot_00,
                (-pivot_01 / (pivot_00 * pivot_11 - pivot_01 * pivot_10)) AS inv_pivot_01,
                (-pivot_10 / (pivot_00 * pivot_11 - pivot_01 * pivot_10)) AS inv_pivot_10,
                (pivot_00 / (pivot_00 * pivot_11 - pivot_01 * pivot_10)) AS inv_pivot_11
            FROM pivot_block_elements
        ),
        schur_path_updates AS (
            SELECT 
                inbound.row_idx AS row_idx,
                outbound.col_idx AS col_idx,
                SUM(
                    inbound.cell_value * 
                    CASE 
                        WHEN inbound.col_idx = {p1} AND outbound.row_idx = {p1} THEN pivot_inv.inv_pivot_00
                        WHEN inbound.col_idx = {p1} AND outbound.row_idx = {p2} THEN pivot_inv.inv_pivot_01
                        WHEN inbound.col_idx = {p2} AND outbound.row_idx = {p1} THEN pivot_inv.inv_pivot_10
                        WHEN inbound.col_idx = {p2} AND outbound.row_idx = {p2} THEN pivot_inv.inv_pivot_11
                    END * 
                    outbound.cell_value
                ) AS update_val
            FROM {src_table} inbound
            CROSS JOIN pivot_block_inverse pivot_inv
            JOIN {src_table} outbound ON (inbound.col_idx = {p1} OR inbound.col_idx = {p2}) AND (outbound.row_idx = {p1} OR outbound.row_idx = {p2})
            WHERE inbound.row_idx IN ({rem_sql}) AND outbound.col_idx IN ({rem_sql})
            GROUP BY inbound.row_idx, outbound.col_idx
        )
        SELECT 
            target_block.row_idx AS row_idx,
            target_block.col_idx AS col_idx,
            (target_block.cell_value - COALESCE(schur_path.update_val, 0.0)) AS cell_value
        FROM {src_table} target_block
        LEFT JOIN schur_path_updates schur_path ON target_block.row_idx = schur_path.row_idx AND target_block.col_idx = schur_path.col_idx
        WHERE target_block.row_idx IN ({rem_sql}) AND target_block.col_idx IN ({rem_sql});
        """
        
        self.cursor.executescript(sql)
        self.conn.commit()
        return remaining_nodes

    def cascade_solve(self, initial_table: str, all_nodes: list, capturing_states: list) -> tuple:
        """
        Solves system matrix down to capturing_states.
        capturing_states MUST be explicitly passed as a list of boundary node IDs.
        """
        if not capturing_states:
            raise ValueError("capturing_states list cannot be empty")
        
        capturing_set = set(capturing_states)
        eliminable_nodes = [n for n in all_nodes if n not in capturing_set]
        
        current_nodes = list(all_nodes)
        curr_table = initial_table
        
        # Eliminate pairs from the eliminable set
        while len(eliminable_nodes) >= 2:
            p1 = eliminable_nodes.pop()
            p2 = eliminable_nodes.pop()
            self.step_counter += 1
            next_table = f"matrix_step_{self.step_counter}"
            current_nodes = self.eliminate_pivot_pair(curr_table, next_table, current_nodes, p1, p2)
            curr_table = next_table
            
        rem_len = len(current_nodes)
        node_map = {n: i for i, n in enumerate(current_nodes)}
        res = np.zeros((rem_len, rem_len))
        
        self.cursor.execute(f"SELECT row_idx, col_idx, cell_value FROM {curr_table}")
        for r, c, val in self.cursor.fetchall():
            res[node_map[r], node_map[c]] = val
            
        return res, current_nodes

def run_suite_v5():
    solver = GenericSqliteSchurSolverV5()
    results = []
    tests = [(7, [1, 2, 3, 4, 5]), (10, [1, 2, 3, 4]), (15, [1, 2, 3, 4, 5])]
    for idx, (N, cap_states) in enumerate(tests, 1):
        np.random.seed(40 + idx)
        R = np.random.randn(N, N)
        M = R.T @ R + np.eye(N) * 2.5
        
        all_nodes = list(range(1, N + 1))
        T = len(cap_states)
        boundary_idx = [n - 1 for n in cap_states]
        internal_idx = [n - 1 for n in all_nodes if n not in cap_states]
        
        A_true = M[np.ix_(boundary_idx, boundary_idx)]
        B_true = M[np.ix_(boundary_idx, internal_idx)]
        C_true = M[np.ix_(internal_idx, boundary_idx)]
        D_true = M[np.ix_(internal_idx, internal_idx)]
        S_true = A_true - B_true @ np.linalg.inv(D_true) @ C_true
        
        tbl_name = f"matrix_{N}x{N}"
        solver.load_matrix(tbl_name, M)
        S_sql, final_nodes = solver.cascade_solve(tbl_name, all_nodes, capturing_states=cap_states)
        
        max_err = np.max(np.abs(S_sql - S_true))
        assert max_err < 1e-11
        results.append((N, len(final_nodes), max_err))
    return results

if __name__ == "__main__":
    res = run_suite_v5()
    print("V5 Solver Execution Verified (Explicit capturing_states):", res)
