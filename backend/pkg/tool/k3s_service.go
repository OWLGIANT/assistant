package tool

import (
	"context"
	"fmt"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// K3sServiceStatus 持续运行服务在 K3s 中的部署信息。
type K3sServiceStatus struct {
	DeploymentName string `json:"deployment_name"`
	Namespace      string `json:"namespace"`
	Status         string `json:"status"`
	Image          string `json:"image"`
	Detail         string `json:"detail"`
}

// StartUserCodeServiceInK3s 创建持续运行 Python 代码的 Deployment。
func StartUserCodeServiceInK3s(ctx context.Context, opts CodeRunOptions) (K3sServiceStatus, error) {
	if !k3sEnabled {
		return K3sServiceStatus{}, fmt.Errorf("K3s 未启用")
	}
	if opts.TaskID == "" || opts.Code == "" {
		return K3sServiceStatus{}, fmt.Errorf("持续服务缺少任务 ID 或代码")
	}
	if len(opts.Code) > 900*1024 {
		return K3sServiceStatus{}, fmt.Errorf("服务代码超过 ConfigMap 支持的大小限制")
	}
	if opts.MemoryGB <= 0 {
		opts.MemoryGB = defaultMemoryGB
	}
	if opts.CPU <= 0 {
		opts.CPU = defaultCPUCores
	}
	if opts.MemoryGB > k3sMaxMemoryGB || opts.CPU > k3sMaxCPUCores {
		return K3sServiceStatus{}, fmt.Errorf("服务资源请求超过 K3s 硬上限")
	}
	client, err := getK3sClient()
	if err != nil {
		return K3sServiceStatus{}, err
	}
	deploymentName := serviceDeploymentName(opts.TaskID)
	configMapName := deploymentName + "-script"
	image := opts.Image
	if image == "" {
		image = k3sJobImage
	}

	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: configMapName, Namespace: k3sNamespace},
		Data:       map[string]string{"main.py": opts.Code},
	}
	if _, err := client.CoreV1().ConfigMaps(k3sNamespace).Create(ctx, configMap, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		return K3sServiceStatus{}, fmt.Errorf("创建服务代码 ConfigMap 失败: %w", err)
	}

	labels := map[string]string{"app": "assistant-user-service", "task-id": opts.TaskID}
	policyName := deploymentName + "-egress"
	policy := buildK3sServiceEgressPolicy(policyName, opts.TaskID)
	if _, err := client.NetworkingV1().NetworkPolicies(k3sNamespace).Create(ctx, policy, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		_ = client.CoreV1().ConfigMaps(k3sNamespace).Delete(context.Background(), configMapName, metav1.DeleteOptions{})
		return K3sServiceStatus{}, fmt.Errorf("创建服务出站网络策略失败: %w", err)
	}
	resources := resourceListFromLimits(opts.MemoryGB, opts.CPU)
	replicas := int32(1)
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: deploymentName, Namespace: k3sNamespace, Labels: labels},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					RestartPolicy:                corev1.RestartPolicyAlways,
					AutomountServiceAccountToken: boolPtr(false),
					Containers: []corev1.Container{{
						Name:       "task",
						Image:      image,
						Command:    []string{"python", "main.py"},
						WorkingDir: "/work",
						Resources:  corev1.ResourceRequirements{Requests: resources, Limits: resources},
						SecurityContext: &corev1.SecurityContext{
							AllowPrivilegeEscalation: boolPtr(false),
							ReadOnlyRootFilesystem:   boolPtr(true),
							RunAsNonRoot:             boolPtr(true),
							RunAsUser:                int64Ptr(1000),
							Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
						},
						VolumeMounts: []corev1.VolumeMount{
							{Name: "work", MountPath: "/work", ReadOnly: true},
							{Name: "tmp", MountPath: "/tmp"},
						},
					}},
					Volumes: []corev1.Volume{
						{Name: "work", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
							LocalObjectReference: corev1.LocalObjectReference{Name: configMapName},
							DefaultMode:          int32Ptr(0o444),
						}}},
						{Name: "tmp", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: mustParseQuantityPtr("64Mi")}}},
					},
				},
			},
		},
	}

	deployments := client.AppsV1().Deployments(k3sNamespace)
	if _, err := deployments.Create(ctx, deployment, metav1.CreateOptions{}); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			_ = client.CoreV1().ConfigMaps(k3sNamespace).Delete(context.Background(), configMapName, metav1.DeleteOptions{})
			_ = client.NetworkingV1().NetworkPolicies(k3sNamespace).Delete(context.Background(), policyName, metav1.DeleteOptions{})
			return K3sServiceStatus{}, fmt.Errorf("创建持续服务 Deployment 失败: %w", err)
		}
	}

	return K3sServiceStatus{
		DeploymentName: deploymentName,
		Namespace:      k3sNamespace,
		Status:         "running",
		Image:          image,
		Detail:         "K3s Deployment 已创建，服务将持续运行并在进程退出时自动重启",
	}, nil
}

// StopUserCodeServiceInK3s 删除持续运行服务及其代码 ConfigMap。
func StopUserCodeServiceInK3s(ctx context.Context, deploymentName string) error {
	if deploymentName == "" {
		return fmt.Errorf("服务 Deployment 名称为空")
	}
	client, err := getK3sClient()
	if err != nil {
		return err
	}
	var errs []string
	if err := client.AppsV1().Deployments(k3sNamespace).Delete(ctx, deploymentName, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		errs = append(errs, fmt.Sprintf("删除 Deployment 失败: %v", err))
	}
	if err := client.CoreV1().ConfigMaps(k3sNamespace).Delete(ctx, deploymentName+"-script", metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		errs = append(errs, fmt.Sprintf("删除服务代码 ConfigMap 失败: %v", err))
	}
	if err := client.NetworkingV1().NetworkPolicies(k3sNamespace).Delete(ctx, deploymentName+"-egress", metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		errs = append(errs, fmt.Sprintf("删除服务网络策略失败: %v", err))
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

// GetUserCodeServiceStates 批量查询服务 Deployment 是否有可用副本。
func GetUserCodeServiceStates(ctx context.Context, deploymentNames []string) (map[string]string, error) {
	states := make(map[string]string, len(deploymentNames))
	if len(deploymentNames) == 0 {
		return states, nil
	}
	client, err := getK3sClient()
	if err != nil {
		return nil, err
	}
	list, err := client.AppsV1().Deployments(k3sNamespace).List(ctx, metav1.ListOptions{LabelSelector: "app=assistant-user-service"})
	if err != nil {
		return nil, err
	}
	available := make(map[string]bool, len(list.Items))
	for _, deployment := range list.Items {
		available[deployment.Name] = deployment.Status.AvailableReplicas > 0
	}
	for _, name := range deploymentNames {
		if isAvailable, exists := available[name]; exists {
			if isAvailable {
				states[name] = "running"
			} else {
				states[name] = "pending"
			}
		} else {
			states[name] = "missing"
		}
	}
	return states, nil
}

// GetUserCodeServiceLogs 读取持续服务 Pod 的近期日志。
func GetUserCodeServiceLogs(ctx context.Context, taskID string) (string, error) {
	client, err := getK3sClient()
	if err != nil {
		return "", err
	}
	selector := fmt.Sprintf("app=assistant-user-service,task-id=%s", taskID)
	pods, err := client.CoreV1().Pods(k3sNamespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return "", err
	}
	if len(pods.Items) == 0 {
		return "", nil
	}
	return getJobLogs(client, pods.Items[0].Name), nil
}

func serviceDeploymentName(taskID string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(taskID) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	id := strings.Trim(b.String(), "-")
	if len(id) > 40 {
		id = id[:40]
	}
	return "assistant-svc-" + id
}

func buildK3sJobDenyEgressPolicy(name, runID string) *networkingv1.NetworkPolicy {
	return &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: k3sNamespace},
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{MatchLabels: map[string]string{
				"app": "assistant-k3s-runner", "run-id": runID,
			}},
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
			Egress:      []networkingv1.NetworkPolicyEgressRule{},
		},
	}
}

func buildK3sServiceEgressPolicy(name, taskID string) *networkingv1.NetworkPolicy {
	tcp := corev1.ProtocolTCP
	udp := corev1.ProtocolUDP
	dnsNamespace := metav1.LabelSelector{MatchLabels: map[string]string{"kubernetes.io/metadata.name": "kube-system"}}
	dnsPorts := []networkingv1.NetworkPolicyPort{
		{Protocol: &udp, Port: ptrIntstr(53)},
		{Protocol: &tcp, Port: ptrIntstr(53)},
	}
	webPorts := []networkingv1.NetworkPolicyPort{
		{Protocol: &tcp, Port: ptrIntstr(80)},
		{Protocol: &tcp, Port: ptrIntstr(443)},
	}
	return &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: k3sNamespace},
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{MatchLabels: map[string]string{"app": "assistant-user-service", "task-id": taskID}},
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
			Egress: []networkingv1.NetworkPolicyEgressRule{
				{To: []networkingv1.NetworkPolicyPeer{{NamespaceSelector: &dnsNamespace}}, Ports: dnsPorts},
				{To: []networkingv1.NetworkPolicyPeer{{IPBlock: &networkingv1.IPBlock{
					CIDR: "0.0.0.0/0",
					Except: []string{
						"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8",
						"169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24",
						"192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24",
						"224.0.0.0/4", "240.0.0.0/4",
					},
				}}}, Ports: webPorts},
			},
		},
	}
}

func ptrIntstr(value int) *intstr.IntOrString {
	port := intstr.FromInt(value)
	return &port
}
