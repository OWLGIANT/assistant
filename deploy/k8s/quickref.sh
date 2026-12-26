#!/bin/bash
# K8s 部署快速参考

cat << 'EOF'
╔══════════════════════════════════════════════════════════╗
║           K8s 部署快速参考 (Assistant)                   ║
╚══════════════════════════════════════════════════════════╝

📦 一键部署
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  cd backend && make k8s-deploy          # 远程部署
  cd backend && make k8s-deploy-local    # 本地部署

📝 常用命令
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  make k8s-status      查看状态
  make k8s-logs        查看日志
  make k8s-restart     重启应用
  make k8s-delete      删除部署

🔧 配置管理
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  make k8s-secret      从 .env 生成 Secret

  编辑配置:
    vim deploy/k8s/secret.yaml     # 密钥
    vim deploy/k8s/configmap.yaml  # 配置

📊 查看详情
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  kubectl get pods -n assistant -o wide
  kubectl get svc -n assistant
  kubectl describe pod <pod-name> -n assistant
  kubectl logs -f <pod-name> -n assistant

🌐 访问地址
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  http://113.44.70.194:30080

🔄 更新流程
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  1. 修改代码
  2. make k8s-deploy
  3. make k8s-status

📚 完整文档
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  deploy/k8s/README.md

EOF
