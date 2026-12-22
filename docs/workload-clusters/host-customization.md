# Control-plane host customization

This page describes how to write files and run commands on each control-plane node of a workload cluster, with `controlPlaneConfig.hostCustomization.preBootstrap`. Use it for custom host configuration that runs after cloud-init and before kubeadm. You set this property on cluster creation or patch it for existing clusters, where it applies only to new nodes. Worker nodes never receive it.

## Before you begin

- Refer to [Create a workload cluster](create.md).
- The node agent in your control-plane node image supports host customization. NVKE refuses to provision a node whose agent does not support it.
- Ensure your files and commands hold no secrets and that no command outputs a secret. NVKE does not redact file content, commands, or command output, and the output of a failed command appears in the node's provisioning message.

## What happens on each node

NVKE sends the step to the node agent in the same request that starts kubeadm. The agent:

1. Writes each file in the request atomically, first the files NVKE manages and then the files from `hostCustomization`.
2. Runs your commands in order, each as root.
3. Runs `kubeadm init` or `kubeadm join`.

The first file or command that fails stops the node's bootstrap, and kubeadm does not start.

Host customization uses the same timeouts and retries as `kubeadm init` and `kubeadm join`, so a command has no time limit of its own. If a command needs one, enforce it in the command. Your files and commands run again each time NVKE retries a node's bootstrap, so write commands to be idempotent and safe to run concurrently.

## Create a cluster with host customization

1. Add `hostCustomization` under `controlPlaneConfig` in your create spec.

   ```yaml
   controlPlaneConfig:
     desiredCount: 3
     hostCustomization:
       preBootstrap:
         files:
           - path: /etc/sysctl.d/99-example.conf
             content: |
               net.core.somaxconn = 4096
             owner: root:root
             permissions: "0644"
         commands:
           - sysctl --system
   ```

   Each file takes these required fields:

   | Field | Value |
   |---|---|
   | `path` | An absolute path, up to 512 characters, distinct from the other files. A path NVKE writes itself is rejected: the SPIRE agent files, the files NVKE sends in the kubeadm request, the etcd encryption config, and the kube-vip manifest and config while NVKE configures kube-vip for the cluster. |
   | `content` | The file's contents, up to 10,240 characters. |
   | `owner` | `user:group`, such as `root:root`. |
   | `permissions` | Octal permission bits, such as `0644`. |

   A step takes up to 32 files and 32 commands. A command is 1 to 4,096 characters and is not blank.

2. Create the cluster.

   ```bash
   nvkectl create cluster -f cluster.yaml
   ```

## Update a cluster with host customization

Send a patch. The value you send replaces the current one in full, so files and commands are not merged.

```bash
nvkectl patch cluster <WORKLOAD_CLUSTER> --patch-file host-customization.yaml
```

| The patch | Result |
|---|---|
| Leaves out `hostCustomization` | The current value is kept. |
| Sets `hostCustomization` | The new value replaces the current one. |
| Sets `hostCustomization: {}` | The customization is cleared. |

A change reaches control-plane nodes created after it. A node uses the control-plane config it was created with, the same as the control-plane extra arguments, so a change does not reach the retries of a node that is already failing.

## Example: kube-vip and FRR with an external load balancer

With `loadBalancer.external`, NVKE uses the address you give as the API endpoint but does not manage kube-vip. You must make sure traffic sent to that address reaches the control-plane nodes. This example does that over L3. Host customization writes kube-vip and Free Range Routing (FRR) static pods that add the address to the loopback interface and announce it over BGP.

The files hold `@NAME@` placeholders for values that differ per node. Files are written before commands run, so the command fills them in.

```yaml
controlPlaneConfig:
  desiredCount: 3
  loadBalancer:
    external:
      host: 172.31.1.250
  hostCustomization:
    preBootstrap:
      files:
        - path: /etc/kubernetes/manifests/kube-vip.yaml
          owner: root:root
          permissions: "0644"
          content: |
            # kube-vip static pod: adds the address to lo and announces it to the local FRR
            # ... uses @KUBE_VIP_IMAGE@, @NODE_IP@ and the other placeholders
        - path: /etc/kubernetes/manifests/frr.yaml
          owner: root:root
          permissions: "0644"
          content: |
            # FRR static pod, with its config mounted from /etc/kubernetes/frr
        - path: /etc/kubernetes/frr/frr.conf
          owner: root:root
          permissions: "0644"
          content: |
            # router bgp @FRR_LOCAL_ASN@, with the peer at @FRR_PEER_ADDRESS@ remote-as @FRR_PEER_ASN@
      commands:
        - |
          NODE_IP=$(ip -4 route get 1.1.1.1 | sed -n 's/.* src \([0-9.]*\).*/\1/p' | head -1)
          FRR_PEER_ADDRESS=$(ip -4 route show default | sed -n 's/^default via \([0-9.]*\).*/\1/p' | head -1)
          sed -i -e "s|@NODE_IP@|$NODE_IP|g" -e "s|@FRR_PEER_ADDRESS@|$FRR_PEER_ADDRESS|g" \
            /etc/kubernetes/manifests/kube-vip.yaml /etc/kubernetes/frr/frr.conf
```

The complete example, `cli/examples/capd-external-lb-cluster.yaml`, runs on a local Cluster API Provider Docker (CAPD) cluster. The address in `loadBalancer.external.host` must equal the `VIP` that its command sets. On a real site, read the BGP peer's ASN from the metadata service instead of setting one for every node.

## Next steps

- [Create a workload cluster](create.md)
- [Manage node pools](node-pools.md)
