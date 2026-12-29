package langgraph

import "reflect"

// State 是整张图共享的"全局状态"，等价于 Python LangGraph 里的 TypedDict。
//
// 设计说明：
//   - LangGraph 的核心思想是：所有节点围绕同一份 State 工作，
//     每个节点执行完后返回一个"增量更新"（patch），由框架负责合并进全局 State。
//   - Go 没有动态类型，这里用 map[string]any 换取灵活性（和 LangGraph 的
//     TypedDict 用法一致）；如果需要强类型，业务层可以在节点函数内部
//     自行序列化/反序列化成 struct。
//   - 注意：State 只是普通的 map，跨节点传递时应当视为"只读"，
//     节点不要直接修改传入的 State，而是返回 patch（增量更新）。
type State map[string]any

// Get 读取任意类型的值。不存在时返回 nil（零值）。
//
// 示例：
//
//	msgs, _ := state.Get("messages").([]any)
func (s State) Get(key string) any {
	return s[key]
}

// GetString 读取字符串值，不存在或类型不符时返回空字符串。
// 用于方便地取出 prompt、用户输入等文本字段。
func (s State) GetString(key string) string {
	v, _ := s[key].(string)
	return v
}

// GetInt 读取整数。注意：如果 State 经过了 JSON 序列化/反序列化
// （例如从检查点恢复），数字会变成 float64，这里做了兼容转换。
func (s State) GetInt(key string) int {
	switch v := s[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64: // JSON 反序列化的默认数字类型
		return int(v)
	default:
		return 0
	}
}

// GetBool 读取布尔值，不存在时返回 false。
func (s State) GetBool(key string) bool {
	v, _ := s[key].(bool)
	return v
}

// Clone 返回 State 的浅拷贝。
//
// 为什么要拷贝：合并 patch 时我们不希望修改调用方传入的原 State，
// 避免调用方在拿到返回值后被"原地篡改"。
// 浅拷贝意味着切片、map 等引用类型仍指向同一底层数组——
// 这正是 AppendReducer 能安全追加的原因（见 AppendReducer 注释）。
func (s State) Clone() State {
	c := make(State, len(s))
	for k, v := range s {
		c[k] = v
	}
	return c
}

// toSlice 把任意值规范化为 []any 切片。
//
// 用于 AppendReducer：不管节点返回的是单个元素还是切片，
// 都统一展开成 []any 再做追加。
//   - []any        → 原样返回
//   - 其他切片/数组 → 通过反射逐个转成 []any
//   - 单个值        → 包装成长度为 1 的切片
func toSlice(v any) []any {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case []any:
		return t
	case string:
		// 字符串本身可被反射当切片遍历（逐字符），
		// 必须在到达反射分支前单独处理，否则会被拆成一个个字符。
		return []any{t}
	default:
		rv := reflect.ValueOf(v)
		if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
			out := make([]any, rv.Len())
			for i := 0; i < rv.Len(); i++ {
				out[i] = rv.Index(i).Interface()
			}
			return out
		}
		return []any{v}
	}
}

// Reducer 定义某个 State key 的合并策略，等价于 LangGraph 的
// "channel reducer"（如 add_messages）。
//
// 参数：
//   - current: 全局 State 中该 key 的当前值（可能为 nil）
//   - patch:   节点返回的增量更新中该 key 的新值
//
// 返回合并后的最终值。
//
// 通过 Graph.AddReducer 注册，未注册的 key 默认走"直接替换"。
type Reducer func(current, patch any) any

// AppendReducer 追加合并：把 patch 的元素追加到 current 末尾。
//
// 这是最常用的 reducer，等价于 LangGraph 的 add_messages——
// 多轮对话中每个节点产生的消息都要"累积"而不是"覆盖"：
//
//	g.AddReducer("messages", langgraph.AppendReducer)
//
// 之后任何节点返回 {"messages": [新消息]}，都会被追加到历史消息后面。
//
// 实现细节：toSlice(current) 返回的切片直接 append，
// 浅拷贝下新切片与旧切片可能共享底层数组，但 Go 的 append
// 在容量不足时会自动扩容到新数组，因此不会污染旧 State。
func AppendReducer(current, patch any) any {
	return append(toSlice(current), toSlice(patch)...)
}

// ReplaceReducer 直接替换：丢弃 current，使用 patch。
// 这也是"未注册 reducer 的 key"的默认行为，单独提供出来
// 是为了让业务代码可以显式表达意图（可读性更好）。
func ReplaceReducer(current, patch any) any {
	return patch
}

// merge 把节点返回的 patch 合并进 base，生成新的 State。
//
// 合并规则：
//   - key 在 reducers 中注册过 → 调用 reducer 计算（如追加消息）
//   - 未注册                  → 直接用 patch 的值覆盖
//   - base 本身不会被修改（先 Clone）
//
// 这个函数是整张图的"状态流转"核心：LangGraph 里称为
// state channel update，所有节点间的数据传递都经过这里。
func merge(base State, patch State, reducers map[string]Reducer) State {
	out := base.Clone()
	for k, v := range patch {
		if r, ok := reducers[k]; ok {
			out[k] = r(out[k], v)
		} else {
			out[k] = v
		}
	}
	return out
}
