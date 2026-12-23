#!/usr/bin/env python3
"""测试删除会话API"""
import asyncio
import sys

# 添加项目路径
sys.path.insert(0, '/Users/akd/Documents/GitHub/python/assistant/backend')

from app.services.user import get_store


async def test_delete_methods():
    """测试store层的删除方法是否存在"""
    store = get_store()

    # 检查方法是否存在
    has_delete = hasattr(store, 'delete_chat_session')
    has_batch_delete = hasattr(store, 'delete_chat_sessions_batch')

    print(f"✓ delete_chat_session method exists: {has_delete}")
    print(f"✓ delete_chat_sessions_batch method exists: {has_batch_delete}")

    if has_delete:
        print(f"  Signature: {store.delete_chat_session.__doc__}")

    if has_batch_delete:
        print(f"  Signature: {store.delete_chat_sessions_batch.__doc__}")

    return has_delete and has_batch_delete


if __name__ == "__main__":
    try:
        result = asyncio.run(test_delete_methods())
        if result:
            print("\n✅ All delete methods are properly defined!")
        else:
            print("\n❌ Some delete methods are missing!")
            sys.exit(1)
    except Exception as e:
        print(f"\n❌ Error: {e}")
        import traceback
        traceback.print_exc()
        sys.exit(1)
