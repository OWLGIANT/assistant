from fastapi.testclient import TestClient


def test_chat_db_query(client: TestClient) -> None:
    response = client.get("/api/v1/chat")

    assert response.status_code == 200
    assert response.json() == [{"id": 1, "message": "hello"}]
