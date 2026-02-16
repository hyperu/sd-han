# IP Address Management for SD-HAN Coordinator
#
# This module handles:
# - Subnet allocation
# - IP address assignment
# - Duplicate detection
import ipaddress
import sqlite3
from typing import Optional, List, Dict
from datetime import datetime
import threading


class IPAM:
    """IP Address Management for SD-HAN nodes."""

    def __init__(self, db_path: str = "/tmp/sd-han.db", subnet: str = "10.10.170.0/24"):
        self.db_path = db_path
        self.subnet = ipaddress.ip_network(subnet)
        self._init_db()

    def _get_connection(self) -> sqlite3.Connection:
        """Get a database connection."""
        return sqlite3.connect(self.db_path)

    def _init_db(self):
        """Initialize the IPAM database tables."""
        conn = self._get_connection()
        cursor = conn.cursor()

        # Create IP allocation table
        cursor.execute('''
            CREATE TABLE IF NOT EXISTS ipam (
                ip_address TEXT PRIMARY KEY,
                node_id TEXT NOT NULL,
                allocated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
                last_seen TIMESTAMP,
                status TEXT DEFAULT 'allocated'
            )
        ''')

        # Create index for faster lookups
        cursor.execute('''
            CREATE INDEX IF NOT EXISTS idx_ipam_node_id ON ipam(node_id)
        ''')

        conn.commit()
        conn.close()

    def allocate_ip(self, node_id: str) -> str:
        """Allocate an IP address for a node."""
        conn = self._get_connection()
        cursor = conn.cursor()

        try:
            # Find first available IP (skip network and broadcast)
            available_ips = [
                str(ip) for ip in self.subnet.hosts()
            ]

            # Check which IPs are already allocated
            cursor.execute("SELECT ip_address FROM ipam WHERE status = 'allocated'")
            allocated = {row[0] for row in cursor.fetchall()}

            for ip in available_ips:
                if ip not in allocated:
                    # Allocate this IP
                    cursor.execute(
                        "INSERT INTO ipam (ip_address, node_id) VALUES (?, ?)",
                        (ip, node_id)
                    )
                    conn.commit()
                    conn.close()
                    return ip

            raise ValueError("No available IP addresses in subnet")
        finally:
            conn.close()

    def release_ip(self, node_id: str) -> bool:
        """Release an IP address for a node."""
        conn = self._get_connection()
        cursor = conn.cursor()

        try:
            cursor.execute(
                "DELETE FROM ipam WHERE node_id = ?",
                (node_id,)
            )
            conn.commit()
            return cursor.rowcount > 0
        finally:
            conn.close()

    def get_ip_for_node(self, node_id: str) -> Optional[str]:
        """Get the allocated IP for a node."""
        conn = self._get_connection()
        cursor = conn.cursor()

        try:
            cursor.execute(
                "SELECT ip_address FROM ipam WHERE node_id = ? AND status = 'allocated'",
                (node_id,)
            )
            result = cursor.fetchone()
            return result[0] if result else None
        finally:
            conn.close()

    def get_node_for_ip(self, ip_address: str) -> Optional[str]:
        """Get the node ID for an IP address."""
        conn = self._get_connection()
        cursor = conn.cursor()

        try:
            cursor.execute(
                "SELECT node_id FROM ipam WHERE ip_address = ? AND status = 'allocated'",
                (ip_address,)
            )
            result = cursor.fetchone()
            return result[0] if result else None
        finally:
            conn.close()

    def mark_ip_stale(self, ip_address: str):
        """Mark an IP address as stale (node not responding)."""
        conn = self._get_connection()
        cursor = conn.cursor()

        try:
            cursor.execute(
                "UPDATE ipam SET status = 'stale' WHERE ip_address = ?",
                (ip_address,)
            )
            conn.commit()
        finally:
            conn.close()

    def get_allocated_ips(self) -> List[Dict]:
        """Get all allocated IP addresses."""
        conn = self._get_connection()
        cursor = conn.cursor()

        try:
            cursor.execute('''
                SELECT ip_address, node_id, allocated_at, last_seen, status
                FROM ipam
                ORDER BY allocated_at
            ''')
            return [
                {
                    "ip_address": row[0],
                    "node_id": row[1],
                    "allocated_at": row[2],
                    "last_seen": row[3],
                    "status": row[4]
                }
                for row in cursor.fetchall()
            ]
        finally:
            conn.close()

    def get_subnet_info(self) -> Dict:
        """Get information about the managed subnet."""
        conn = self._get_connection()
        cursor = conn.cursor()

        try:
            cursor.execute("SELECT COUNT(*) FROM ipam WHERE status = 'allocated'")
            allocated_count = cursor.fetchone()[0]

            total_hosts = self.subnet.num_addresses - 2  # Exclude network and broadcast
            available = total_hosts - allocated_count

            return {
                "subnet": str(self.subnet),
                "network_address": str(self.subnet.network_address),
                "broadcast_address": str(self.subnet.broadcast_address),
                "total_hosts": total_hosts,
                "allocated": allocated_count,
                "available": max(0, available)
            }
        finally:
            conn.close()

    def cleanup_stale_entries(self, max_age_hours: int = 24):
        """Remove IP allocations older than max_age."""
        conn = self._get_connection()
        cursor = conn.cursor()

        try:
            cursor.execute('''
                DELETE FROM ipam
                WHERE status = 'stale'
                AND allocated_at < datetime('now', ?)
            ''', (f'-{max_age_hours} hours',))
            conn.commit()
            return cursor.rowcount
        finally:
            conn.close()

    def check_ip_available(self, ip_address: str) -> bool:
        """Check if an IP address is available for allocation."""
        if ip_address not in self.subnet:
            return False

        conn = self._get_connection()
        cursor = conn.cursor()

        try:
            cursor.execute(
                "SELECT status FROM ipam WHERE ip_address = ?",
                (ip_address,)
            )
            result = cursor.fetchone()
            return result is None or result[0] == 'released'
        finally:
            conn.close()

    def reserve_ip(self, ip_address: str, node_id: str) -> bool:
        """Reserve a specific IP address for a node."""
        if ip_address not in self.subnet:
            return False

        conn = self._get_connection()
        cursor = conn.cursor()

        try:
            # Check if IP is available
            if not self.check_ip_available(ip_address):
                return False

            cursor.execute(
                "INSERT INTO ipam (ip_address, node_id, status) VALUES (?, ?, 'allocated')",
                (ip_address, node_id)
            )
            conn.commit()
            return True
        except sqlite3.IntegrityError:
            return False
        finally:
            conn.close()
