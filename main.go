package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

const (
	podNamespace = "default"
	podSelector  = "app.kubernetes.io/name=localstack"
	podContainer = "localstack"
	followIdle   = 5 * time.Second
	followMax    = 90 * time.Second
)

type ClientSet struct {
	Client *kubernetes.Clientset
}

func NewConfig() (*rest.Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("home directory: %w", err)
	}
	kubeconfig := filepath.Join(home, ".kube", "config")
	if _, err := os.Stat(kubeconfig); err == nil {
		log.Printf("kubeconfig found at %s", kubeconfig)
		return clientcmd.BuildConfigFromFlags("", kubeconfig)
	}
	log.Print("kubeconfig not found, using in-cluster config")
	return rest.InClusterConfig()
}

func NewK8sClientSet() (*ClientSet, error) {
	config, err := NewConfig()
	if err != nil {
		return nil, fmt.Errorf("load kubernetes config: %w", err)
	}
	client, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("create kubernetes client: %w", err)
	}
	return &ClientSet{Client: client}, nil
}

func main() {
	logsPath := flag.String("logs", "", "LocalStack log file to read, or - for stdin. Default tails the LocalStack pod in the default namespace.")
	flag.Parse()

	var (
		calls []ObservedCall
		err   error
	)
	if *logsPath != "" {
		calls, err = callsFromLogs(*logsPath)
	} else {
		calls, err = callsFromCluster()
	}
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(Render(calls))
	if *logsPath == "" {
		// The Deployment restarts a container that exits. Hold the process so
		// kubectl logs keeps the draft from this run.
		log.Print("draft printed; leaving the process running so the container logs stay available")
		select {}
	}
}

func callsFromLogs(path string) ([]ObservedCall, error) {
	if path == "-" {
		return ParseLines(os.Stdin)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseLines(f)
}

func callsFromCluster() ([]ObservedCall, error) {
	k8s, err := NewK8sClientSet()
	if err != nil {
		return nil, err
	}

	listCtx, listCancel := context.WithTimeout(context.Background(), 30*time.Second)
	pods, err := k8s.Client.CoreV1().Pods(podNamespace).List(listCtx, metav1.ListOptions{
		LabelSelector: podSelector,
	})
	listCancel()
	if err != nil {
		return nil, fmt.Errorf("list localstack pods: %w", err)
	}
	if len(pods.Items) == 0 {
		return nil, fmt.Errorf("no pods with label %s in namespace %s", podSelector, podNamespace)
	}

	podName := pods.Items[0].Name
	if len(pods.Items) > 1 {
		log.Printf("found %d localstack pods; using %s", len(pods.Items), podName)
	} else {
		log.Printf("localstack pod name is %s", podName)
	}

	streamCtx, streamCancel := context.WithCancel(context.Background())
	defer streamCancel()
	stream, err := k8s.Client.CoreV1().Pods(podNamespace).GetLogs(podName, &corev1.PodLogOptions{
		Container: podContainer,
		Follow:    true,
	}).Stream(streamCtx)
	if err != nil {
		return nil, fmt.Errorf("open localstack logs: %w", err)
	}
	defer stream.Close()

	calls := collectFollow(streamCtx, stream, followIdle, followMax)
	streamCancel()
	return calls, nil
}
