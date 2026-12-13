"""存储(store)子包:七张表,一表一文件——表模型定义与该表 SQL 操作同文件。

- base.py            共用底座(Base / BigIntPK / utcnow / 会话工厂声明)
- session.py         表1+2 会话与消息(生命周期绑定,不分家)
- usage.py           表3 用量台账
- pending_action.py  表4 待确认操作单(Tier B 审计)
- memory.py          表5 长期记忆
- trace.py           表6 问答轨迹
- schedule.py        表7 定时任务
- chat_store.py      ChatStore 门面:组装各表 Store + 建库/关库——调用方只 import 它
"""
