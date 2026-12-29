# store 层规则（backend/app/store）

## 目录约定
- 一表一文件：每个表一个文件，模型定义与该表 SQL 操作同文件。
- `base.py` 只放所有表共用的公共件：`Base`（模型基类）、`BigIntPK`（可移植自增主键）、`utcnow`（UTC 时间默认值）、`StoreBase`（会话工厂声明）。
- `chat_store.py`（门面）：组装各表 Store 混入 + 建库/关库，调用方只 import 它，不直接 import 各表文件。

## 模型约定
- ORM 模型继承 `base.Base`，使用 SQLAlchemy 2.0 风格（`Mapped` + `mapped_column`）。
- 类型刻意可移植（sqlite 开发态 ↔ Postgres 生产共用一套）：
  - JSON 而非 JSONB；自增主键用 `BigIntPK`（`BigInteger().with_variant(Integer(), "sqlite")`）。
  - 主键用 UUID 字符串（`String(36)`）时由 `uuid.uuid4().hex` 生成。
- 时间字段统一用 `default=utcnow` / `onupdate=utcnow`（UTC 带时区，避免 sqlite/PG 时区歧义）。
- 每个模型类实现 `__repr__`，便于日志排查。

## SQL 操作约定
- 各表 SQL 方法以混入（mixin）方式编写（如 `UserStoreMixin`），共用门面里同一个 `_session` 异步会话工厂（`async_sessionmaker`）。
- 每次操作开一个短会话：`async with self._session() as session:`，写操作后 `commit`，需要返回新对象时 `refresh`。
- 方法只做数据库读写，不做业务判断（如密码校验、权限判断）——业务逻辑放 `services/` 层。
- 唯一约束冲突等数据库层错误由数据库抛出（如 `IntegrityError`），由上层（services/api）处理，不在 store 层吞掉。
- 更新类方法只更新传入的字段（局部更新），`updated_at` 靠 `onupdate` 自动刷新。
- 删除/更新返回 `bool`（`rowcount > 0`），查询返回模型对象或 `None`。
- 注释格式：模块 docstring 说明表结构与对应来源（如 Go 侧 struct），每个方法带中文参数/返回说明；import 行注明来源与用途。
