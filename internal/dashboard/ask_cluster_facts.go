package dashboard

// moreFacts are what an engineer can look up or do when kwatch does not
// read the thing asked, by the id the model file gives them. One is shown
// under the reply, never in its place.
var moreFacts = map[string]string{
	"c_throttle_meaning": "CPU throttling means a container used up its " +
		"CPU limit for " +
		"a short period and had to wait, so it slows without " +
		"crashing. Compare use with the limit: kubectl top pod <pod> " +
		"--containers.",
	"c_exec_trail": "Who ran exec or opened a shell is recorded only in the API " +
		"server audit log, if auditing is on. Search your cluster or " +
		"cloud audit log for pods/exec.",
	"c_audit_log": "The API server audit log records which user made each " +
		"request. Enable it on your cluster or in your cloud " +
		"provider's logging, then filter by object name and verb.",
	"c_events_retention": "Kubernetes keeps events only for a short time, " +
		"one hour by " +
		"default. For what is still there run kubectl get events -A " +
		"--sort-by=.lastTimestamp, and ship events to a log store to " +
		"keep them longer.",
	"c_deleted_pod_logs": "When a pod is deleted its logs are removed " +
		"with it, so " +
		"kubectl cannot show them. Look in your log store, or on the " +
		"node's disk only if the pod object still exists.",
	"c_previous_logs": "Use kubectl logs <pod> -n <ns> --previous to read " +
		"the run " +
		"before the last restart. Add -c <container> if the pod has " +
		"several.",
	"c_logs_cmd": "Run kubectl logs <pod> -n <ns> --tail=100, and add -f to " +
		"follow. For all pods of a deployment use kubectl logs -l " +
		"app=<label> -n <ns> --prefix.",
	"c_log_search": "kubectl only reads the logs still on the node, and cannot " +
		"search across time. Search in a central log store such as " +
		"Loki or Elasticsearch, or narrow kubectl with --since=2h " +
		"and grep.",
	"c_describe_cmd": "Run kubectl describe pod <pod> -n <ns>. Read State, Last " +
		"State and the exit code first, then the events at the " +
		"bottom.",
	"c_exit_code_how": "Run kubectl describe pod <pod> and read Last " +
		"State, Exit " +
		"Code. 0 is a clean exit, 1 an app error, 137 killed (often " +
		"memory), 139 segfault, 143 terminated on request.",
	"c_crashloop_meaning": "CrashLoopBackOff means the container keeps " +
		"exiting and " +
		"Kubernetes waits longer before each restart. The reason is " +
		"in the previous logs: kubectl logs <pod> --previous.",
	"c_pending_meaning": "Pending means the pod is accepted but not yet " +
		"running, " +
		"usually because no node fits it or a volume or image is not " +
		"ready. Run kubectl describe pod <pod> and read the events.",
	"c_imagepull_meaning": "ImagePullBackOff means the node failed to " +
		"download the " +
		"image and is waiting before retrying. Common causes are a " +
		"wrong name or tag, missing registry credentials or an " +
		"unreachable registry; kubectl describe pod <pod> shows " +
		"which.",
	"c_image_exists": "Check the registry before deploying: docker manifest " +
		"inspect <image>:<tag> succeeds if the tag exists and you " +
		"have access.",
	"c_hacked_first": "Treat it as real: keep evidence with kubectl get " +
		"pod <pod> " +
		"-o yaml and its logs, isolate it with a network policy, " +
		"rotate the credentials it could reach, and tell your " +
		"security team.",
	"c_leaked_key": "Revoke and reissue the key at its provider first, then " +
		"update the Secret and restart what uses it: kubectl rollout " +
		"restart deploy/<name>. Removing it from git does not make " +
		"it safe.",
	"c_secret_view": "To read a Secret value you need permission: kubectl get " +
		"secret <name> -n <ns> -o jsonpath='{.data.<key>}' | base64 " +
		"-d. Take care not to paste it into chat or tickets.",
	"c_rbac_lookup": "Ask the API server: kubectl auth can-i <verb> " +
		"<resource> -n " +
		"<ns> --as=system:serviceaccount:<ns>:<name>. Use kubectl " +
		"auth can-i --list to see everything you may do.",
	"c_rbac_who": "Check bindings: kubectl get " +
		"rolebindings,clusterrolebindings -A -o wide shows which " +
		"users and accounts get each role. Look for cluster-admin " +
		"first.",
	"c_cert_live": "See what a server actually presents: openssl s_client " +
		"-connect <host>:443 -servername <host> </dev/null | openssl " +
		"x509 -noout -issuer -subject -dates.",
	"c_dns_outside": "For a public name, check from your own machine: dig " +
		"+short " +
		"<host>, and compare with kubectl get ingress,svc -A. Fix a " +
		"wrong record at your DNS provider.",
	"c_browser_side": "Open the browser developer tools, Network tab, and " +
		"note the " +
		"failing request's URL and status. Then repeat it with curl " +
		"-v <url> to see whether the browser, DNS or the server is " +
		"at fault.",
	"c_dns_test": "Test from inside the cluster: kubectl run -it --rm dnstest " +
		"--image=busybox --restart=Never -- nslookup " +
		"<service>.<ns>.svc.cluster.local.",
	"c_conn_test": "Test from a pod in the same namespace: kubectl run -it --rm " +
		"nettest --image=busybox --restart=Never -- nc -zv <host> " +
		"<port>. A refusal means nothing listens; a timeout often " +
		"means something blocks it.",
	"c_conn_held": "See connections inside the pod with kubectl exec <pod> -- " +
		"ss -tanp, if the image has ss. For a database, ask it " +
		"directly, for example select * from pg_stat_activity in " +
		"Postgres.",
	"c_listen_port": "Check inside the pod with kubectl exec <pod> -- ss -ltnp. " +
		"It must listen on 0.0.0.0, not 127.0.0.1, on the port the " +
		"Service targets.",
	"c_queue_depth": "Ask the broker, for example rabbitmqctl list_queues name " +
		"messages consumers, or kafka-consumer-groups.sh --describe " +
		"--group <group> for Kafka lag. Your broker's metrics " +
		"dashboard shows the same.",
	"c_emails_out": "Check the sending app's logs for SMTP errors, then your " +
		"mail provider's activity log for bounces or blocks. Test " +
		"the mail port from a pod: nc -zv <smtp-host> 587.",
	"c_traffic_see": "Request and byte counts come from your ingress " +
		"controller, " +
		"mesh or metrics system, not from kubectl. Open its " +
		"dashboard, or read the ingress controller logs: kubectl " +
		"logs -n <ns> <ingress-pod>.",
	"c_error_rate": "An error rate is failed requests divided by all requests " +
		"over a window. Measure it from ingress, mesh or app " +
		"metrics, or count 5xx lines in the ingress logs.",
	"c_slo": "An SLO is a target for a measured signal, such as 99.9% of " +
		"requests succeeding over 30 days; the allowed failures are " +
		"the error budget. Define and track it in your metrics " +
		"system.",
	"c_tracing": "To follow one request across services you need distributed " +
		"tracing, such as OpenTelemetry with Jaeger or Tempo. " +
		"Without it, match a request ID or timestamps across each " +
		"service's logs.",
	"c_latency_how": "Start by timing a request from inside and outside: " +
		"curl -w " +
		"'%{time_total}' -o /dev/null -s <url>. Then compare CPU and " +
		"memory with their limits: kubectl top pod -n <ns>.",
	"c_startup_time": "Compare the times in kubectl get pod <pod> -o yaml under " +
		"status.conditions, from PodScheduled to Ready. For a slow " +
		"starting app add a startupProbe so liveness does not kill " +
		"it.",
	"c_probe_strict": "A probe is too strict when healthy but busy pods " +
		"fail it. " +
		"Raise timeoutSeconds, failureThreshold or " +
		"initialDelaySeconds, add a startupProbe for slow boots, and " +
		"keep liveness free of outside dependencies.",
	"c_probe_kinds": "Readiness decides whether a pod gets traffic, liveness " +
		"restarts a stuck container, and startup holds off both " +
		"until the app has started.",
	"c_restarts_normal": "A few old restarts are often harmless, for " +
		"example after a " +
		"node update. A count that keeps rising or restarts in the " +
		"last hour need a look: kubectl describe pod <pod> shows why " +
		"it last ended.",
	"c_restart_safe": "kubectl rollout restart deploy/<name> -n <ns> " +
		"replaces pods " +
		"gradually. It is safe with two or more replicas and a good " +
		"readiness probe; with one replica or a Recreate strategy " +
		"expect a gap.",
	"c_scale_zero": "kubectl scale deploy/<name> -n <ns> --replicas=0 stops all " +
		"its pods; note the old count to restore it. An HPA stops " +
		"acting at zero, and GitOps tools may put the replicas back.",
	"c_rollback_helm": "Find the revision with helm history <release> -n " +
		"<ns>, then " +
		"helm rollback <release> <revision> -n <ns>.",
	"c_config_recover": "Kubernetes keeps no old copy of a deleted or " +
		"overwritten " +
		"ConfigMap or Secret. Restore it from git, your Helm chart " +
		"(helm get manifest <release>) or a backup.",
	"c_object_restore": "A deleted object cannot be undeleted. Apply it " +
		"again from " +
		"git or helm, or restore it from a backup tool such as " +
		"Velero; check volumes first with kubectl get pv.",
	"c_backup_how": "Back up etcd or the cluster objects with a tool such as " +
		"Velero, and volumes with snapshots or the database's own " +
		"dump. Keep copies outside the cluster and test a restore.",
	"c_restore_how": "Restore into a new volume or namespace first, then switch " +
		"over: with Velero, velero restore create --from-backup " +
		"<backup>. For databases use their own restore tool and " +
		"check the data before going live.",
	"c_data_restart": "Data in the container filesystem or an emptyDir does not " +
		"survive a pod being replaced; data on a " +
		"PersistentVolumeClaim does. Check with kubectl describe pod " +
		"<pod> under Volumes.",
	"c_pvc_contents": "Look from a pod that mounts the claim: kubectl " +
		"exec <pod> " +
		"-- ls -lah <mountPath>, and du -sh <mountPath>/* to find " +
		"the big folders.",
	"c_shell_in": "Use kubectl exec -it <pod> -n <ns> -- sh. If the image has " +
		"no shell, attach one with kubectl debug -it <pod> " +
		"--image=busybox --target=<container>.",
	"c_node_kernel": "kubectl get nodes -o wide shows each node's OS image, " +
		"kernel and container runtime. kubectl describe node <node> " +
		"gives the same under System Info.",
	"c_disk_io": "Disk IO speed is not shown by kubectl. Check your cloud " +
		"disk metrics for throttled IOPS, or run iostat -x 1 on the " +
		"node through kubectl debug node/<node>.",
	"c_clock_skew": "Wrong clocks break certificates, tokens and log order. " +
		"Compare date -u on each node or pod with a trusted time, " +
		"and check that time sync (chrony or systemd-timesyncd) runs " +
		"on the node.",
	"c_finalizer_meaning": "A finalizer makes Kubernetes wait until a " +
		"controller has " +
		"cleaned up before deleting an object. Fix that controller " +
		"first; removing the finalizer by hand can leave resources " +
		"behind.",
	"c_force_delete": "kubectl delete pod <pod> --grace-period=0 --force only " +
		"removes it from the API; it may keep running on an " +
		"unreachable node. Avoid it for StatefulSet pods unless the " +
		"node is truly gone.",
	"c_deprecated_files": "Before an upgrade, check your manifests and " +
		"charts too, not " +
		"only the live cluster: a tool such as pluto or kubent lists " +
		"APIs that newer versions remove.",
	"c_compare_replicas": "List them side by side with kubectl get pods " +
		"-n <ns> -o " +
		"wide and kubectl top pods -n <ns>. If one differs, compare " +
		"its node, age, image ID and logs with a healthy one.",
	"c_compare_envs": "Export each side and diff: kubectl --context <a> " +
		"get deploy " +
		"<name> -n <ns> -o yaml > a.yaml, the same for <b>, then " +
		"diff a.yaml b.yaml.",
	"c_usage_history": "kubectl top shows only the current moment. Months " +
		"of memory " +
		"and CPU history need a metrics system such as Prometheus " +
		"with long enough retention.",
	"c_right_size": "Set requests near typical use and memory limits above the " +
		"observed peak, measured over at least a full busy week. The " +
		"Vertical Pod Autoscaler in recommendation mode suggests " +
		"values.",
	"c_hpa_why": "kubectl describe hpa <name> -n <ns> shows the current and " +
		"target values, conditions and recent scaling events. Scale " +
		"down waits five minutes by default.",
	"c_ca_why": "Read the cluster autoscaler's events and logs: kubectl get " +
		"events -A | grep -i scale, and kubectl describe pod <pod> " +
		"for why it did or did not add a node.",
	"c_node_pools": "Node pools are managed by your cloud or provisioner. See " +
		"which node is in which pool with kubectl get nodes " +
		"--show-labels; resize the pool in the cloud console or its " +
		"CLI.",
	"c_drain_how": "kubectl drain <node> --ignore-daemonsets " +
		"--delete-emptydir-data cordons the node and evicts its " +
		"pods, losing emptyDir data. Check kubectl get pdb -A first, " +
		"and uncordon after.",
	"c_cordon_meaning": "A cordoned node takes no new pods but keeps " +
		"running the " +
		"ones it has. kubectl cordon <node> sets it and kubectl " +
		"uncordon <node> undoes it.",
	"c_jobs_history": "A CronJob keeps only a few finished jobs, three " +
		"successful " +
		"and one failed by default. See them with kubectl get jobs " +
		"-n <ns>; raise successfulJobsHistoryLimit or use a log " +
		"store for more.",
	"c_selector_check": "Compare kubectl get svc <svc> -o " +
		"jsonpath='{.spec.selector}' with kubectl get pods " +
		"--show-labels. Every selector key and value must match a " +
		"ready pod's labels.",
	"c_endpoints_meaning": "A Service with no endpoints has no ready pod " +
		"to send " +
		"traffic to: the selector matches none, or they fail " +
		"readiness. Check with kubectl get endpointslices -n <ns>.",
	"c_triage_many": "Check the nodes, kube-system and recent changes first: " +
		"kubectl get nodes, kubectl get pods -A | grep -v Running. A " +
		"shared cause such as a node, DNS or database usually " +
		"explains many failures.",
	"c_escalate": "Check your on-call schedule or runbook for the person on " +
		"duty. Team labels can point to the owner: kubectl get " +
		"deploy <name> -n <ns> --show-labels.",
	"c_gitops_revert": "A manual kubectl edit is overwritten when Argo " +
		"CD, Flux or " +
		"helm applies the source again. Change the value in git or " +
		"the chart values so it stays.",
	"c_load_test": "Find out with a load test in staging, using a tool such as " +
		"k6, while watching kubectl top pods and latency. Then set " +
		"replicas or an HPA from what you measured.",
}
