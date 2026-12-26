# Kubernetes 集群信息

## 集群地址
- **服务器IP**: 113.44.70.194
- **集群类型**: k3s
- **版本**: v1.37.4+k3s1

## 节点信息
| 节点名 | 角色 | 内网IP | 状态 |
|--------|------|--------|------|
| hcss-ecs-2949 | control-plane | 172.31.14.123 | Ready |
| vm-0-11-ubuntu | worker | 10.3.0.11 | Ready |
| vm-0-6-ubuntu | worker | 10.8.0.6 | Ready |

## Kubernetes Dashboard

### 访问地址
```
https://113.44.70.194:8443
```

### 管理员 Token
```
eyJhbGciOiJSUzI1NiIsImtpZCI6Inl2QnpGdXNCcGlqOFctaWZJa1NSSkMzSUpnV0VvMnNJcjJXSGljUm9pdDgifQ.eyJhdWQiOlsiaHR0cHM6Ly9rdWJlcm5ldGVzLmRlZmF1bHQuc3ZjLmNsdXN0ZXIubG9jYWwiLCJrM3MiXSwiZXhwIjo0OTUxODY4NjI2LCJpYXQiOjE3OTgyNjg2MjYsImlzcyI6Imh0dHBzOi8va3ViZXJuZXRlcy5kZWZhdWx0LnN2Yy5jbHVzdGVyLmxvY2FsIiwianRpIjoiMDYzODQ2MjgtYjA3Mi00NTdiLWJkNmUtNjkxNjU5MzBiZWExIiwia3ViZXJuZXRlcy5pbyI6eyJuYW1lc3BhY2UiOiJrdWJlcm5ldGVzLWRhc2hib2FyZCIsInNlcnZpY2VhY2NvdW50Ijp7Im5hbWUiOiJhZG1pbi11c2VyIiwidWlkIjoiODA3NDk0N2YtNmVkZS00NmNiLWJmNzYtODRkYzU5OWJmYjIyIn19LCJuYmYiOjE3OTgyNjg2MjYsInN1YiI6InN5c3RlbTpzZXJ2aWNlYWNjb3VudDprdWJlcm5ldGVzLWRhc2hib2FyZDphZG1pbi11c2VyIn0.oREHMcK-gVTMaeSnn_9CgNiYnVa-ktgGiV2WC5shMePmbJv5AxJSSrzcEvbtOauoRAwXOGJQyKS-XfRCnY2I-qzT3IZwvS-9dN7mCg3KkWq0tIykBzwqnJ4Jf7Ka1NFzdxjNnPTxkaYdF5ebDWKW-zJodIZNFZUg2Eyt3Vom_4vYmbFvK9pbitk8CfKMgxIiUbYKSZNiFwpyA6SjEx9BdvZ2EMzXTdKgHPnIJdaKvMT6ptWHOOcC5IhE2kIt5loOFuKpgMdWMt_heXZOlit2UY1oUtu7az_5r8CzBWfZ6EVfnSYA_vvHy-97PWRQMu_kAENNdEOYvpxbMZVE-pjmkQ
```

**Token 有效期**: 100 年（到 2126 年）

### 重新生成 Token
```bash
ssh root@113.44.70.194 "kubectl -n kubernetes-dashboard create token admin-user --duration=876000h"
```

## kubeconfig 位置
```
/etc/rancher/k3s/k3s.yaml
```

## 已知问题
- 跨节点网络连接问题：主节点无法连接到 worker 节点的 kubelet（10250 端口超时）
- 解决方案：Dashboard 部署在主节点，使用 hostNetwork 模式

## 管理命令

### 查看 Dashboard 状态
```bash
kubectl get pods -n kubernetes-dashboard -o wide
```

### 重启 Dashboard
```bash
kubectl rollout restart deployment kubernetes-dashboard -n kubernetes-dashboard
```

### SSH 连接
```bash
ssh root@113.44.70.194
```

### 查看集群信息
```bash
kubectl get nodes
kubectl cluster-info
```

---

**最后更新**: 2026-12-26
