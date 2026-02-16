#!/usr/bin/env python3
"""
SD-HAN ACL (Access Control List) Manager

Handles peer access control for the coordinator.
"""

import json
import logging
from dataclasses import dataclass, field
from datetime import datetime
from enum import Enum
from typing import Dict, List, Optional, Set

logger = logging.getLogger("acl")


class Policy(str, Enum):
    """ACL policy types"""
    ALLOW = "allow"
    DENY = "deny"


class ACLRule:
    """Single ACL rule"""

    def __init__(
        self,
        peer_id: str,
        policy: Policy,
        allowed_ips: Optional[List[str]] = None,
        blocked_ips: Optional[List[str]] = None,
        created_at: Optional[str] = None,
    ):
        self.peer_id = peer_id
        self.policy = policy  # "allow" or "deny"
        self.allowed_ips = allowed_ips or []  # List of CIDR patterns
        self.blocked_ips = blocked_ips or []
        self.created_at = created_at or datetime.now().isoformat()

    def to_dict(self) -> dict:
        return {
            "peer_id": self.peer_id,
            "policy": self.policy.value,
            "allowed_ips": self.allowed_ips,
            "blocked_ips": self.blocked_ips,
            "created_at": self.created_at,
        }

    @classmethod
    def from_dict(cls, data: dict) -> "ACLRule":
        return cls(
            peer_id=data["peer_id"],
            policy=Policy(data["policy"]),
            allowed_ips=data.get("allowed_ips", []),
            blocked_ips=data.get("blocked_ips", []),
            created_at=data.get("created_at"),
        )


class ACLStore:
    """
    In-memory ACL storage with SQLite persistence

    ACL Rules:
    - default_policy: "allow" or "deny" for new peers
    - rules: Specific peer restrictions
    - blocked: List of blocked peer IDs
    """

    def __init__(self, db_path: str = "/data/sd-han-acl.db"):
        self.db_path = db_path
        self._db = None

        # In-memory storage
        self.default_policy: Policy = Policy.ALLOW
        self.rules: Dict[str, ACLRule] = {}  # peer_id -> ACLRule
        self.blocked_peers: Set[str] = set()  # Set of blocked peer IDs

    async def init(self):
        """Initialize SQLite database for ACL"""
        import aiosqlite
        self._db = await aiosqlite.connect(self.db_path)
        self._db.row_factory = aiosqlite.Row

        # Create tables
        await self._db.execute("""
            CREATE TABLE IF NOT EXISTS acl_config (
                key TEXT PRIMARY KEY,
                value TEXT NOT NULL
            )
        """)

        await self._db.execute("""
            CREATE TABLE IF NOT EXISTS acl_rules (
                peer_id TEXT PRIMARY KEY,
                policy TEXT NOT NULL,
                allowed_ips TEXT,
                blocked_ips TEXT,
                created_at REAL
            )
        """)

        await self._db.execute("""
            CREATE TABLE IF NOT EXISTS blocked_peers (
                peer_id TEXT PRIMARY KEY,
                blocked_at REAL
            )
        """)

        await self._db.commit()

        # Load configuration
        async with self._db.execute("SELECT * FROM acl_config") as cursor:
            async for row in cursor:
                if row['key'] == 'default_policy':
                    self.default_policy = Policy(row['value'])

        # Load rules
        async with self._db.execute("SELECT * FROM acl_rules") as cursor:
            async for row in cursor:
                self.rules[row['peer_id']] = ACLRule(
                    peer_id=row['peer_id'],
                    policy=Policy(row['policy']),
                    allowed_ips=json.loads(row['allowed_ips'] or '[]'),
                    blocked_ips=json.loads(row['blocked_ips'] or '[]'),
                    created_at=row['created_at'],
                )

        # Load blocked peers
        async with self._db.execute("SELECT * FROM blocked_peers") as cursor:
            async for row in cursor:
                self.blocked_peers.add(row['peer_id'])

        logger.info(f"ACL store initialized with {len(self.rules)} rules and {len(self.blocked_peers)} blocked peers")

    async def set_default_policy(self, policy: Policy) -> bool:
        """Set default policy for new peers"""
        self.default_policy = policy
        await self._db.execute(
            "INSERT OR REPLACE INTO acl_config VALUES (?, ?)",
            ("default_policy", policy.value)
        )
        await self._db.commit()
        logger.info(f"Default ACL policy set to: {policy.value}")
        return True

    def get_default_policy(self) -> Policy:
        """Get default policy"""
        return self.default_policy

    async def add_rule(
        self,
        peer_id: str,
        policy: Policy,
        allowed_ips: Optional[List[str]] = None,
        blocked_ips: Optional[List[str]] = None,
    ) -> ACLRule:
        """Add or update ACL rule for a peer"""
        rule = ACLRule(
            peer_id=peer_id,
            policy=policy,
            allowed_ips=allowed_ips or [],
            blocked_ips=blocked_ips or [],
        )
        self.rules[peer_id] = rule

        # Persist
        await self._db.execute(
            """INSERT OR REPLACE INTO acl_rules
               (peer_id, policy, allowed_ips, blocked_ips, created_at)
               VALUES (?, ?, ?, ?, ?)""",
            (
                peer_id,
                policy.value,
                json.dumps(rule.allowed_ips),
                json.dumps(rule.blocked_ips),
                rule.created_at,
            )
        )
        await self._db.commit()

        logger.info(f"ACL rule added for {peer_id}: {policy.value}")
        return rule

    async def remove_rule(self, peer_id: str) -> bool:
        """Remove ACL rule for a peer"""
        if peer_id in self.rules:
            del self.rules[peer_id]
            await self._db.execute("DELETE FROM acl_rules WHERE peer_id = ?", (peer_id,))
            await self._db.commit()
            logger.info(f"ACL rule removed for {peer_id}")
            return True
        return False

    def get_rule(self, peer_id: str) -> Optional[ACLRule]:
        """Get ACL rule for a peer"""
        return self.rules.get(peer_id)

    def get_all_rules(self) -> List[ACLRule]:
        """Get all ACL rules"""
        return list(self.rules.values())

    async def block_peer(self, peer_id: str) -> bool:
        """Block a peer from connecting"""
        if peer_id not in self.blocked_peers:
            self.blocked_peers.add(peer_id)
            await self._db.execute(
                "INSERT OR REPLACE INTO blocked_peers VALUES (?, ?)",
                (peer_id, datetime.now().timestamp())
            )
            await self._db.commit()
            logger.info(f"Peer blocked: {peer_id}")
            return True
        return False

    async def unblock_peer(self, peer_id: str) -> bool:
        """Unblock a peer"""
        if peer_id in self.blocked_peers:
            self.blocked_peers.remove(peer_id)
            await self._db.execute("DELETE FROM blocked_peers WHERE peer_id = ?", (peer_id,))
            await self._db.commit()
            logger.info(f"Peer unblocked: {peer_id}")
            return True
        return False

    def is_blocked(self, peer_id: str) -> bool:
        """Check if a peer is blocked"""
        return peer_id in self.blocked_peers

    def get_blocked_peers(self) -> Set[str]:
        """Get all blocked peers"""
        return self.blocked_peers.copy()

    def check_access(self, peer_id: str, target_ip: str) -> tuple[bool, str]:
        """
        Check if peer can access target IP

        Returns: (allowed, reason)
        """
        import ipaddress

        # Check if blocked
        if self.is_blocked(peer_id):
            return False, "peer_blocked"

        # Get peer rule or use default
        rule = self.get_rule(peer_id)
        effective_policy = rule.policy if rule else self.default_policy

        # Check allowed IPs
        if rule and rule.allowed_ips:
            # Check if target is in allowed list
            try:
                target = ipaddress.ip_address(target_ip)
                for cidr in rule.allowed_ips:
                    if target in ipaddress.ip_network(cidr, strict=False):
                        return True, "allowed_by_rule"
                # If policy is allow but IP not in allowed list, deny
                return False, "ip_not_allowed"
            except ValueError:
                return False, "invalid_ip"
        elif rule and rule.blocked_ips:
            # Check if target is in blocked list
            try:
                target = ipaddress.ip_address(target_ip)
                for cidr in rule.blocked_ips:
                    if target in ipaddress.ip_network(cidr, strict=False):
                        return False, "ip_blocked"
                return True, "not_blocked"
            except ValueError:
                return False, "invalid_ip"

        # No specific rule, use default policy
        return effective_policy == Policy.ALLOW, "default_policy"

    async def close(self):
        """Close database connection"""
        if self._db:
            await self._db.close()


# Singleton instance
acl_store = ACLStore()
