# 删除历史对话功能 - 部署检查清单

## 🔧 后端部署

### 1. 确认代码更改
- [x] `backend/app/store/session.py` - 添加了删除方法
- [x] `backend/app/services/chat.py` - 添加了业务逻辑
- [x] `backend/app/api/routes/chat.py` - 添加了API路由

### 2. 重启后端服务 ⚠️ **重要**
```bash
# 停止当前运行的后端服务
# 然后重新启动

cd backend
# 如果使用 uvicorn
uvicorn app.main:app --reload --host 0.0.0.0 --port 8000

# 或者使用 make
make run
```

### 3. 验证API端点
访问后端文档确认新路由已注册：
- 打开 http://113.44.70.194:8000/docs
- 查找 `/api/v1/chat/sessions/{session_id}` DELETE方法
- 查找 `/api/v1/chat/sessions/delete` POST方法

### 4. 测试API
```bash
# 测试删除单个会话
curl -X DELETE "http://113.44.70.194:8000/api/v1/chat/sessions/sess_test123?user_id=test_user"

# 测试批量删除
curl -X POST "http://113.44.70.194:8000/api/v1/chat/sessions/delete" \
  -H "Content-Type: application/json" \
  -d '{"session_ids": ["sess_1", "sess_2"], "user_id": "test_user"}'
```

---

## 🎨 前端部署

### 1. 确认代码更改
- [x] `frontend/src/services/chat.ts` - 添加了API调用方法
- [x] `frontend/src/store/chatStore.ts` - 添加了批量删除store方法
- [x] `frontend/src/pages/chat/AssistantPage.tsx` - 添加了UI和交互逻辑
- [x] `frontend/src/styles/chat.css` - 添加了样式

### 2. 重新构建前端（如果需要）
```bash
cd frontend
npm run build
```

### 3. 刷新浏览器
如果前端使用开发模式（npm run dev），应该会自动热更新。
如果不行，强制刷新浏览器（Ctrl+Shift+R 或 Cmd+Shift+R）

---

## ✅ 功能测试

### 单个删除测试
1. 打开聊天页面
2. 鼠标悬停在历史会话上
3. 点击右侧的 × 按钮
4. 确认删除提示
5. 验证会话已从列表中移除

### 批量删除测试
1. 点击"管理"按钮进入批量模式
2. 勾选多个会话（或点击"全选"）
3. 点击"删除(N)"按钮
4. 确认删除提示
5. 验证选中的会话已全部移除

### 一键清空测试
1. 点击"清空"按钮
2. 确认清空所有会话的提示
3. 验证所有会话已清空

---

## 🐛 常见问题排查

### 403 Forbidden错误
**原因**: 后端服务未重启，新路由未注册
**解决**: 重启后端服务

### 404 Not Found错误
**原因**: 路由路径不匹配
**解决**: 检查前端请求路径和后端路由路径是否一致

### CORS错误
**原因**: 后端CORS配置不包含前端域名
**解决**: 检查 `backend/.env` 中的 `CORS_ORIGINS` 配置

### 删除失败但无错误提示
**原因**: 前端catch了错误但没有显示
**解决**: 打开浏览器控制台查看错误日志

---

## 📝 API文档

### DELETE /api/v1/chat/sessions/{session_id}
删除单个会话

**参数**:
- `session_id` (path): 会话ID
- `user_id` (query): 用户ID

**响应**: 
```json
{
  "success": true
}
```

### POST /api/v1/chat/sessions/delete
批量删除会话

**请求体**:
```json
{
  "session_ids": ["sess_1", "sess_2"],
  "user_id": "user_123"
}
```

**响应**:
```json
{
  "deleted_count": 2
}
```

---

## 🎉 完成确认

- [ ] 后端服务已重启
- [ ] API文档中可以看到新接口
- [ ] 前端页面显示管理/清空按钮
- [ ] 单个删除功能正常
- [ ] 批量删除功能正常
- [ ] 一键清空功能正常
- [ ] 删除后会话列表正确更新
- [ ] 删除后活动会话正确切换
