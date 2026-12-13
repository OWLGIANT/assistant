"""store 共用底座:模型基类、可移植主键类型、UTC 时间、会话工厂声明。

类型刻意可移植(sqlite 开发态 ↔ Postgres 生产共用一套):
- JSON 而非 JSONB(SQLAlchemy 在 PG 上渲染原生 JSON,够用;.docs/plan/ai_agent/plan/02-architecture.md §5 的 JSONB 为语义描述)
- BigInteger 自增主键(两端皆可)

通俗解释:ORM(Object-Relational Mapping)= 用 Python 类来描述数据库表,
一个类 = 一张表、一个属性 = 一列,读写数据就像操作对象,不用手写 SQL。
七张表按域分文件(一表一文件:模型 + 该表 SQL 同文件),本文件只放
所有表都要用的公共件。
"""

from datetime import (  # 标准库:UTC 时间——各表时间字段默认值(带时区,避免 sqlite/PG 时区歧义)
    datetime,
    timezone,
)

from sqlalchemy import BigInteger, Integer  # 外部(SQLAlchemy):列类型——构造可移植自增主键用
from sqlalchemy.ext.asyncio import (
    async_sessionmaker,  # 外部(SQLAlchemy 异步扩展):异步会话工厂(类型标注)
)
from sqlalchemy.orm import DeclarativeBase  # 外部(SQLAlchemy ORM):模型基类

# sqlite 的自增主键必须是 INTEGER PRIMARY KEY(才别名 rowid);BIGINT 不会自动赋值。
# 用 with_variant:生产 PG 仍映射 BIGINT,开发 sqlite 映射 INTEGER。
BigIntPK = BigInteger().with_variant(Integer(), "sqlite")


def utcnow() -> datetime:
    """取当前 UTC 时间(带时区),作为各表时间字段的默认值。

    参数:无。返回:当前 UTC 时间(datetime 对象)。
    """
    return datetime.now(timezone.utc)


# Config: SQLAlchemy 模型基类
class Base(DeclarativeBase):
    """SQLAlchemy 模型基类:所有表模型继承它,建表时按它统一注册。"""

    pass


# Config: Store 基类(声明共享会话工厂)
class StoreBase:
    """各表 Store 的公共底座:声明共享的异步会话工厂(由 ChatStore 构造时注入)。

    各表的 SQL 方法以混入(mixin)方式组合进 ChatStore——等价于 Go 把
    "func (s *Store) Xxx()" 分散在 session.go / memory.go 等文件、共用同一个接收者。
    """

    _session: async_sessionmaker  # 异步会话工厂:每次操作开一个短会话,用完自动收尾
