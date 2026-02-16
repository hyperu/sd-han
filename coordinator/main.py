#!/usr/bin/env python3
"""
SD-LAN Coordinator Server

A Python FastAPI server for coordinating SD-LAN nodes.
Handles node registration, peer discovery, and NAT traversal assistance.
"""

import asyncio
import json
import logging
import os
import time
from contextlib import asynccontextmanager
from dataclasses import dataclass, field
from datetime import datetime
from typing import Dict, Optional, Set

import aiosqlite
import yaml
from fastapi import FastAPI, HTTPException, WebSocket, WebSocketDisconnect
from fastapi.middleware.cors import CORSMiddleware
from pydantic import BaseModel, Field

# =============================================
# Configuration
# =============================================

@dataclass
class CoordinatorConfig:
    """Coordinator configuration"""
    host: str = "0.0.0.0"
    port: int = 51821
    subnet_network: str = "10.10.170.0/24"
    max_connections: int = 1000

    # NAT timeouts
    full_cone_timeout: int = 300
    restricted_timeout: int = 60
    symmetric_timeout: int = 30

    # Relay settings
    relay_enabled: bool = True
    relay_port: int = 51822

    @classmethod
    def from_file(cls, path: str) -> "CoordinatorConfig":
        """Load config from YAML file"""
        try:
            with open(path, 'r') as f:
                data = yaml.safe_load(f)
            return cls(
                host=data.get('server', {}).get('host', '0.0.0.0'),
                port=data.get('server', {}).get('port', 51821),
                subnet_network=data.get('subnet', {}).get('network', '10.10.170.0/24'),
                max_connections=data.get('server', {}).get('max_connections', 1000),
                full_cone_timeout=data.get('nat', {}).get('full_cone_timeout', 300),
                restricted_timeout=data.get('nat', {}).get('restricted_timeout', 60),
                symmetric_timeout=data.get('nat', {}).get('symmetric_timeout', 30),
                relay_enabled=data.get('relay', {}).get('enabled', True),
                relay_port=data.get('relay', {}).get('port', 51822),
            )
        except FileNotFoundError:
            return cls()
        except Exception as e:
            logging.warning(f"Failed to load config: {e}")
            return cls()


# =============================================
# Data Models
# =============================================

class Node(BaseModel):
    """Registered node information"""
    node_id: str
    public_key: str
    alias_ip: str
    listen_port: int = 51820
    region: Optional[str] = None
    nat_type: str = "unknown"
    last_seen: float = Field(default_factory=time.time)
    connected_at: float = Field(default_factory=time.time)


class PeerInfo(BaseModel):
    """Peer information for node list"""
    node_id: str
    public_key: str
    alias_ip: str
    listen_port: int
    region: Optional[str] = None
    nat_type: str
    reachable: bool
    last_seen: float


class PeerListResponse(BaseModel):
    """Response containing list of peers"""
    type: str = "peer_list"
    peers: list[PeerInfo]


class RegisterRequest(BaseModel):
    """Node registration request"""
    node_id: str
    public_key: str
    alias_ip: str
    listen_port: int = 51820
    region: Optional[str] = None


class RegisterResponse(BaseModel):
    """Registration response"""
    status: str
    node_id: str
    alias_ip: str
    peers: list[PeerInfo] = []


class IPAllocationRequest(BaseModel):
    """IP allocation request"""
    node_id: str
    preferred_ip: Optional[str] = None


class IPAllocationResponse(BaseModel):
    """IP allocation response"""
    success: bool
    ip: Optional[str] = None
    message: str


# =============================================
# Database
# =============================================

@dataclass
class NodeStore:
    """In-memory node storage with SQLite persistence"""
    nodes: Dict[str, Node] = field(default_factory=dict)
    websockets: Dict[str, WebSocket] = field(default_factory=dict)
    db_path: str = "/data/sd-lan.db"
    _db: Optional[aiosqlite.Connection] = None

    async def init(self):
        """Initialize SQLite database"""
        self._db = await aiosqlite.connect(self.db_path)
        self._db.row_factory = aiosqlite.Row

        # Create tables
        await self._db.execute("""
            CREATE TABLE IF NOT EXISTS nodes (
                node_id TEXT PRIMARY KEY,
                public_key TEXT NOT NULL,
                alias_ip TEXT NOT NULL,
                listen_port INTEGER,
                region TEXT,
                nat_type TEXT DEFAULT 'unknown',
                last_seen REAL,
                connected_at REAL
            )
        """)

        await self._db.execute("""
            CREATE TABLE IF NOT EXISTS ip_allocations (
                ip TEXT PRIMARY KEY,
                node_id TEXT NOT NULL,
                allocated_at REAL
            )
        """)

        await self._db.commit()

        # Load existing nodes
        async with self._db.execute("SELECT * FROM nodes") as cursor:
            async for row in cursor:
                self.nodes[row['node_id']] = Node(
                    node_id=row['node_id'],
                    public_key=row['public_key'],
                    alias_ip=row['alias_ip'],
                    listen_port=row['listen_port'],
                    region=row['region'],
                    nat_type=row['nat_type'],
                    last_seen=row['last_seen'],
                    connected_at=row['connected_at'],
                )

    async def register(self, node: Node) -> Node:
        """Register or update a node"""
        self.nodes[node.node_id] = node

        # Persist to SQLite
        await self._db.execute("""
            INSERT OR REPLACE INTO nodes
            (node_id, public_key, alias_ip, listen_port, region, nat_type, last_seen, connected_at)
            VALUES (?, ?, ?, ?, ?, ?, ?, ?)
        """, (
            node.node_id, node.public_key, node.alias_ip,
            node.listen_port, node.region, node.nat_type,
            node.last_seen, node.connected_at
        ))
        await self._db.commit()

        return node

    async def unregister(self, node_id: str):
        """Unregister a node"""
        if node_id in self.nodes:
            del self.nodes[node_id]
            await self._db.execute("DELETE FROM nodes WHERE node_id = ?", (node_id,))
            await self._db.commit()

    def get_all(self) -> list[Node]:
        """Get all registered nodes"""
        return list(self.nodes.values())

    def get(self, node_id: str) -> Optional[Node]:
        """Get a specific node"""
        return self.nodes.get(node_id)

    def get_peers(self, exclude_node_id: str) -> list[PeerInfo]:
        """Get peer list for a node (excludes itself)"""
        peers = []
        for node_id, node in self.nodes.items():
            if node_id != exclude_node_id:
                peers.append(PeerInfo(
                    node_id=node.node_id,
                    public_key=node.public_key,
                    alias_ip=node.alias_ip,
                    listen_port=node.listen_port,
                    region=node.region,
                    nat_type=node.nat_type,
                    reachable=node.last_seen > time.time() - 60,  # Active in last minute
                    last_seen=node.last_seen,
                ))
        return peers

    async def broadcast(self, message: dict, exclude: Set[str] = None):
        """Broadcast message to all connected WebSocket clients"""
        exclude = exclude or set()
        disconnected = []

        for node_id, ws in self.websockets.items():
            if node_id not in exclude:
                try:
                    await ws.send_json(message)
                except Exception:
                    disconnected.append(node_id)

        # Clean up disconnected clients
        for node_id in disconnected:
            del self.websockets[node_id]

    async def close(self):
        """Close database connection"""
        if self._db:
            await self._db.close()


# =============================================
# Coordinator Application
# =============================================

# Load config first
config_path = os.environ.get("SD_LAN_CONFIG", "/etc/sd-lan/config.yaml")
config = CoordinatorConfig.from_file(config_path)

# Global state - use config for db_path
node_store = NodeStore(db_path=os.environ.get("SD_LAN_DB_PATH", "/tmp/sd-lan.db"))

# Configure logging
logging.basicConfig(
    level=logging.INFO,
    format='%(asctime)s - %(name)s - %(levelname)s - %(message)s'
)
logger = logging.getLogger("coordinator")


@asynccontextmanager
async def lifespan(app: FastAPI):
    """Application lifespan manager"""
    # Startup
    logger.info("Starting SD-LAN Coordinator...")
    await node_store.init()
    logger.info(f"Database initialized at {node_store.db_path}")
    logger.info(f"Subnet: {config.subnet_network}")

    yield

    # Shutdown
    logger.info("Shutting down coordinator...")
    await node_store.close()
    logger.info("Coordinator stopped")


app = FastAPI(
    title="SD-LAN Coordinator",
    description="SD-LAN Node Coordination Server",
    version="1.0.0",
    lifespan=lifespan,
)

# CORS middleware
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)


# =============================================
# REST API Endpoints
# =============================================

@app.get("/health")
async def health_check():
    """Health check endpoint"""
    return {"status": "ok", "timestamp": time.time()}


@app.get("/api/v1/info")
async def get_info():
    """Get coordinator info"""
    return {
        "subnet": config.subnet_network,
        "node_count": len(node_store.get_all()),
        "max_nodes": 253,  # TODO: Calculate from CIDR
    }


@app.post("/api/v1/nodes/register", response_model=RegisterResponse)
async def register_node(request: RegisterRequest):
    """Register a new node"""
    # Check if node already registered
    existing = node_store.get(request.node_id)
    if existing and existing.public_key != request.public_key:
        raise HTTPException(
            status_code=409,
            detail="Node ID already registered with different key"
        )

    # Create or update node
    node = Node(
        node_id=request.node_id,
        public_key=request.public_key,
        alias_ip=request.alias_ip,
        listen_port=request.listen_port,
        region=request.region,
        last_seen=time.time(),
    )

    await node_store.register(node)

    # Get peer list
    peers = node_store.get_peers(request.node_id)

    # Notify other nodes
    await node_store.broadcast(
        {"type": "node_joined", "node_id": request.node_id},
        exclude={request.node_id}
    )

    logger.info(f"Node registered: {request.node_id} ({request.alias_ip})")

    return RegisterResponse(
        status="ok",
        node_id=request.node_id,
        alias_ip=request.alias_ip,
        peers=peers,
    )


@app.delete("/api/v1/nodes/{node_id}")
async def unregister_node(node_id: str):
    """Unregister a node"""
    node = node_store.get(node_id)
    if not node:
        raise HTTPException(status_code=404, detail="Node not found")

    await node_store.unregister(node_id)

    # Notify other nodes
    await node_store.broadcast(
        {"type": "node_left", "node_id": node_id}
    )

    logger.info(f"Node unregistered: {node_id}")

    return {"status": "ok", "node_id": node_id}


@app.get("/api/v1/nodes")
async def list_nodes():
    """List all registered nodes"""
    nodes = node_store.get_all()
    return {
        "nodes": [
            {
                "node_id": n.node_id,
                "alias_ip": n.alias_ip,
                "nat_type": n.nat_type,
                "last_seen": n.last_seen,
            }
            for n in nodes
        ]
    }


@app.get("/api/v1/nodes/{node_id}")
async def get_node(node_id: str):
    """Get a specific node's info"""
    node = node_store.get(node_id)
    if not node:
        raise HTTPException(status_code=404, detail="Node not found")

    return {
        "node_id": node.node_id,
        "public_key": node.public_key[:32] + "...",  # Truncated
        "alias_ip": node.alias_ip,
        "listen_port": node.listen_port,
        "region": node.region,
        "nat_type": node.nat_type,
        "last_seen": node.last_seen,
    }


@app.post("/api/v1/nodes/{node_id}/heartbeat")
async def node_heartbeat(node_id: str):
    """Update node's last_seen timestamp"""
    node = node_store.get(node_id)
    if not node:
        raise HTTPException(status_code=404, detail="Node not found")

    node.last_seen = time.time()
    await node_store.register(node)  # Persist

    return {"status": "ok"}


# =============================================
# IPAM API
# =============================================

@app.get("/api/v1/ipam/subnet")
async def get_subnet_info():
    """Get subnet configuration"""
    # TODO: Parse CIDR and calculate
    return {
        "subnet": config.subnet_network,
        "cidr": 24,
        "total_addresses": 256,
        "available_addresses": 253,
        "allocated_count": len(node_store.get_all()),
    }


@app.post("/api/v1/ipam/allocate", response_model=IPAllocationResponse)
async def allocate_ip(request: IPAllocationRequest):
    """Allocate an IP address"""
    # Check if node already has an IP
    for node in node_store.get_all():
        if node.node_id == request.node_id:
            return IPAllocationResponse(
                success=True,
                ip=node.alias_ip,
                message=f"Node already has IP: {node.alias_ip}"
            )

    # TODO: Implement proper IP allocation
    # For now, just use the provided IP
    if request.preferred_ip:
        return IPAllocationResponse(
            success=True,
            ip=request.preferred_ip,
            message=f"Allocated: {request.preferred_ip}"
        )

    raise HTTPException(status_code=400, detail="preferred_ip required")


@app.post("/api/v1/ipam/release/{node_id}")
async def release_ip(node_id: str):
    """Release a node's IP address"""
    node = node_store.get(node_id)
    if not node:
        raise HTTPException(status_code=404, detail="Node not found")

    # TODO: Implement proper IP release
    return {"status": "ok", "message": f"Released IP for {node_id}"}


# =============================================
# WebSocket Endpoint
# =============================================

@app.websocket("/ws/{node_id}")
async def websocket_endpoint(websocket: WebSocket, node_id: str):
    """WebSocket endpoint for real-time updates"""
    await websocket.accept()

    # Verify node is registered
    node = node_store.get(node_id)
    if not node:
        await websocket.close(code=4004, reason="Node not registered")
        return

    # Register WebSocket
    node_store.websockets[node_id] = websocket
    logger.info(f"WebSocket connected: {node_id}")

    try:
        # Send initial peer list
        peers = node_store.get_peers(node_id)
        await websocket.send_json(PeerListResponse(
            type="peer_list",
            peers=peers,
        ))

        # Keep connection alive
        while True:
            try:
                data = await asyncio.wait_for(websocket.receive_text(), timeout=60)
                message = json.loads(data)

                if message.get("type") == "heartbeat":
                    node.last_seen = time.time()
                    await node_store.register(node)

            except asyncio.TimeoutError:
                # Send keepalive
                await websocket.send_json({"type": "ping"})

    except WebSocketDisconnect:
        logger.info(f"WebSocket disconnected: {node_id}")
        if node_id in node_store.websockets:
            del node_store.websockets[node_id]


# =============================================
# Main Entry Point
# =============================================

if __name__ == "__main__":
    import uvicorn

    # Load config
    config_path = os.environ.get("SD_LAN_CONFIG", "/etc/sd-lan/config.yaml")
    config = CoordinatorConfig.from_file(config_path)

    logger.info(f"Starting coordinator on {config.host}:{config.port}")

    uvicorn.run(
        app,
        host=config.host,
        port=config.port,
        log_level="info",
    )
