# ElasticPolicy

在云原生 AI 训练领域，随着模型规模和数据集的不断增长，分布式训练的稳定性变得至关重要。基于 Kubernetes 的 Kubeflow Training Operator 提供了针对 PyTorch 等框架的分布式训练作业（PyTorchJob）的原生支持。

PyTorch 引入了基于 Torchrun 的故障恢复机制，在 PyTorchJob 中，这种容错能力通过 `elasticPolicy` 字段得到了完美的映射与支持。

本文将详细、专业地剖析 PyTorchJob 框架中的 `elasticPolicy`，重点介绍其如何支持容错机制，以及在节点发生故障时，如何优雅地从 Checkpoint 读取模型并继续训练。

---

## 1. 架构示意图：容错与恢复流程

在深入细节之前，我们先通过架构图了解一下当运行一个启用了 `elasticPolicy` 的 PyTorchJob 时，系统架构与故障重载的粗略流转过程。

```mermaid
graph TD
    subgraph K8s Cluster
        A[PyTorchJob Controller] -->|监控资源与状态| B(Pod: Worker-0 / Master)
        A -->|监控资源与状态| C(Pod: Worker-1)
        A -->|监控资源与状态| D(Pod: Worker-2)
    end

    subgraph Torchrun Rendezvous
        B -->|心跳与组网| E[Rendezvous Backend<br>C10d / ETCD]
        C -->|心跳与组网| E
        D -->|心跳与组网| E
    end
    
    subgraph Fault Recovery Flow
        F((Worker-1 进程崩溃 / Node 故障)) -. 触发 .- C
        F -->|Controller 检测到 Pod 失败| G[Controller 根据策略重启或等待]
        G -->|新启动的 Pod| H(New Pod: Worker-1)
        H -->|重新参与| E
        E -->|同步全局 View 成功<br>广播新集群信息| I[各个 Worker 重新启动训练脚本<br>Torchrun Relaunch]
        I -->|读取最新状态| J[持久化存储 PVC / S3]
        J -->|Load state_dict| K[恢复并继续训练]
    end
```

---

## 2. 核心容错配置总览

在 `PyTorchJob` 的 CRD (Custom Resource Definition) 中，启用了容错机制的训练任务，其 YAML 配置中会包含 `elasticPolicy` 字段：

```yaml
apiVersion: "kubeflow.org/v1"
kind: "PyTorchJob"
metadata:
  name: "pytorch-fault-tolerant-training"
spec:
  elasticPolicy:
    rdzvBackend: c10d
    rdzvPort: 29500
    rdzvHost: "pytorch-fault-tolerant-training-worker-0"
    rdzvId: "train_job_123"
    maxRestarts: 3
```

配置参数深度解读：

- **rdzvBackend**: Rendezvous 后端，用于实现节点发现和集群成员管理的同步机制。通常默认为自带的 `c10d`，也支持外置的 `etcd` 用于更高可用性的场景。
- **rdzvPort** / **rdzvHost** / **rdzvId**: 汇聚（Rendezvous）使用的通信端口、主节点 HostName 以及本次任务的唯一 ID。
- **~~minReplicas** 和 **maxReplicas**: 在容错场景下，指定任务维持运行的界限或固定节点数。当节点发生宕机等故障时，这能控制任务在等待恢复期间的行为模式，是实现容错的基石。为了纯粹的容错，通常将其设置为与总 Worker 数一致。~~
- **maxRestarts**: `torchrun` 允许因故障重启的最高频率。超过此阈值，任务会被判定为永久失败。

---

## 3. 容错机制 (Fault Tolerance) 解析

PyTorchJob 通过对原生 PyTorch 引擎的二次封装，使之天然适应 Kubernetes 的不稳定性（如竞价实例抢占、节点 OOM、物理机宕机）。

### 3.1 心跳检测与组网重构 (Rendezvous)

容错机制的心脏在于 **Rendezvous 机制**。在非容错（Static DDP）模式中，如果 Worker-1 崩盘退出，整个分布式组网通信（`NCCL / Gloo`）将超时，导致所有关联的 Worker 一起挂起，任务完全失败。

而启用了 `elasticPolicy` 的容错模式时：

1. **心跳监控**: `Rendezvous Backend` 一直维持着对现存节点的监控。一旦发现心跳丢失，认定 Worker-1 下线。
2. **暂停梯度同步**: 存活的 Worker-0 和 Worker-2 在探测到集群 View 改变时，`torchrun` 不会让它们直接崩溃，而是主动暂停并拦截正在执行的训练循环。
3. **等待宕机节点恢复**: 此时框架将进入阻塞等待状态，等待 Kubernetes 重新拉起故障退出的 Pod。
4. **重新计算 Rank (Re-Rank) 并建组**: 新 Pod 拉起后，`Rendezvous` 会分配新的 `RANK` 和 `WORLD_SIZE`，完成通信组的重新构建。

### 3.2 K8s Controller 层的兜底处理

在 Kubeflow Training Operator 这一层，PyTorchJob Controller 会 Watch 所有的 Job 相关 Pods：

当它侦测到某 Pod 退出的 ExitCode，并且知道当前的任务配置了 `elasticPolicy`，它将通过 Deployment 或者原生的 Recreate 策略调度出新的 Pods 去填补空缺，从而将系统推入恢复流程。

---

## 4. 故障发生时如何从 Checkpoint 恢复读取

网络与进程层级通过 Rendezvous 组网恢复后，接下来就到了业务层级：**代码如何从灾难中找回刚才训练的数据位置并恢复**？

核心原则：**不依赖内存状态，只信任持久化的 Checkpoint。**

### 4.1 Checkpoint 的自动管理思路

用户在撰写训练脚本时，不仅是要写好前向/反向传播逻辑，还要嵌入与容错机制高度结合的 Checkpoint 保存、拉取逻辑：

```python
import os
import torch
import torch.distributed as dist
from torch.distributed.elastic.multiprocessing.errors import record

@record
def main():
    # 1. 自动适配环境的分布式变量初始化
    dist.init_process_group(backend="nccl")
    
    # 构建模型与优化器
    model = create_model()
    model = torch.nn.parallel.DistributedDataParallel(model)
    optimizer = torch.optim.Adam(model.parameters(), lr=0.001)

    # 2. 核心操作：查找此前的 Checkpoint
    checkpoint_path = "/mnt/pvc/checkpoints/latest.pt" # 这个路径一定是一个共享的持久化存储 (NFS, S3 挂载等)
    start_epoch = 0
    
    if os.path.exists(checkpoint_path):
        loc = f"cuda:{os.environ['LOCAL_RANK']}"
        checkpoint = torch.load(checkpoint_path, map_location=loc)
        model.module.load_state_dict(checkpoint['model_state'])
        optimizer.load_state_dict(checkpoint['optimizer_state'])
        start_epoch = checkpoint['epoch'] + 1
        print(f"Loaded checkpoint at epoch {start_epoch}, resuming...")

    # 3. 继续开启训练
    for epoch in range(start_epoch, config.epochs):
        train_one_epoch(model, optimizer, epoch)
        
        # 4. 每达到一个稳定节点，只让主节点保存一次并覆盖之前的状态
        if int(os.environ["RANK"]) == 0:
            torch.save({
                'epoch': epoch,
                'model_state': model.module.state_dict(),
                'optimizer_state': optimizer.state_dict(),
            }, checkpoint_path)

if __name__ == "__main__":
    main()
```

### 4.2 详细的断点恢复流程分析

1. **共享存储依赖**: 如代码所示，Checkpoint 必须保存在所有 Worker（甚至是新调度的 Worker）都能访问到的持久化挂载卷上（比如 NFS, Ceph, Kubernetes PVC, 或 AWS S3 对象存储插件）。
2. **Torchrun 重新拉起脚本**: 当节点故障且 Rendezvous 重新组网成功时，`torchrun` 进程并不会保留发生故障前的 Python 上下文变量。它采取的方式是"壮士断腕"：**重新执行用户的 Python 脚本（犹如全新启动一次）**。
3. **安全读取最新覆盖点**: 由于是全新启动，代码会再次走向初始化阶段，接着走到 `os.path.exists(checkpoint_path)` 的判断。由于上次死掉前 rank-0 或者通过钩子成功写入了最新的 Checkpoint。
4. **状态对齐，加载模型参数**: 各个新旧节点的进程加载该共享路径下的权重与优化器参数、当前 Epoch 及 DataLoader 的步数，确保所有重新组网的主机的数据初始状态都是完美一致的。
5. **恢复继续**: 逻辑正常继续进入 `for epoch in range(start_epoch, config.epochs)`，仿佛故障从没发生过。

---