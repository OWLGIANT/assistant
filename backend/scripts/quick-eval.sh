#!/bin/bash
# 知识库快速测评脚本 - 增强版
# 功能：自动编译、运行测评、阈值检查、历史对比、失败定位
# 用法：./scripts/quick-eval.sh [测试集文件] [选项]

set -e

# 颜色定义
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

# 配置
DATASET_FILE=${1:-"docs/knowledge_eval.jsonl"}
RESULTS_DIR="eval_results"
TIMESTAMP=$(date +%Y%m%d_%H%M%S)
REPORT_FILE="${RESULTS_DIR}/report_${TIMESTAMP}.json"
LATEST_LINK="${RESULTS_DIR}/latest.json"

# 阈值配置（可通过环境变量覆盖）
THRESHOLD_RECALL=${THRESHOLD_RECALL:-0.75}
THRESHOLD_NDCG=${THRESHOLD_NDCG:-0.70}
THRESHOLD_DOC_HIT=${THRESHOLD_DOC_HIT:-0.80}

# 解析参数
COMPARE_MODE=0
SHOW_HELP=0

for arg in "$@"; do
    case $arg in
        --compare|-c)
            COMPARE_MODE=1
            ;;
        --help|-h)
            SHOW_HELP=1
            ;;
    esac
done

# 显示帮助
if [ $SHOW_HELP -eq 1 ]; then
    echo "知识库检索测评工具"
    echo ""
    echo "用法："
    echo "  ./scripts/quick-eval.sh [测试集路径] [选项]"
    echo ""
    echo "选项："
    echo "  --compare, -c       对比上次测评结果"
    echo "  --help, -h          显示此帮助信息"
    echo ""
    echo "环境变量："
    echo "  THRESHOLD_RECALL    Recall@10阈值（默认0.75）"
    echo "  THRESHOLD_NDCG      nDCG@10阈值（默认0.70）"
    echo "  THRESHOLD_DOC_HIT   文档命中率阈值（默认0.80）"
    echo ""
    echo "示例："
    echo "  ./scripts/quick-eval.sh"
    echo "  ./scripts/quick-eval.sh docs/knowledge_eval.jsonl"
    echo "  ./scripts/quick-eval.sh docs/knowledge_eval.jsonl --compare"
    echo "  THRESHOLD_RECALL=0.80 ./scripts/quick-eval.sh"
    exit 0
fi

echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo -e "${BLUE}  知识库检索测评 - 快速版${NC}"
echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo ""

# 1. 检查测试集文件
if [ ! -f "$DATASET_FILE" ]; then
    echo -e "${RED}✗ 测试集文件不存在: $DATASET_FILE${NC}"
    echo ""
    echo "运行 ./scripts/quick-eval.sh --help 查看用法"
    exit 1
fi

CASE_COUNT=$(wc -l < "$DATASET_FILE" | tr -d ' ')
echo -e "📋 测试集: ${CYAN}${DATASET_FILE}${NC}"
echo -e "📊 样本数: ${CYAN}${CASE_COUNT}${NC} 条"
echo ""

# 2. 编译CLI工具
echo -e "🔧 编译测评工具..."
if go build -o bin/eval-knowledge ./cmd/eval-knowledge 2>&1 | grep -v "^#"; then
    echo -e "${GREEN}✓ 编译成功${NC}"
else
    echo -e "${RED}✗ 编译失败${NC}"
    exit 1
fi
echo ""

# 3. 创建结果目录
mkdir -p "$RESULTS_DIR"

# 4. 运行测评
echo -e "🚀 开始测评..."
echo -e "${YELLOW}提示: 测评可能需要几分钟，请稍候...${NC}"
echo ""

START_TIME=$(date +%s)

# 注意：使用正确的参数名 -file 和 -report
if ./bin/eval-knowledge \
    -file "$DATASET_FILE" \
    -report "$REPORT_FILE" \
    -user "local" > /dev/null 2>&1; then
    END_TIME=$(date +%s)
    DURATION=$((END_TIME - START_TIME))
    echo -e "${GREEN}✓ 测评完成${NC} (耗时: ${DURATION}秒)"
else
    echo -e "${RED}✗ 测评执行失败${NC}"
    echo ""
    echo "调试信息："
    ./bin/eval-knowledge -file "$DATASET_FILE" -report "$REPORT_FILE" -user "local"
    exit 1
fi

echo ""

# 5. 创建latest链接
ln -sf "report_${TIMESTAMP}.json" "$LATEST_LINK"

# 6. 检查jq是否安装
if ! command -v jq &> /dev/null; then
    echo -e "${YELLOW}⚠️  未安装jq，无法解析JSON报告${NC}"
    echo -e "请安装jq: ${CYAN}brew install jq${NC} (macOS)"
    echo ""
    echo -e "完整报告已保存到: ${CYAN}${REPORT_FILE}${NC}"
    exit 0
fi

# 7. 解析并显示核心指标
echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo -e "${BLUE}  核心指标${NC}"
echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"

RECALL_10=$(jq -r '.avg_recall_at_10 // 0' "$REPORT_FILE")
NDCG_10=$(jq -r '.avg_ndcg_at_10 // 0' "$REPORT_FILE")
DOC_HIT=$(jq -r '.document_hit_rate // 0' "$REPORT_FILE")
SUCCESSFUL=$(jq -r '.successful_cases // 0' "$REPORT_FILE")
TOTAL=$(jq -r '.cases // 0' "$REPORT_FILE")

# 格式化输出
printf "%-25s %s\n" "总样本数:" "${TOTAL}"
printf "%-25s %s\n" "成功执行:" "${SUCCESSFUL}"
echo ""

# Recall@10 (带阈值检查)
if (( $(echo "$RECALL_10 >= $THRESHOLD_RECALL" | bc -l) )); then
    printf "%-25s ${GREEN}%.3f ✓${NC} (阈值: %.2f)\n" "Recall@10:" "$RECALL_10" "$THRESHOLD_RECALL"
else
    printf "%-25s ${RED}%.3f ✗${NC} (阈值: %.2f)\n" "Recall@10:" "$RECALL_10" "$THRESHOLD_RECALL"
fi

# nDCG@10 (带阈值检查)
if (( $(echo "$NDCG_10 >= $THRESHOLD_NDCG" | bc -l) )); then
    printf "%-25s ${GREEN}%.3f ✓${NC} (阈值: %.2f)\n" "nDCG@10:" "$NDCG_10" "$THRESHOLD_NDCG"
else
    printf "%-25s ${RED}%.3f ✗${NC} (阈值: %.2f)\n" "nDCG@10:" "$NDCG_10" "$THRESHOLD_NDCG"
fi

# 文档命中率 (带阈值检查)
if (( $(echo "$DOC_HIT >= $THRESHOLD_DOC_HIT" | bc -l) )); then
    printf "%-25s ${GREEN}%.3f ✓${NC} (阈值: %.2f)\n" "文档命中率:" "$DOC_HIT" "$THRESHOLD_DOC_HIT"
else
    printf "%-25s ${RED}%.3f ✗${NC} (阈值: %.2f)\n" "文档命中率:" "$DOC_HIT" "$THRESHOLD_DOC_HIT"
fi

echo ""

# 其他指标
RECALL_5=$(jq -r '.avg_recall_at_5 // 0' "$REPORT_FILE")
RECALL_30=$(jq -r '.avg_recall_at_30 // 0' "$REPORT_FILE")
PRECISION_5=$(jq -r '.avg_precision_at_5 // 0' "$REPORT_FILE")
MRR_10=$(jq -r '.avg_mrr_at_10 // 0' "$REPORT_FILE")

printf "%-25s %.3f / %.3f / %.3f\n" "Recall@5/10/30:" "$RECALL_5" "$RECALL_10" "$RECALL_30"
printf "%-25s %.3f\n" "Precision@5:" "$PRECISION_5"
printf "%-25s %.3f\n" "MRR@10:" "$MRR_10"

echo ""

# 8. 阈值检查 - 总体判断
PASS=1
if (( $(echo "$RECALL_10 < $THRESHOLD_RECALL" | bc -l) )); then
    PASS=0
fi
if (( $(echo "$NDCG_10 < $THRESHOLD_NDCG" | bc -l) )); then
    PASS=0
fi
if (( $(echo "$DOC_HIT < $THRESHOLD_DOC_HIT" | bc -l) )); then
    PASS=0
fi

echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
if [ $PASS -eq 1 ]; then
    echo -e "${GREEN}✓ 测评通过${NC} - 所有指标达到阈值要求"
else
    echo -e "${RED}✗ 测评未通过${NC} - 部分指标低于阈值"
fi
echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo ""

# 9. 对比上次结果
if [ $COMPARE_MODE -eq 1 ]; then
    PREV_REPORT=$(ls -t ${RESULTS_DIR}/report_*.json 2>/dev/null | sed -n '2p')
    if [ -n "$PREV_REPORT" ]; then
        echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
        echo -e "${BLUE}  对比上次测评${NC}"
        echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"

        PREV_RECALL_10=$(jq -r '.avg_recall_at_10 // 0' "$PREV_REPORT")
        PREV_NDCG_10=$(jq -r '.avg_ndcg_at_10 // 0' "$PREV_REPORT")
        PREV_DOC_HIT=$(jq -r '.document_hit_rate // 0' "$PREV_REPORT")

        DELTA_RECALL=$(echo "$RECALL_10 - $PREV_RECALL_10" | bc -l)
        DELTA_NDCG=$(echo "$NDCG_10 - $PREV_NDCG_10" | bc -l)
        DELTA_DOC=$(echo "$DOC_HIT - $PREV_DOC_HIT" | bc -l)

        show_delta() {
            local name=$1
            local delta=$2
            local is_positive=$(echo "$delta > 0" | bc -l)

            if [ "$is_positive" -eq 1 ]; then
                printf "%-25s ${GREEN}+%.3f ↑${NC}\n" "$name:" "$delta"
            elif [ "$delta" == "0.000" ] || [ "$delta" == "0" ]; then
                printf "%-25s %.3f →\n" "$name:" "$delta"
            else
                printf "%-25s ${RED}%.3f ↓${NC}\n" "$name:" "$delta"
            fi
        }

        show_delta "Recall@10" "$DELTA_RECALL"
        show_delta "nDCG@10" "$DELTA_NDCG"
        show_delta "文档命中率" "$DELTA_DOC"
        echo ""
    else
        echo -e "${YELLOW}提示: 没有找到上次测评结果，无法对比${NC}"
        echo ""
    fi
fi

# 10. 显示失败case
FAILED_COUNT=$(jq '[.results[] | select(.error != "" or .recall_at_10 < 0.5)] | length' "$REPORT_FILE" 2>/dev/null || echo "0")

if [ "$FAILED_COUNT" -gt 0 ]; then
    echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo -e "${BLUE}  失败Case (${FAILED_COUNT}条)${NC}"
    echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"

    jq -r '.results[] | select(.error != "" or .recall_at_10 < 0.5) |
        "Query: \(.query)\n  Recall@10: \(.recall_at_10)\n  nDCG@10: \(.ndcg_at_10)\n  Error: \(.error // "N/A")\n"' \
        "$REPORT_FILE" | head -30

    if [ "$FAILED_COUNT" -gt 10 ]; then
        echo -e "${YELLOW}... 更多失败case请查看完整报告${NC}"
    fi
    echo ""
fi

# 11. 输出文件路径
echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo -e "${BLUE}  输出文件${NC}"
echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo -e "📄 完整报告: ${CYAN}${REPORT_FILE}${NC}"
echo -e "📄 最新报告: ${CYAN}${LATEST_LINK}${NC}"
echo ""

# 12. 快速查看命令提示
echo -e "${YELLOW}💡 快速查看失败case:${NC}"
echo -e "   jq '.results[] | select(.recall_at_10 < 0.5)' $REPORT_FILE"
echo ""
echo -e "${YELLOW}💡 对比上次结果:${NC}"
echo -e "   ./scripts/quick-eval.sh --compare"
echo ""

# 13. 退出码
if [ $PASS -eq 1 ]; then
    exit 0
else
    exit 1
fi
