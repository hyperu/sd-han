#!/usr/bin/env python3
"""
Integration tests for SD-HAN Coordinator (Flask version)

Tests the coordinator API endpoints.
"""

import json
import os
import pytest
import sys
import time

# Add coordinator directory to path
sys.path.insert(0, '/opt/work/work/ai/go/KataGo/sd-han/coordinator')

# Set test environment
os.environ['SD-HAN_DB_PATH'] = ':memory:'
os.environ['SD-HAN_ACL_DB_PATH'] = ':memory:'

from main import app, node_store, ensure_initialized


# Test fixtures
@pytest.fixture
def test_client():
    """Create Flask test client"""
    app.config['TESTING'] = True
    with app.test_client() as client:
        # Initialize database
        ensure_initialized()
        yield client


_node_counter = 0

@pytest.fixture
def sample_node():
    global _node_counter
    _node_counter += 1
    # Use valid WireGuard base64 keys (exactly 44 chars = 32 bytes base64 encoded)
    return {
        "node_id": f"test-node-{_node_counter}",
        "public_key": "YWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWE=",
        "alias_ip": "10.10.170.1",
        "listen_port": 51820,
        "region": "us-east"
    }


@pytest.fixture
def sample_node_2():
    global _node_counter
    _node_counter += 1
    # Use different valid WireGuard key (exactly 44 chars)
    return {
        "node_id": f"test-node-{_node_counter}",
        "public_key": "YmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmI=",
        "alias_ip": "10.10.170.2",
        "listen_port": 51820,
        "region": "us-west"
    }


@pytest.fixture(autouse=True)
def cleanup_between_tests():
    """Clean up node store between tests"""
    yield
    # Clear in-memory store after each test
    node_store.nodes.clear()


class TestHealthEndpoint:
    """Test health check endpoint"""

    def test_health_check(self, test_client):
        """Test that health endpoint returns ok status"""
        response = test_client.get("/health")
        assert response.status_code == 200
        data = response.get_json()
        assert data["status"] == "ok"
        assert "timestamp" in data


class TestNodeRegistration:
    """Test node registration endpoints"""

    def test_register_node(self, test_client, sample_node):
        """Test registering a new node"""
        response = test_client.post(
            "/api/v1/nodes/register",
            json=sample_node,
            content_type="application/json"
        )
        assert response.status_code == 200
        data = response.get_json()
        assert data["status"] == "ok"
        assert data["node_id"] == sample_node["node_id"]
        assert data["alias_ip"] == sample_node["alias_ip"]

    def test_register_duplicate_node(self, test_client, sample_node):
        """Test registering same node twice updates it"""
        # First registration
        test_client.post(
            "/api/v1/nodes/register",
            json=sample_node,
            content_type="application/json"
        )

        # Second registration (update)
        response = test_client.post(
            "/api/v1/nodes/register",
            json=sample_node,
            content_type="application/json"
        )
        assert response.status_code == 200
        data = response.get_json()
        assert data["status"] == "ok"

    def test_list_nodes(self, test_client, sample_node, sample_node_2):
        """Test listing all nodes"""
        # Register nodes with unique values and valid WireGuard keys (44 chars)
        node1 = {
            "node_id": "list-node-1",
            "public_key": "YWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWE=",
            "alias_ip": "10.10.170.20",
            "listen_port": 51820
        }
        node2 = {
            "node_id": "list-node-2",
            "public_key": "YmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmI=",
            "alias_ip": "10.10.170.21",
            "listen_port": 51820
        }

        r1 = test_client.post(
            "/api/v1/nodes/register",
            json=node1,
            content_type="application/json"
        )
        r2 = test_client.post(
            "/api/v1/nodes/register",
            json=node2,
            content_type="application/json"
        )

        response = test_client.get("/api/v1/nodes")
        assert response.status_code == 200
        data = response.get_json()
        assert "nodes" in data
        assert len(data["nodes"]) >= 2

    def test_get_specific_node(self, test_client, sample_node):
        """Test getting a specific node"""
        test_client.post(
            "/api/v1/nodes/register",
            json=sample_node,
            content_type="application/json"
        )

        response = test_client.get(f"/api/v1/nodes/{sample_node['node_id']}")
        assert response.status_code == 200
        data = response.get_json()
        assert data["node_id"] == sample_node["node_id"]

    def test_get_nonexistent_node(self, test_client):
        """Test getting a node that doesn't exist"""
        response = test_client.get("/api/v1/nodes/nonexistent")
        assert response.status_code == 404

    def test_unregister_node(self, test_client, sample_node):
        """Test unregistering a node"""
        test_client.post(
            "/api/v1/nodes/register",
            json=sample_node,
            content_type="application/json"
        )

        response = test_client.delete(f"/api/v1/nodes/{sample_node['node_id']}")
        assert response.status_code == 200

        # Verify node is gone
        response = test_client.get(f"/api/v1/nodes/{sample_node['node_id']}")
        assert response.status_code == 404


class TestHeartbeat:
    """Test heartbeat functionality"""

    def test_heartbeat(self, test_client, sample_node):
        """Test sending heartbeat for a node"""
        test_client.post(
            "/api/v1/nodes/register",
            json=sample_node,
            content_type="application/json"
        )

        response = test_client.post(
            f"/api/v1/nodes/{sample_node['node_id']}/heartbeat",
            content_type="application/json"
        )
        assert response.status_code == 200
        data = response.get_json()
        assert data["status"] == "ok"


class TestIPAM:
    """Test IP Address Management endpoints"""

    def test_subnet_info(self, test_client):
        """Test getting subnet information"""
        response = test_client.get("/api/v1/ipam/subnet")
        assert response.status_code == 200
        data = response.get_json()
        assert "subnet" in data
        assert "total_addresses" in data
        assert "available_addresses" in data

    def test_allocate_ip(self, test_client):
        """Test IP allocation"""
        request = {
            "node_id": "ip-test-node",
            "preferred_ip": "10.10.170.100"
        }
        response = test_client.post(
            "/api/v1/ipam/allocate",
            json=request,
            content_type="application/json"
        )
        assert response.status_code == 200
        data = response.get_json()
        assert data["success"] == True


class TestInfoEndpoint:
    """Test info endpoint"""

    def test_info(self, test_client):
        """Test getting coordinator info"""
        response = test_client.get("/api/v1/info")
        assert response.status_code == 200
        data = response.get_json()
        assert "subnet" in data
        assert "node_count" in data


class TestNATDetection:
    """Test NAT detection endpoints"""

    def test_detect_nat(self, test_client, sample_node):
        """Test NAT type detection"""
        # Register node first
        test_client.post(
            "/api/v1/nodes/register",
            json=sample_node,
            content_type="application/json"
        )

        # Detect NAT
        request = {
            "node_id": sample_node["node_id"],
            "mapped_ip": "203.0.113.1",
            "mapped_port": 12345,
            "source_ip": "192.168.1.100",
            "source_port": 54321
        }
        response = test_client.post(
            "/api/v1/nodes/detect-nat",
            json=request,
            content_type="application/json"
        )
        assert response.status_code == 200
        data = response.get_json()
        assert "nat_type" in data

    def test_get_nat_type(self, test_client, sample_node):
        """Test getting node's NAT type"""
        # Register node
        test_client.post(
            "/api/v1/nodes/register",
            json=sample_node,
            content_type="application/json"
        )

        response = test_client.get(f"/api/v1/nodes/{sample_node['node_id']}/nat-type")
        assert response.status_code == 200
        data = response.get_json()
        assert "nat_type" in data


class TestACL:
    """Test ACL endpoints"""

    def test_get_default_policy(self, test_client):
        """Test getting default ACL policy"""
        response = test_client.get("/api/v1/acl/default")
        assert response.status_code == 200
        data = response.get_json()
        assert "default_policy" in data

    def test_set_default_policy(self, test_client):
        """Test setting default ACL policy"""
        request = {"policy": "deny"}
        response = test_client.put(
            "/api/v1/acl/default",
            json=request,
            content_type="application/json"
        )
        assert response.status_code == 200
        data = response.get_json()
        assert data["default_policy"] == "deny"

    def test_add_acl_rule(self, test_client):
        """Test adding ACL rule"""
        request = {
            "peer_id": "test-peer",
            "policy": "allow",
            "allowed_ips": ["10.10.170.0/24"]
        }
        response = test_client.post(
            "/api/v1/acl/rules",
            json=request,
            content_type="application/json"
        )
        assert response.status_code == 200
        data = response.get_json()
        assert data["status"] == "ok"

    def test_list_acl_rules(self, test_client):
        """Test listing ACL rules"""
        response = test_client.get("/api/v1/acl/rules")
        assert response.status_code == 200
        data = response.get_json()
        assert "rules" in data
        assert "count" in data


# Performance tests
class TestPerformance:
    """Test coordinator performance"""

    def test_multiple_registrations(self, test_client):
        """Test registering many nodes quickly"""
        start = time.time()

        # Use valid WireGuard base64 keys (44 chars)
        # WireGuard keys are 32 bytes, base64 encoded = 44 chars
        base_key = "YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXoxMjM0NTY="

        for i in range(100):
            # Generate unique but valid base64 key for each node
            # Replace middle chars to make unique keys
            key_list = list(base_key)
            key_list[20 + (i % 10)] = chr(ord('a') + (i % 26))
            key_prefix = ''.join(key_list)
            node = {
                "node_id": f"perf-node-{i}",
                "public_key": key_prefix,
                "alias_ip": f"10.10.170.{i+10}",
                "listen_port": 51820
            }
            response = test_client.post(
                "/api/v1/nodes/register",
                json=node,
                content_type="application/json"
            )
            assert response.status_code == 200

        elapsed = time.time() - start
        print(f"\n100 node registrations took {elapsed:.2f}s")
        # Should complete in reasonable time (< 10s)
        assert elapsed < 10


if __name__ == "__main__":
    pytest.main([__file__, "-v"])
