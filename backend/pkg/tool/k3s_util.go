package tool

import (
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// mustParseQuantity 解析 K8s 资源量（内部用，参数已校验）
func mustParseQuantity(s string) resource.Quantity {
	q, err := resource.ParseQuantity(s)
	if err != nil {
		// 参数已在 validate 中校验，不应到这里
		panic("BUG: 资源量解析失败: " + s)
	}
	return q
}

// mustParseQuantityPtr 解析 K8s 资源量并返回指针
func mustParseQuantityPtr(s string) *resource.Quantity {
	q := mustParseQuantity(s)
	return &q
}

// resourceListFromLimits 从 GB/核数构造 ResourceList
func resourceListFromLimits(memGB, cpu float64) corev1.ResourceList {
	return corev1.ResourceList{
		corev1.ResourceMemory: mustParseQuantity(fmt.Sprintf("%gGi", memGB)),
		corev1.ResourceCPU:    mustParseQuantity(fmt.Sprintf("%dm", int(cpu*1000))),
	}
}

// formatMemory 格式化内存为 K8s 格式
func formatMemory(gb float64) string {
	if gb < 1 {
		return formatMi(int(gb * 1024))
	}
	return formatGi(int(gb))
}

// formatCPU 格式化 CPU 为 K8s 格式
func formatCPU(cores float64) string {
	return formatMillicores(int(cores * 1000))
}

// formatGi 格式化为 Gi 单位
func formatGi(n int) string {
	return resource.NewQuantity(int64(n)*1024*1024*1024, resource.BinarySI).String()
}

// formatMi 格式化为 Mi 单位
func formatMi(n int) string {
	return resource.NewQuantity(int64(n)*1024*1024, resource.BinarySI).String()
}

// formatMillicores 格式化为 millicores 单位
func formatMillicores(n int) string {
	return resource.NewMilliQuantity(int64(n), resource.DecimalSI).String()
}
