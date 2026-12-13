"""协议包:每个厂商一套"线上协议"结构体与转换函数。

新增协议时:
1. 在本目录新建 <provider>.py,实现 build_request / endpoint / headers /
   parse_response / parse_stream_data 五个函数(签名见 openai.py);
2. 在 client.py 的 _PROTOCOLS 注册 provider 名。
业务层 types.py 的 LLMRequest/LLMResponse 不需要改动。
"""
