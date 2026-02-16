#!/usr/bin/env python3
"""
Integration tests for SD-LAN Coordinator

Tests the coordinator API endpoints and WebSocket functionality.
"""

import asyncio
import json
import pytest
import sys
import time
from fastapi.testclient import TestClient
from httpx import AsyncClient

# Add parent directory to path
sys.path.insert(0, '/opt/work/work/ai/go/KataGo/sd-lan/coordinator')

from main import app, NodeStore

# Test fixtures
@pytest.fixture
def test_client():
    return TestClient(app)

@pytest.fixture
def sample_node():
    return {
        "node_id": "test-node-1",
        "public_key": "YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXoxMjM0NTY=",
        "alias_ip": "10.10.170.1",
        "listen_port": 51820,
        "region": "us-east"
    }

@pytest.fixture
def sample_node_2():
    return {
        "node_id": "test-node-2",
        "public_key": "cXJzdHV2d3h5ejEyMzQ1Njc4OTA=",
        "alias_ip": "10.10.170.2",
        "listen_port": 51820,
        "region": "us-west"
    }


class TestHealthEndpoint:
    """Test health check endpoint"""

    def test_health_check(self, test_client):
        """Test that health endpoint returns ok status"""
        response = test_client.get("/health")
        assert response.status_code == 200
        data = response.json()
        assert data["status"] == "ok"
        assert "timestamp" in data


class TestNodeRegistration:
    """Test node registration endpoints"""

    def test_register_node(self, test_client, sample_node):
        """Test registering a new node"""
        response = test_client.post("/api/v1/nodes/register", json=sample_node)
        assert response.status_code == 200
        data = response.json()
        assert data["status"] == "ok"
        assert data["node_id"] == sample_node["node_id"]
        assert data["alias_ip"] == sample_node["alias_ip"]

    def test_register_duplicate_node(self, test_client, sample_node):
        """Test registering same node twice updates it"""
        # First registration
        test_client.post("/api/v1/nodes/register", json=sample_node)

        # Second registration (update)
        response = test_client.post("/api/v1/nodes/register", json=sample_node)
        assert response.status_code == 200
        data = response.json()
        assert data["status"] == "ok"

    def test_list_nodes(self, test_client, sample_node, sample_node_2):
        """Test listing all nodes"""
        # Register some nodes
        test_client.post("/api/v1/nodes/register", json=sample_node)
        test_client.post("/api/v1/nodes/register", json=sample_node_2)

        response = test_client.get("/api/v1/nodes")
        assert response.status_code == 200
        data = response.json()
        assert "nodes" in data
        assert len(data["nodes"]) >= 2

    def test_get_specific_node(self, test_client, sample_node):
        """Test getting a specific node"""
        test_client.post("/api/v1/nodes/register", json=sample_node)

        response = test_client.get(f"/api/v1/nodes/{sample_node['node_id']}")
        assert response.status_code == 200
        data = response.json()
        assert data["node_id"] == sample_node["node_id"]

    def test_get_nonexistent_node(self, test_client):
        """Test getting a node that doesn't exist"""
        response = test_client.get("/api/v1/nodes/nonexistent")
        assert response.status_code == 404

    def test_unregister_node(self, test_client, sample_node):
        """Test unregistering a node"""
        test_client.post("/api/v1/nodes/register", json=sample_node)

        response = test_client.delete(f"/api/v1/nodes/{sample_node['node_id']}")
        assert response.status_code == 200

        # Verify node is gone
        response = test_client.get(f"/api/v1/nodes/{sample_node['node_id']}")
        assert response.status_code == 404


class TestHeartbeat:
    """Test heartbeat functionality"""

    def test_heartbeat(self, test_client, sample_node):
        """Test sending heartbeat for a node"""
        test_client.post("/api/v1/nodes/register", json=sample_node)

        response = test_client.post(
            f"/api/v1/nodes/{sample_node['node_id']}/heartbeat"
        )
        assert response.status_code == 200
        data = response.json()
        assert data["status"] == "ok"


class TestIPAM:
    """Test IP Address Management endpoints"""

    def test_subnet_info(self, test_client):
        """Test getting subnet information"""
        response = test_client.get("/api/v1/ipam/subnet")
        assert response.status_code == 200
        data = response.json()
        assert "subnet" in data
        assert "total_addresses" in data
        assert "available_addresses" in data

    def test_allocate_ip(self, test_client):
        """Test IP allocation"""
        request = {
            "node_id": "ip-test-node",
            "preferred_ip": "10.10.170.100"
        }
        response = test_client.post("/api/v1/ipam/allocate", json=request)
        assert response.status_code == 200
        data = response.json()
        assert data["success"] == True


class TestInfoEndpoint:
    """Test info endpoint"""

    def test_info(self, test_client):
        """Test getting coordinator info"""
        response = test_client.get("/api/v1/info")
        assert response.status_code == 200
        data = response.json()
        assert "subnet" in data
        assert "node_count" in data


class TestWebSocket:
    """Test WebSocket functionality"""

    def test_websocket_connection(self, test_client, sample_node):
        """Test WebSocket connection and peer list"""
        # Register a node first
        test_client.post("/api/v1/nodes/register", json=sample_node)

        with test_client.websocket_connect(f"/ws/{sample_node['node_id']}") as ws:
            # Should receive peer list
            data = ws.receive_json()
            assert data["type"] == "peer_list"

    def test_websocket_heartbeat(self, test_client, sample_node):
        """Test WebSocket heartbeat"""
        test_client.post("/api/v1/nodes/register", json=sample_node)

        with test_client.websocket_connect(f"/ws/{sample_node['node_id']}") as ws:
            # Send heartbeat
            ws.send_json({"type": "heartbeat"})
            # Should receive pong/keepalive
            data = ws.receive_json()
            assert data["type"] == "ping"


# Performance tests
class TestPerformance:
    """Test coordinator performance"""

    def test_multiple_registrations(self, test_client):
        """Test registering many nodes quickly"""
        start = time.time()

        for i in range(100):
            node = {
                "node_id": f"perf-node-{i}",
                "public_key": f"key{i}==" * 8,
                "alias_ip": f"10.10.170.{i+10}",
                "listen_port": 51820
            }
            response = test_client.post("/api/v1/nodes/register", json=node)
            assert response.status_code == 200

        elapsed = time.time() - start
        print(f"\n100 node registrations took {elapsed:.2f}s")
        # Should complete in reasonable time (< 10s)
        assert elapsed < 10


if __name__ == "__main__":
    pytest.main([__file__, "-v"])
